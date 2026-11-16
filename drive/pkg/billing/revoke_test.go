package billing

import (
	"context"
	"sync"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/stretchr/testify/require"
)

func TestRevokeOnlyMonthDowngradesNow(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	o := e.pending(u, p, per[0], order.KindNew)
	require.NoError(t, e.svc.Grant(e.ctx, o.ID))

	require.NoError(t, e.svc.Revoke(e.ctx, o.ID))

	got := e.reload(u)
	require.Equal(t, e.free.ID, got.GroupUsers, "volta ao grupo de origem")
	require.Nil(t, got.PlanID)
	require.Nil(t, got.PlanExpiresAt)
	require.Nil(t, got.PreviousGroupID)
	refunded, err := e.db.Order.Get(e.ctx, o.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusRefunded, refunded.Status)
}

func TestRevokeOneOfTwoMonthsKeepsPlan(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	first := e.pending(u, p, per[0], order.KindNew)
	require.NoError(t, e.svc.Grant(e.ctx, first.ID))
	second := e.pending(e.reload(u), p, per[0], order.KindRenewal)
	require.NoError(t, e.svc.Grant(e.ctx, second.ID))
	require.Equal(t, e.now.AddDate(0, 2, 0), *e.reload(u).PlanExpiresAt)

	require.NoError(t, e.svc.Revoke(e.ctx, first.ID))

	got := e.reload(u)
	require.Equal(t, g.ID, got.GroupUsers)
	require.Equal(t, p.ID, *got.PlanID)
	require.Equal(t, e.now.AddDate(0, 1, 0), *got.PlanExpiresAt)
}

func TestRevokeOrderOfAnotherPlanLeavesUserAlone(t *testing.T) {
	e := newEnv(t)
	gA := e.group("A")
	gB := e.group("B")
	a, aPer := e.plan("A", gA.ID, [2]int64{1, 10000})
	b, bPer := e.plan("B", gB.ID, [2]int64{1, 20000})
	u := e.user("a@example.com", e.free.ID)
	first := e.pending(u, a, aPer[0], order.KindNew)
	require.NoError(t, e.svc.Grant(e.ctx, first.ID))
	second := e.pending(e.reload(u), b, bPer[0], order.KindChange)
	require.NoError(t, e.svc.Grant(e.ctx, second.ID))
	before := e.reload(u)

	require.NoError(t, e.svc.Revoke(e.ctx, first.ID))

	after := e.reload(u)
	require.Equal(t, before.GroupUsers, after.GroupUsers)
	require.Equal(t, *before.PlanExpiresAt, *after.PlanExpiresAt)
	require.Equal(t, b.ID, *after.PlanID)
}

func TestRevokeIgnoresOrdersThatAreNotPaid(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	o := e.pending(u, p, per[0], order.KindNew)

	require.NoError(t, e.svc.Revoke(e.ctx, o.ID))

	got, err := e.db.Order.Get(e.ctx, o.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusPending, got.Status)
}

func TestPlanHooksFireOnGrantOnceAndOnDowngrade(t *testing.T) {
	var mu sync.Mutex
	var activated, expired [][2]int
	resetHooks()
	t.Cleanup(resetHooks)
	OnActivated(func(ctx context.Context, userID, planID int) {
		mu.Lock()
		defer mu.Unlock()
		activated = append(activated, [2]int{userID, planID})
	})
	OnExpired(func(ctx context.Context, userID, planID int) {
		mu.Lock()
		defer mu.Unlock()
		expired = append(expired, [2]int{userID, planID})
	})

	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	o := e.pending(u, p, per[0], order.KindNew)

	require.NoError(t, e.svc.Grant(e.ctx, o.ID))
	require.NoError(t, e.svc.Grant(e.ctx, o.ID))
	require.Equal(t, [][2]int{{u.ID, p.ID}}, activated, "concessão repetida não dispara de novo")
	require.Empty(t, expired)

	require.NoError(t, e.svc.Revoke(e.ctx, o.ID))
	require.Equal(t, [][2]int{{u.ID, p.ID}}, expired)
}
