package billing

import (
	"context"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/ent/user"
	"github.com/stretchr/testify/require"
)

// subscriber is a paying user whose plan ends `endsIn` from the test clock.
func subscriber(e *env, endsIn time.Duration) (*ent.User, *ent.Plan, *ent.PlanPeriod, *ent.Group) {
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	u, err := e.db.User.UpdateOne(u).SetAsaasCustomerID("sandbox:cus_a").Save(e.ctx)
	require.NoError(e.t, err)
	end := e.now.Add(endsIn)
	u = e.onPlan(u, p, per[0], end.AddDate(0, -1, 0), end, 10000)
	return u, p, per[0], g
}

func (e *env) orders(u *ent.User) []*ent.Order {
	os, err := e.db.Order.Query().Where(order.UserID(u.ID)).Order(ent.Asc(order.FieldID)).All(e.ctx)
	require.NoError(e.t, err)
	return os
}

func TestLifecycleIssuesOneRenewalInvoiceInsideTheWindow(t *testing.T) {
	e := newEnv(t)
	u, p, per, _ := subscriber(e, 6*oneDay)
	initial := len(e.orders(u))

	require.NoError(t, e.svc.RunLifecycle(e.ctx))

	os := e.orders(u)
	require.Len(t, os, initial+1)
	inv := os[len(os)-1]
	require.Equal(t, order.KindRenewal, inv.Kind)
	require.Equal(t, order.StatusPending, inv.Status)
	require.Equal(t, p.ID, inv.PlanID)
	require.Equal(t, per.ID, inv.PeriodID)
	require.Equal(t, int64(10000), inv.AmountCents)
	require.Equal(t, e.now.Add(6*oneDay).Add(5*oneDay), inv.DueDate, "vence ao fim da tolerância")
	require.NotNil(t, inv.AsaasPaymentID)

	require.Len(t, e.provider.charges, 1)
	require.Equal(t, "cus_a", e.provider.charges[0].CustomerID)
	require.Len(t, e.mails, 1)
	require.Equal(t, "a@example.com", e.mails[0].To)
	require.Contains(t, e.mails[0].Body, "https://pay/1")
	require.Contains(t, e.mails[0].Body, "R$ 100,00")

	// Rodar de novo não cria outra fatura nem manda outro e-mail.
	require.NoError(t, e.svc.RunLifecycle(e.ctx))
	require.Len(t, e.orders(u), initial+1)
	require.Len(t, e.mails, 1)
}

func TestLifecycleReissuesWhenThePreviousInvoiceWasCancelled(t *testing.T) {
	e := newEnv(t)
	u, _, _, _ := subscriber(e, 6*oneDay)
	require.NoError(t, e.svc.RunLifecycle(e.ctx))
	n := len(e.orders(u))

	_, err := e.db.Order.Update().Where(order.UserID(u.ID), order.KindEQ(order.KindRenewal)).SetStatus(order.StatusCancelled).Save(e.ctx)
	require.NoError(t, err)
	require.NoError(t, e.svc.RunLifecycle(e.ctx))

	require.Len(t, e.orders(u), n+1, "fatura cancelada (por troca de plano) não deixa o cliente sem cobrança")
}

func TestLifecycleOutsideWindowDoesNothing(t *testing.T) {
	e := newEnv(t)
	u, _, _, _ := subscriber(e, 8*oneDay)
	initial := len(e.orders(u))

	require.NoError(t, e.svc.RunLifecycle(e.ctx))

	require.Len(t, e.orders(u), initial)
	require.Empty(t, e.mails)
	require.Empty(t, e.provider.charges)
}

func TestLifecycleNeverTouchesUsersWithoutExpiry(t *testing.T) {
	e := newEnv(t)
	g := e.group("VIP")
	vip := e.user("vip@example.com", g.ID) // grupo pago dado pelo admin, sem plano nem vencimento

	e.now = e.now.Add(400 * oneDay)
	require.NoError(t, e.svc.RunLifecycle(e.ctx))

	require.Equal(t, g.ID, e.reload(vip).GroupUsers)
	require.Empty(t, e.mails)
}

func TestLifecycleKeepsPaidGroupDuringGrace(t *testing.T) {
	e := newEnv(t)
	u, _, _, g := subscriber(e, -4*oneDay) // venceu há 4 dias, tolerância de 5

	require.NoError(t, e.svc.RunLifecycle(e.ctx))

	require.Equal(t, g.ID, e.reload(u).GroupUsers)
	require.NotNil(t, e.reload(u).PlanID)
}

