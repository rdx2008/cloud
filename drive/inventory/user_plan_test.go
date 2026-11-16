package inventory

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func intp(i int) *int { return &i }

func TestUserClientSetPlan(t *testing.T) {
	c, ctx := newBillingDB(t)
	free := mkGroup(t, c, "Free")
	pro := mkGroup(t, c, "Pro")
	u := mkUser(t, c, "a@example.com", free.ID)
	uc := NewUserClient(c)
	exp := time.Now().Add(30 * 24 * time.Hour)

	got, err := uc.SetPlan(ctx, u.ID, SetPlanArgs{
		GroupID: intp(pro.ID), PlanID: intp(7), OrderID: intp(9), ExpiresAt: &exp, PreviousGroupID: intp(free.ID),
	})
	require.NoError(t, err)
	require.Equal(t, pro.ID, got.GroupUsers)
	require.Equal(t, 7, *got.PlanID)
	require.Equal(t, 9, *got.PlanOrderID)
	require.WithinDuration(t, exp, *got.PlanExpiresAt, time.Second)
	require.Equal(t, free.ID, *got.PreviousGroupID)

	got, err = uc.SetPlan(ctx, u.ID, SetPlanArgs{GroupID: intp(free.ID), ClearPlan: true})
	require.NoError(t, err)
	require.Equal(t, free.ID, got.GroupUsers)
	require.Nil(t, got.PlanID)
	require.Nil(t, got.PlanOrderID)
	require.Nil(t, got.PlanExpiresAt)
	require.Nil(t, got.PreviousGroupID)
}

func TestUserClientPlanQueriesIgnoreNullExpiry(t *testing.T) {
	c, ctx := newBillingDB(t)
	g := mkGroup(t, c, "Pro")
	uc := NewUserClient(c)
	now := time.Now()

	neverExpires := mkUser(t, c, "vip@example.com", g.ID)
	soon := mkUser(t, c, "soon@example.com", g.ID)
	farAway := mkUser(t, c, "far@example.com", g.ID)
	gone := mkUser(t, c, "gone@example.com", g.ID)
	for u, d := range map[int]time.Duration{soon.ID: 3 * 24 * time.Hour, farAway.ID: 60 * 24 * time.Hour, gone.ID: -10 * 24 * time.Hour} {
		e := now.Add(d)
		_, err := uc.SetPlan(ctx, u, SetPlanArgs{ExpiresAt: &e})
		require.NoError(t, err)
	}

	expiring, err := uc.ListPlanExpiringBetween(ctx, now.Add(-5*24*time.Hour), now.Add(7*24*time.Hour))
	require.NoError(t, err)
	require.Len(t, expiring, 1)
	require.Equal(t, soon.ID, expiring[0].ID)

	expired, err := uc.ListPlanExpiredBefore(ctx, now.Add(-5*24*time.Hour))
	require.NoError(t, err)
	require.Len(t, expired, 1)
	require.Equal(t, gone.ID, expired[0].ID)
	for _, u := range append(expiring, expired...) {
		require.NotEqual(t, neverExpires.ID, u.ID)
	}
}
