package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/stretchr/testify/require"
)

const goodTaxID = "52998224725"

// C1: a refund of the order that funded a plan change must also take back the change.
func TestRevokeAfterPlanChangeAlsoRevokesTheChangeItFunded(t *testing.T) {
	e := newEnv(t)
	gA, gB := e.group("A"), e.group("B")
	a, aPer := e.plan("A", gA.ID, [2]int64{1, 10000})
	b, bPer := e.plan("B", gB.ID, [2]int64{1, 3000})
	u := e.user("a@example.com", e.free.ID)
	first := e.pending(u, a, aPer[0], order.KindNew)
	require.NoError(t, e.svc.Grant(e.ctx, first.ID))

	res, err := e.svc.Checkout(e.ctx, e.reload(u), CheckoutRequest{PlanID: b.ID, PeriodID: bPer[0].ID, Name: "Maria", TaxID: goodTaxID})
	require.NoError(t, err)
	require.True(t, res.Free, "o crédito do plano A cobre o plano B")
	require.Equal(t, b.ID, *e.reload(u).PlanID)

	require.NoError(t, e.svc.Revoke(e.ctx, first.ID))

	got := e.reload(u)
	require.Nil(t, got.PlanID, "estorno do pagamento que financiou a troca tira o plano novo também")
	require.Equal(t, e.free.ID, got.GroupUsers)
	change, err := e.db.Order.Get(e.ctx, res.OrderID)
	require.NoError(t, err)
	require.Equal(t, order.StatusRefunded, change.Status)
}

// C2: a paid order whose plan was deleted can never be granted; that must be a permanent, recognisable error.
func TestGrantWithDeletedPlanIsUnrecoverable(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	o := e.pending(u, p, per[0], order.KindNew)
	require.NoError(t, e.db.Plan.DeleteOneID(p.ID).Exec(e.ctx))

	err := e.svc.Grant(e.ctx, o.ID)

	require.ErrorIs(t, err, ErrUnrecoverable)
	require.Nil(t, e.reload(u).PlanID)
}

func TestGrantWithDeletedGroupIsUnrecoverable(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	o := e.pending(u, p, per[0], order.KindNew)
	require.NoError(t, e.db.Group.DeleteOneID(g.ID).Exec(e.ctx))

	require.ErrorIs(t, e.svc.Grant(e.ctx, o.ID), ErrUnrecoverable)
	require.Equal(t, e.free.ID, e.reload(u).GroupUsers, "usuário nunca vai para um grupo apagado")
}

// I1: when the credit is bigger than the new price the customer is told how much is forfeited.
func TestQuoteReportsForfeitedCredit(t *testing.T) {
	e := newEnv(t)
	proGroup, cheapGroup := e.group("Pro"), e.group("Cheap")
	basic, basicPer := e.plan("Básico", proGroup.ID, [2]int64{1, 10000})
	cheap, cheapPer := e.plan("Barato", cheapGroup.ID, [2]int64{1, 3000})
	u := e.onPlan(e.user("a@example.com", e.free.ID), basic, basicPer[0], e.now.Add(-20*oneDay), e.now.Add(10*oneDay), 10000)

	q, err := e.svc.Quote(e.ctx, u, cheap.ID, cheapPer[0].ID)
	require.NoError(t, err)
	require.True(t, q.Free)
	require.Equal(t, int64(333), q.ForfeitedCents, "3333 de crédito - 3000 de preço")

	q, err = e.svc.Quote(e.ctx, u, basic.ID, basicPer[0].ID)
	require.NoError(t, err)
	require.Equal(t, int64(0), q.ForfeitedCents)
}

// I2: credit counts every prepaid order of the current stint, not only the latest one.
func TestQuoteCreditSumsStackedRenewals(t *testing.T) {
	e := newEnv(t)
	gA, gB := e.group("A"), e.group("B")
	a, aPer := e.plan("A", gA.ID, [2]int64{1, 10000})
	b, bPer := e.plan("B", gB.ID, [2]int64{1, 50000})
	u := e.user("a@example.com", e.free.ID)
	first := e.pending(u, a, aPer[0], order.KindNew)
	require.NoError(t, e.svc.Grant(e.ctx, first.ID))
	early := e.pending(e.reload(u), a, aPer[0], order.KindRenewal)
	require.NoError(t, e.svc.Grant(e.ctx, early.ID))

	q, err := e.svc.Quote(e.ctx, e.reload(u), b.ID, bPer[0].ID)
	require.NoError(t, err)
	require.Equal(t, int64(20000), q.CreditCents, "período em curso mais o renovado adiantado")
	require.Equal(t, int64(30000), q.ChargeCents)
}

// I3: the renewal invoice stays payable through the grace period and is not killed the same day.
func TestRenewalInvoiceStaysPayableThroughGrace(t *testing.T) {
	e := newEnv(t)
	u, _, _, _ := subscriber(e, 6*oneDay)
	initial := len(e.orders(u))
	require.NoError(t, e.svc.RunLifecycle(e.ctx))
	inv := e.orders(u)[initial]
	require.Equal(t, e.now.Add(6*oneDay).Add(5*oneDay), inv.DueDate, "vence no fim da tolerância")

	e.now = e.now.Add(6*oneDay + time.Hour) // acabou de vencer o plano
	require.NoError(t, e.svc.RunLifecycle(e.ctx))

	got, err := e.db.Order.Get(e.ctx, inv.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusPending, got.Status)
	require.Empty(t, e.provider.cancelled)
}

