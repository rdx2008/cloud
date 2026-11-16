package admin

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/conf"
	"github.com/stretchr/testify/require"
)

// I7: a plan cannot grant the administrator group or the anonymous group.
func TestPlanGroupCannotBeAdministratorOrAnonymous(t *testing.T) {
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "guards.db"))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	groups := inventory.NewGroupClient(db, conf.SQLite3DB, nil)

	adminBits := &boolset.BooleanSet{}
	boolset.Set(types.GroupPermissionIsAdmin, true, adminBits)
	adminGroup, err := db.Group.Create().SetName("Admin").SetPermissions(adminBits).Save(ctx)
	require.NoError(t, err)
	regular, err := db.Group.Create().SetName("User").SetPermissions(&boolset.BooleanSet{}).Save(ctx)
	require.NoError(t, err)
	anonymous, err := db.Group.Create().SetName("Anonymous").SetPermissions(&boolset.BooleanSet{}).Save(ctx)
	require.NoError(t, err)
	require.Equal(t, inventory.AnonymousGroupID, anonymous.ID)

	svc := func(groupID int) *UpsertPlanService {
		return &UpsertPlanService{Plan: PlanInput{Name: "Pro", GroupID: groupID, Periods: []PeriodInput{{Months: 1, PriceCents: 1990}}}}
	}
	require.NoError(t, svc(regular.ID).validate(ctx, groups, 500))
	requireParamErr(t, svc(adminGroup.ID).validate(ctx, groups, 500), "grupo de administrador")
	requireParamErr(t, svc(anonymous.ID).validate(ctx, groups, 500), "grupo anônimo")
}

// I5: groups referenced by plans cannot be deleted, and a plan with subscribers keeps its group.
func TestGroupUsedByPlans(t *testing.T) {
	plans := []*ent.Plan{{ID: 1, GroupID: 5}, {ID: 2, GroupID: 7}}
	require.True(t, groupUsedByPlans(plans, 7))
	require.False(t, groupUsedByPlans(plans, 6))
	require.False(t, groupUsedByPlans(nil, 7))
}

func TestPlanGroupChangeBlockedWhileSubscribed(t *testing.T) {
	existing := &ent.Plan{ID: 1, GroupID: 5}
	require.False(t, planGroupChangeBlocked(existing, 5, 10), "mesmo grupo")
	require.False(t, planGroupChangeBlocked(existing, 6, 0), "sem assinantes")
	require.True(t, planGroupChangeBlocked(existing, 6, 3), "assinantes ficariam no grupo antigo")
	require.False(t, planGroupChangeBlocked(nil, 6, 3), "plano novo")
}
