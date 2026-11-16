package inventory

import (
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/pkg/conf"
	"github.com/stretchr/testify/require"
)

// C2: a plan with a customer still able to pay for it cannot be deleted.
func TestPlanClientDeleteBlockedByPendingOrders(t *testing.T) {
	c, ctx := newBillingDB(t)
	g := mkGroup(t, c, "Pro")
	plan, per := mkPlan(t, c, g.ID)
	u := mkUser(t, c, "a@example.com", g.ID)
	oc := NewOrderClient(c, conf.SQLite3DB)
	o, err := oc.Create(ctx, orderArgs(u.ID, plan, per, time.Now().Add(time.Hour)))
	require.NoError(t, err)

	pc := NewPlanClient(c)
	require.Error(t, pc.Delete(ctx, plan.ID), "fatura pendente ainda pode ser paga")

	_, err = oc.SetStatus(ctx, o.ID, order.StatusCancelled)
	require.NoError(t, err)
	require.NoError(t, pc.Delete(ctx, plan.ID))
}

func TestPlanClientCountUsers(t *testing.T) {
	c, ctx := newBillingDB(t)
	g := mkGroup(t, c, "Pro")
	plan, _ := mkPlan(t, c, g.ID)
	pc := NewPlanClient(c)

	n, err := pc.CountUsers(ctx, plan.ID)
	require.NoError(t, err)
	require.Equal(t, 0, n)

	u := mkUser(t, c, "a@example.com", g.ID)
	_, err = c.User.UpdateOne(u).SetPlanID(plan.ID).Save(ctx)
	require.NoError(t, err)
	n, err = pc.CountUsers(ctx, plan.ID)
	require.NoError(t, err)
	require.Equal(t, 1, n)
}
