package billing

import (
	"strconv"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/ent/predicate"
	"github.com/stretchr/testify/require"
)

func itoa(i int) string { return strconv.Itoa(i) }

var orderStatusCancelled predicate.Order = order.StatusEQ(order.StatusCancelled)

func TestGrantNewOrder(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	o := e.pending(u, p, per[0], order.KindNew)

	require.NoError(t, e.svc.Grant(e.ctx, o.ID))

	got := e.reload(u)
	require.Equal(t, g.ID, got.GroupUsers)
	require.Equal(t, p.ID, *got.PlanID)
	require.Equal(t, o.ID, *got.PlanOrderID)
	require.Equal(t, e.now.AddDate(0, 1, 0), *got.PlanExpiresAt)
	require.Equal(t, e.free.ID, *got.PreviousGroupID)

	paid, err := e.db.Order.Get(e.ctx, o.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusPaid, paid.Status)
	require.Equal(t, e.now, *paid.PeriodStart)
	require.Equal(t, e.now.AddDate(0, 1, 0), *paid.PeriodEnd)
}

func TestGrantTwiceGrantsOnce(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	o := e.pending(u, p, per[0], order.KindNew)

	require.NoError(t, e.svc.Grant(e.ctx, o.ID))
	first := *e.reload(u).PlanExpiresAt
	e.now = e.now.Add(24 * time.Hour)
	require.NoError(t, e.svc.Grant(e.ctx, o.ID))

	require.Equal(t, first, *e.reload(u).PlanExpiresAt, "segunda concessão não soma de novo")
}

func TestGrantRenewalWhileActiveAddsToExpiry(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	oldEnd := e.now.Add(10 * 24 * time.Hour)
	u := e.onPlan(e.user("a@example.com", e.free.ID), p, per[0], e.now.Add(-20*24*time.Hour), oldEnd, 10000)
	o := e.pending(u, p, per[0], order.KindRenewal)

	require.NoError(t, e.svc.Grant(e.ctx, o.ID))

	got := e.reload(u)
	require.Equal(t, oldEnd.AddDate(0, 1, 0), *got.PlanExpiresAt)
	require.Equal(t, e.free.ID, *got.PreviousGroupID, "renovação não sobrescreve o grupo de origem")
	require.Equal(t, o.ID, *got.PlanOrderID)
}

func TestGrantChangeCountsFromNowAndKeepsOrigin(t *testing.T) {
	e := newEnv(t)
	proGroup := e.group("Pro")
	premiumGroup := e.group("Premium")
	basic, basicPer := e.plan("Básico", proGroup.ID, [2]int64{1, 10000})
	premium, premiumPer := e.plan("Premium", premiumGroup.ID, [2]int64{1, 20000})
	u := e.onPlan(e.user("a@example.com", e.free.ID), basic, basicPer[0], e.now.Add(-20*24*time.Hour), e.now.Add(10*24*time.Hour), 10000)
	o := e.pending(u, premium, premiumPer[0], order.KindChange)

	require.NoError(t, e.svc.Grant(e.ctx, o.ID))

	got := e.reload(u)
	require.Equal(t, premiumGroup.ID, got.GroupUsers)
	require.Equal(t, premium.ID, *got.PlanID)
	require.Equal(t, e.now.AddDate(0, 1, 0), *got.PlanExpiresAt)
	require.Equal(t, e.free.ID, *got.PreviousGroupID)
}

func TestGrantRenewalAfterDowngradeCountsFromNow(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID) // já rebaixado: sem plano
	o := e.pending(u, p, per[0], order.KindRenewal)

	require.NoError(t, e.svc.Grant(e.ctx, o.ID))

	got := e.reload(u)
	require.Equal(t, e.now.AddDate(0, 1, 0), *got.PlanExpiresAt)
	require.Equal(t, e.free.ID, *got.PreviousGroupID)
}

func TestGrantLatePaymentOfExpiredOrderStillGrants(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	o := e.pending(u, p, per[0], order.KindNew)
	_, err := e.db.Order.UpdateOneID(o.ID).SetStatus(order.StatusExpired).Save(e.ctx)
	require.NoError(t, err)

	require.NoError(t, e.svc.Grant(e.ctx, o.ID))
	require.Equal(t, p.ID, *e.reload(u).PlanID, "dinheiro recebido concede mesmo com o pedido expirado")
}

var _ *ent.User
