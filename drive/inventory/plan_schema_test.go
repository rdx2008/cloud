package inventory

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/stretchr/testify/require"
)

func TestPlanSchema(t *testing.T) {
	ctx := context.Background()
	client := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "plan.db"))
	t.Cleanup(func() { require.NoError(t, client.Close()) })

	plan, err := client.Plan.Create().SetName("Básico").SetGroupID(2).Save(ctx)
	require.NoError(t, err)
	require.True(t, plan.IsActive)
	_, err = client.PlanPeriod.Create().SetPlanID(plan.ID).SetMonths(1).SetPriceCents(1990).Save(ctx)
	require.NoError(t, err)
	period6, err := client.PlanPeriod.Create().SetPlanID(plan.ID).SetMonths(6).SetPriceCents(9990).Save(ctx)
	require.NoError(t, err)

	newOrder := func() *ent.OrderCreate {
		return client.Order.Create().
			SetUserID(1).SetPlanID(plan.ID).SetPeriodID(period6.ID).
			SetKind(order.KindNew).SetMonths(6).SetAmountCents(9990).
			SetStatus(order.StatusPending).SetDueDate(time.Now().Add(72 * time.Hour))
	}

	_, err = newOrder().SetAsaasPaymentID("pay_1").Save(ctx)
	require.NoError(t, err)
	_, err = newOrder().SetAsaasPaymentID("pay_1").Save(ctx)
	require.Error(t, err, "asaas_payment_id repetido deve falhar")

	_, err = newOrder().Save(ctx)
	require.NoError(t, err)
	_, err = newOrder().Save(ctx)
	require.NoError(t, err, "dois pedidos sem asaas_payment_id devem coexistir")
}