func TestPendingOrderIsNotExpiredOnItsDueDay(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	o := e.pending(u, p, per[0], order.KindNew)
	_, err := e.db.Order.UpdateOneID(o.ID).SetDueDate(e.now.Add(-2 * time.Hour)).Save(e.ctx)
	require.NoError(t, err)

	require.NoError(t, e.svc.RunLifecycle(e.ctx))

	got, err := e.db.Order.Get(e.ctx, o.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusPending, got.Status, "um dia de folga depois do vencimento")
}

// I4: a stale order of the plan the user is already on adds time instead of resetting it.
func TestGrantNewOrderOfTheActivePlanAddsToExpiry(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	first := e.pending(u, p, per[0], order.KindNew)
	second := e.pending(u, p, per[0], order.KindNew) // clique duplo: dois pedidos "novos"

	require.NoError(t, e.svc.Grant(e.ctx, first.ID))
	require.NoError(t, e.svc.Grant(e.ctx, second.ID))

	require.Equal(t, e.now.AddDate(0, 2, 0), *e.reload(u).PlanExpiresAt, "pagou duas vezes, ganhou dois períodos")
}

func TestMarkingAnOldOrderPaidNeverShortensTheExpiry(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000}, [2]int64{12, 100000})
	u := e.user("a@example.com", e.free.ID)
	long := e.pending(u, p, per[1], order.KindNew)
	require.NoError(t, e.svc.Grant(e.ctx, long.ID))
	old := e.pending(e.reload(u), p, per[0], order.KindNew)
	_, err := e.db.Order.UpdateOneID(old.ID).SetStatus(order.StatusCancelled).Save(e.ctx)
	require.NoError(t, err)

	require.NoError(t, e.svc.Grant(e.ctx, old.ID))

	require.Equal(t, e.now.AddDate(1, 1, 0), *e.reload(u).PlanExpiresAt)
}

// I5: a transient failure reading the plan must not clear the user's plan at downgrade.
type failingPlans struct{ inventory.PlanClient }

func (failingPlans) Get(ctx context.Context, id int) (*ent.Plan, error) {
	return nil, errors.New("db down")
}

func TestDowngradeDoesNotClearPlanOnTransientError(t *testing.T) {
	e := newEnv(t)
	u, _, _, g := subscriber(e, -6*oneDay)
	e.svc.d.Plans = failingPlans{e.svc.d.Plans}

	require.NoError(t, e.svc.RunLifecycle(e.ctx), "falhas por usuário são só avisadas")

	got := e.reload(u)
	require.NotNil(t, got.PlanID, "erro transitório não limpa o plano")
	require.Equal(t, g.ID, got.GroupUsers)
}

// I6: a customer id created in another environment is not reused.
func TestCheckoutIgnoresCustomerFromAnotherEnvironment(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	u, err := e.db.User.UpdateOne(u).SetTaxID(goodTaxID).SetAsaasCustomerID("production:cus_old").Save(e.ctx)
	require.NoError(t, err)

	_, err = e.svc.Checkout(e.ctx, u, CheckoutRequest{PlanID: p.ID, PeriodID: per[0].ID, Name: "Maria"})
	require.NoError(t, err)

	require.Len(t, e.provider.customers, 1, "o cliente do outro ambiente não existe aqui")
	require.Equal(t, "cus_1", e.provider.charges[0].CustomerID)
	require.Equal(t, "sandbox:cus_1", e.reload(u).AsaasCustomerID)
}

// I7: administrators cannot buy a plan (it would take their admin group away).
func TestCheckoutRejectsAdministrators(t *testing.T) {
	e := newEnv(t)
	bs := &boolset.BooleanSet{}
	boolset.Set(types.GroupPermissionIsAdmin, true, bs)
	adminGroup, err := e.db.Group.Create().SetName("Admin").SetPermissions(bs).Save(e.ctx)
	require.NoError(t, err)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	admin := e.user("root@example.com", adminGroup.ID)

	_, err = e.svc.Checkout(e.ctx, admin, CheckoutRequest{PlanID: p.ID, PeriodID: per[0].ID, Name: "Admin", TaxID: goodTaxID})

	require.ErrorIs(t, err, ErrAdminUser)
	require.Empty(t, e.provider.charges)
	require.Equal(t, adminGroup.ID, e.reload(admin).GroupUsers)
}

// I8: phone numbers are validated, and provider rejections are told to the customer.
func TestNormalizePhone(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"", "", true},
		{"(11) 99999-8888", "11999998888", true},
		{"+55 11 99999-8888", "11999998888", true},
		{"1133334444", "1133334444", true},
		{"123", "", false},
		{"abcdefghij", "", false},
		{"119999988889999", "", false},
	}
	for _, tt := range tests {
		got, ok := NormalizePhone(tt.in)
		require.Equal(t, tt.ok, ok, tt.in)
		require.Equal(t, tt.want, got, tt.in)
	}
}

func TestCheckoutInvalidPhoneCreatesNothing(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)

	_, err := e.svc.Checkout(e.ctx, u, CheckoutRequest{PlanID: p.ID, PeriodID: per[0].ID, Name: "Maria", TaxID: goodTaxID, Phone: "123"})

	require.ErrorIs(t, err, ErrInvalidPhone)
	n, err := e.db.Order.Query().Count(e.ctx)
	require.NoError(t, err)
	require.Equal(t, 0, n)
}
