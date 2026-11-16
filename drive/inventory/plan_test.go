package inventory

import (
	"testing"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/stretchr/testify/require"
)

func TestPlanClientUpsertAndList(t *testing.T) {
	c, ctx := newBillingDB(t)
	g := mkGroup(t, c, "Pro")
	pc := NewPlanClient(c)

	created, err := pc.Upsert(ctx, &ent.Plan{Name: "Pro", GroupID: g.ID, IsActive: true, SortOrder: 2}, []*ent.PlanPeriod{
		{Months: 12, PriceCents: 99000, IsActive: true},
		{Months: 1, PriceCents: 9900, IsActive: true},
		{Months: 6, PriceCents: 50000, IsActive: false},
	})
	require.NoError(t, err)
	require.NotZero(t, created.ID)

	_, err = pc.Upsert(ctx, &ent.Plan{Name: "Inativo", GroupID: g.ID, IsActive: false}, nil)
	require.NoError(t, err)

	active, err := pc.ListActive(ctx)
	require.NoError(t, err)
	require.Len(t, active, 1, "plano inativo não aparece")
	require.Equal(t, "Pro", active[0].Name)
	require.Len(t, active[0].Edges.Periods, 2, "período inativo não aparece")
	require.Equal(t, 1, active[0].Edges.Periods[0].Months, "períodos em ordem crescente de meses")
	require.Equal(t, 12, active[0].Edges.Periods[1].Months)

	all, err := pc.ListAll(ctx)
	require.NoError(t, err)
	require.Len(t, all, 2)

	// Atualizar: remove o período de 12 meses, mantém o de 1 mês e acrescenta um de 3.
	got, err := pc.Get(ctx, created.ID)
	require.NoError(t, err)
	var keep *ent.PlanPeriod
	for _, p := range got.Edges.Periods {
		if p.Months == 1 {
			keep = p
		}
	}
	require.NotNil(t, keep)
	_, err = pc.Upsert(ctx, &ent.Plan{ID: created.ID, Name: "Pro+", GroupID: g.ID, IsActive: true}, []*ent.PlanPeriod{
		{ID: keep.ID, Months: 1, PriceCents: 8900, IsActive: true},
		{Months: 3, PriceCents: 25000, IsActive: true},
	})
	require.NoError(t, err)

	got, err = pc.Get(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, "Pro+", got.Name)
	require.Len(t, got.Edges.Periods, 2)
	months := []int{got.Edges.Periods[0].Months, got.Edges.Periods[1].Months}
	require.ElementsMatch(t, []int{1, 3}, months)

	per, err := pc.GetPeriod(ctx, keep.ID)
	require.NoError(t, err)
	require.Equal(t, int64(8900), per.PriceCents)
}

func TestPlanClientDeleteBlockedByUsers(t *testing.T) {
	c, ctx := newBillingDB(t)
	g := mkGroup(t, c, "Pro")
	plan, _ := mkPlan(t, c, g.ID)
	u := mkUser(t, c, "a@example.com", g.ID)
	_, err := c.User.UpdateOne(u).SetPlanID(plan.ID).Save(ctx)
	require.NoError(t, err)

	pc := NewPlanClient(c)
	require.Error(t, pc.Delete(ctx, plan.ID), "plano em uso não pode ser apagado")

	_, err = c.User.UpdateOne(u).ClearPlanID().Save(ctx)
	require.NoError(t, err)
	require.NoError(t, pc.Delete(ctx, plan.ID))
	_, err = pc.Get(ctx, plan.ID)
	require.Error(t, err)
}
