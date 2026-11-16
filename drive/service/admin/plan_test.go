package admin

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/conf"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/stretchr/testify/require"
)

func requireParamErr(t *testing.T, err error, msg string) {
	t.Helper()
	require.Error(t, err, msg)
	var appErr serializer.AppError
	require.True(t, errors.As(err, &appErr), "%s: esperava AppError, veio %T", msg, err)
	require.Equal(t, serializer.CodeParamErr, appErr.Code, msg)
}

func TestUpsertPlanValidate(t *testing.T) {
	ctx := context.Background()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "plan.db"))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	g, err := db.Group.Create().SetName("Pro").SetPermissions(&boolset.BooleanSet{}).Save(ctx)
	require.NoError(t, err)
	groups := inventory.NewGroupClient(db, conf.SQLite3DB, nil)

	valid := func() *UpsertPlanService {
		return &UpsertPlanService{Plan: PlanInput{
			Name: "Básico", GroupID: g.ID, IsActive: true,
			Periods: []PeriodInput{{Months: 1, PriceCents: 1990, IsActive: true}, {Months: 12, PriceCents: 19900, IsActive: true}},
		}}
	}

	require.NoError(t, valid().validate(ctx, groups, 500))

	s := valid()
	s.Plan.Name = "  "
	requireParamErr(t, s.validate(ctx, groups, 500), "nome vazio")

	s = valid()
	s.Plan.GroupID = 9999
	requireParamErr(t, s.validate(ctx, groups, 500), "grupo inexistente")

	s = valid()
	s.Plan.Periods[0].Months = 0
	requireParamErr(t, s.validate(ctx, groups, 500), "meses zero")

	s = valid()
	s.Plan.Periods[0].Months = 1000
	requireParamErr(t, s.validate(ctx, groups, 500), "meses absurdos")

	s = valid()
	s.Plan.Periods[0].PriceCents = -100
	requireParamErr(t, s.validate(ctx, groups, 500), "preço negativo")

	s = valid()
	s.Plan.Periods[0].PriceCents = 499
	requireParamErr(t, s.validate(ctx, groups, 500), "preço abaixo do mínimo do provedor")

	s = valid()
	s.Plan.Periods[1].Months = 1
	requireParamErr(t, s.validate(ctx, groups, 500), "dois períodos com a mesma duração")
}

func TestOrderActionRules(t *testing.T) {
	for _, st := range []order.Status{order.StatusPending, order.StatusExpired, order.StatusCancelled} {
		require.True(t, canMarkPaid(st), st)
	}
	for _, st := range []order.Status{order.StatusPaid, order.StatusRefunded} {
		require.False(t, canMarkPaid(st), st)
	}

	require.True(t, canCancel(order.StatusPending))
	for _, st := range []order.Status{order.StatusPaid, order.StatusRefunded, order.StatusExpired, order.StatusCancelled} {
		require.False(t, canCancel(st), st)
	}
}

func TestOrderListPageIndexIsOneBased(t *testing.T) {
	require.Equal(t, 0, pageIndex(0), "sem página vale a primeira")
	require.Equal(t, 0, pageIndex(1))
	require.Equal(t, 2, pageIndex(3))
	require.Equal(t, 0, pageIndex(-5))
}
