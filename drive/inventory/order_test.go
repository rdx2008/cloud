package inventory

import (
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/pkg/conf"
	"github.com/stretchr/testify/require"
)

func TestOrderClientPendingAndStatus(t *testing.T) {
	c, ctx := newBillingDB(t)
	g := mkGroup(t, c, "Pro")
	plan, per := mkPlan(t, c, g.ID)
	u := mkUser(t, c, "a@example.com", g.ID)
	oc := NewOrderClient(c, conf.SQLite3DB)

	none, err := oc.PendingByUser(ctx, u.ID)
	require.NoError(t, err)
	require.Nil(t, none)

	o, err := oc.Create(ctx, orderArgs(u.ID, plan, per, time.Now().Add(72*time.Hour)))
	require.NoError(t, err)
	require.Equal(t, order.StatusPending, o.Status)

	o, err = oc.SetCharge(ctx, o.ID, "pay_1", "https://pay/1")
	require.NoError(t, err)
	byAsaas, err := oc.GetByAsaasID(ctx, "pay_1")
	require.NoError(t, err)
	require.Equal(t, o.ID, byAsaas.ID)
	require.Equal(t, "https://pay/1", byAsaas.PaymentURL)

	pending, err := oc.PendingByUser(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, o.ID, pending.ID)

	_, err = oc.SetStatus(ctx, o.ID, order.StatusCancelled)
	require.NoError(t, err)
	none, err = oc.PendingByUser(ctx, u.ID)
	require.NoError(t, err)
	require.Nil(t, none)
}

func TestOrderClientMarkPaidIsAtomic(t *testing.T) {
	c, ctx := newBillingDB(t)
	g := mkGroup(t, c, "Pro")
	plan, per := mkPlan(t, c, g.ID)
	u := mkUser(t, c, "a@example.com", g.ID)
	oc := NewOrderClient(c, conf.SQLite3DB)
	o, err := oc.Create(ctx, orderArgs(u.ID, plan, per, time.Now().Add(time.Hour)))
	require.NoError(t, err)

	now := time.Now()
	changed, err := oc.MarkPaid(ctx, o.ID, now, now, now.Add(30*24*time.Hour))
	require.NoError(t, err)
	require.True(t, changed)

	changed, err = oc.MarkPaid(ctx, o.ID, now, now, now.Add(30*24*time.Hour))
	require.NoError(t, err)
	require.False(t, changed, "segunda concessão não muda nada")

	got, err := oc.GetByID(ctx, o.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusPaid, got.Status)
	require.NotNil(t, got.PeriodEnd)

	changed, err = oc.MarkRefunded(ctx, o.ID)
	require.NoError(t, err)
	require.True(t, changed)
	changed, err = oc.MarkRefunded(ctx, o.ID)
	require.NoError(t, err)
	require.False(t, changed)

	// Um pedido já estornado não volta a ser pago.
	changed, err = oc.MarkPaid(ctx, o.ID, now, now, now.Add(time.Hour))
	require.NoError(t, err)
	require.False(t, changed)
}

func TestOrderClientExpirePendingBefore(t *testing.T) {
	c, ctx := newBillingDB(t)
	g := mkGroup(t, c, "Pro")
	plan, per := mkPlan(t, c, g.ID)
	u1 := mkUser(t, c, "a@example.com", g.ID)
	u2 := mkUser(t, c, "b@example.com", g.ID)
	u3 := mkUser(t, c, "c@example.com", g.ID)
	oc := NewOrderClient(c, conf.SQLite3DB)
	now := time.Now()

	late, err := oc.Create(ctx, orderArgs(u1.ID, plan, per, now.Add(-time.Hour)))
	require.NoError(t, err)
	_, err = oc.Create(ctx, orderArgs(u2.ID, plan, per, now.Add(time.Hour)))
	require.NoError(t, err)
	paid, err := oc.Create(ctx, orderArgs(u3.ID, plan, per, now.Add(-time.Hour)))
	require.NoError(t, err)
	_, err = oc.MarkPaid(ctx, paid.ID, now, now, now.Add(time.Hour))
	require.NoError(t, err)

	expired, err := oc.ExpirePendingBefore(ctx, now)
	require.NoError(t, err)
	require.Len(t, expired, 1)
	require.Equal(t, late.ID, expired[0].ID)
	require.Equal(t, order.StatusExpired, expired[0].Status)

	got, err := oc.GetByID(ctx, paid.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusPaid, got.Status, "pedido pago nunca expira")
}

func TestOrderClientLists(t *testing.T) {
	c, ctx := newBillingDB(t)
	g := mkGroup(t, c, "Pro")
	plan, per := mkPlan(t, c, g.ID)
	u1 := mkUser(t, c, "a@example.com", g.ID)
	u2 := mkUser(t, c, "b@example.com", g.ID)
	oc := NewOrderClient(c, conf.SQLite3DB)
	due := time.Now().Add(time.Hour)

	o1, _ := oc.Create(ctx, orderArgs(u1.ID, plan, per, due))
	_, _ = oc.Create(ctx, orderArgs(u1.ID, plan, per, due))
	_, _ = oc.Create(ctx, orderArgs(u2.ID, plan, per, due))
	_, err := oc.SetStatus(ctx, o1.ID, order.StatusCancelled)
	require.NoError(t, err)

	mine, err := oc.ListByUser(ctx, u1.ID)
	require.NoError(t, err)
	require.Len(t, mine, 2)
	require.Greater(t, mine[0].ID, mine[1].ID, "mais recentes primeiro")

	res, err := oc.List(ctx, &ListOrderParameters{PaginationArgs: &PaginationArgs{PageSize: 10}})
	require.NoError(t, err)
	require.Equal(t, 3, res.TotalItems)

	res, err = oc.List(ctx, &ListOrderParameters{PaginationArgs: &PaginationArgs{PageSize: 10}, Status: order.StatusPending})
	require.NoError(t, err)
	require.Equal(t, 2, res.TotalItems)

	res, err = oc.List(ctx, &ListOrderParameters{PaginationArgs: &PaginationArgs{PageSize: 1}, UserID: u1.ID})
	require.NoError(t, err)
	require.Equal(t, 2, res.TotalItems)
	require.Len(t, res.Orders, 1)
}