func TestLifecycleDowngradesAfterGrace(t *testing.T) {
	var expiredFor []int
	resetHooks()
	t.Cleanup(resetHooks)
	OnExpired(func(ctx context.Context, userID, planID int) { expiredFor = append(expiredFor, userID) })

	e := newEnv(t)
	u, _, _, _ := subscriber(e, -6*oneDay)

	require.NoError(t, e.svc.RunLifecycle(e.ctx))

	got := e.reload(u)
	require.Equal(t, e.free.ID, got.GroupUsers, "volta ao grupo de origem")
	require.Nil(t, got.PlanID)
	require.Nil(t, got.PlanExpiresAt)
	require.Equal(t, []int{u.ID}, expiredFor)
	require.Len(t, e.mails, 1)
	require.Contains(t, e.mails[0].Subject, "expirou")
}

func TestLifecycleDowngradeFallsBackToDefaultGroupWhenOriginIsGone(t *testing.T) {
	e := newEnv(t)
	u, _, _, _ := subscriber(e, -6*oneDay)
	_, err := e.db.User.UpdateOne(u).SetPreviousGroupID(99999).Save(e.ctx)
	require.NoError(t, err)

	require.NoError(t, e.svc.RunLifecycle(e.ctx))

	require.Equal(t, e.free.ID, e.reload(u).GroupUsers, "grupo padrão quando o de origem não existe mais")
}

func TestLifecycleDowngradeKeepsGroupAdminChose(t *testing.T) {
	e := newEnv(t)
	u, _, _, _ := subscriber(e, -6*oneDay)
	other := e.group("Manual")
	_, err := e.db.User.UpdateOne(u).SetGroupID(other.ID).Save(e.ctx)
	require.NoError(t, err)

	require.NoError(t, e.svc.RunLifecycle(e.ctx))

	got := e.reload(u)
	require.Equal(t, other.ID, got.GroupUsers, "o grupo escolhido pelo admin é preservado")
	require.Nil(t, got.PlanID)
	require.Nil(t, got.PlanExpiresAt)
}

func TestLifecycleExpiresPendingOrdersAndCancelsTheCharge(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	late := e.pending(u, p, per[0], order.KindNew)
	_, err := e.db.Order.UpdateOneID(late.ID).SetDueDate(e.now.Add(-25 * time.Hour)).SetAsaasPaymentID("pay_old").Save(e.ctx)
	require.NoError(t, err)

	require.NoError(t, e.svc.RunLifecycle(e.ctx))

	got, err := e.db.Order.Get(e.ctx, late.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusExpired, got.Status)
	require.Equal(t, []string{"pay_old"}, e.provider.cancelled)
}

func TestLifecycleSkipsRenewalWhenUserHasNoProviderCustomer(t *testing.T) {
	e := newEnv(t)
	u, _, _, _ := subscriber(e, 6*oneDay)
	_, err := e.db.User.Update().Where(user.ID(u.ID)).SetAsaasCustomerID("").Save(e.ctx)
	require.NoError(t, err)
	initial := len(e.orders(u))

	require.NoError(t, e.svc.RunLifecycle(e.ctx))

	require.Len(t, e.orders(u), initial)
	require.Empty(t, e.provider.charges)
}

func TestLifecycleProviderFailureDoesNotStopTheRun(t *testing.T) {
	e := newEnv(t)
	u, _, _, _ := subscriber(e, 6*oneDay)
	e.provider.failCharge = true
	initial := len(e.orders(u))

	require.NoError(t, e.svc.RunLifecycle(e.ctx))

	require.Empty(t, e.mails)
	for _, o := range e.orders(u)[initial:] {
		require.Equal(t, order.StatusCancelled, o.Status, "sem cobrança, o pedido não fica pendente")
	}
}

func TestGrantSendsPaidMail(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	o := e.pending(u, p, per[0], order.KindNew)

	require.NoError(t, e.svc.Grant(e.ctx, o.ID))
	require.NoError(t, e.svc.Grant(e.ctx, o.ID))

	require.Len(t, e.mails, 1, "um e-mail por concessão, não por tentativa")
	require.Contains(t, e.mails[0].Body, "Básico")
	require.Contains(t, e.mails[0].Body, e.now.AddDate(0, 1, 0).Format("02/01/2006"))
}
