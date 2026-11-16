package inventory

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/stretchr/testify/require"
)

func newBillingDB(t *testing.T) (*ent.Client, context.Context) {
	t.Helper()
	client := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "billing.db"))
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	return client, context.Background()
}

func mkGroup(t *testing.T, c *ent.Client, name string) *ent.Group {
	t.Helper()
	g, err := c.Group.Create().SetName(name).SetPermissions(&boolset.BooleanSet{}).Save(context.Background())
	require.NoError(t, err)
	return g
}

func mkUser(t *testing.T, c *ent.Client, email string, groupID int) *ent.User {
	t.Helper()
	u, err := c.User.Create().SetEmail(email).SetNick(email).SetGroupID(groupID).Save(context.Background())
	require.NoError(t, err)
	return u
}

func mkPlan(t *testing.T, c *ent.Client, groupID int) (*ent.Plan, *ent.PlanPeriod) {
	t.Helper()
	ctx := context.Background()
	p, err := c.Plan.Create().SetName("Básico").SetGroupID(groupID).Save(ctx)
	require.NoError(t, err)
	per, err := c.PlanPeriod.Create().SetPlanID(p.ID).SetMonths(1).SetPriceCents(1990).Save(ctx)
	require.NoError(t, err)
	return p, per
}

func orderArgs(uid int, p *ent.Plan, per *ent.PlanPeriod, due time.Time) *NewOrderArgs {
	return &NewOrderArgs{
		UserID: uid, PlanID: p.ID, PeriodID: per.ID, Kind: order.KindNew,
		Months: per.Months, AmountCents: per.PriceCents, DueDate: due,
	}
}
