package billing

import (
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/stretchr/testify/require"
)

func TestQuoteNewRenewalAndChange(t *testing.T) {
	e := newEnv(t)
	proGroup := e.group("Pro")
	premiumGroup := e.group("Premium")
	basic, basicPer := e.plan("Básico", proGroup.ID, [2]int64{1, 10000})
	premium, premiumPer := e.plan("Premium", premiumGroup.ID, [2]int64{1, 20000})

	// (a) sem plano: preço cheio.
	u := e.user("a@example.com", e.free.ID)
	q, err := e.svc.Quote(e.ctx, u, basic.ID, basicPer[0].ID)
	require.NoError(t, err)
	require.Equal(t, int64(10000), q.PriceCents)
	require.Equal(t, int64(0), q.CreditCents)
	require.Equal(t, int64(10000), q.ChargeCents)
	require.False(t, q.Free)
	require.Equal(t, order.KindNew, q.Kind)

	// (b) mesmo plano: renovação, sem crédito.
	u = e.onPlan(u, basic, basicPer[0], e.now.Add(-20*24*time.Hour), e.now.Add(10*24*time.Hour), 10000)
	q, err = e.svc.Quote(e.ctx, u, basic.ID, basicPer[0].ID)
	require.NoError(t, err)
	require.Equal(t, order.KindRenewal, q.Kind)
	require.Equal(t, int64(0), q.CreditCents)
	require.Equal(t, int64(10000), q.ChargeCents)

	// (c) outro plano: o tempo que sobrou (10 de 30 dias de R$ 100,00) vira desconto.
	q, err = e.svc.Quote(e.ctx, u, premium.ID, premiumPer[0].ID)
	require.NoError(t, err)
	require.Equal(t, order.KindChange, q.Kind)
	require.Equal(t, int64(3333), q.CreditCents)
	require.Equal(t, int64(16667), q.ChargeCents)
	require.False(t, q.Free)
}

func TestQuoteCreditCoversEverythingIsFree(t *testing.T) {
	e := newEnv(t)
	proGroup := e.group("Pro")
	cheapGroup := e.group("Cheap")
	basic, basicPer := e.plan("Básico", proGroup.ID, [2]int64{1, 10000})
	cheap, cheapPer := e.plan("Barato", cheapGroup.ID, [2]int64{1, 3000})
	u := e.onPlan(e.user("a@example.com", e.free.ID), basic, basicPer[0], e.now.Add(-20*24*time.Hour), e.now.Add(10*24*time.Hour), 10000)

	q, err := e.svc.Quote(e.ctx, u, cheap.ID, cheapPer[0].ID)
	require.NoError(t, err)
	require.True(t, q.Free)
	require.Equal(t, int64(0), q.ChargeCents)
	require.Equal(t, int64(3000), q.CreditCents, "crédito aplicado nunca passa do preço")
}

func TestQuoteRemainderBelowMinimumChargesMinimum(t *testing.T) {
	e := newEnv(t)
	proGroup := e.group("Pro")
	otherGroup := e.group("Other")
	basic, basicPer := e.plan("Básico", proGroup.ID, [2]int64{1, 14400})
	other, otherPer := e.plan("Outro", otherGroup.ID, [2]int64{1, 5000})
	// 14400 pagos, 10 de 30 dias restantes: crédito de 4800 sobre preço de 5000.
	u := e.onPlan(e.user("a@example.com", e.free.ID), basic, basicPer[0], e.now.Add(-20*24*time.Hour), e.now.Add(10*24*time.Hour), 14400)

	q, err := e.svc.Quote(e.ctx, u, other.ID, otherPer[0].ID)
	require.NoError(t, err)
	require.False(t, q.Free)
	require.Equal(t, int64(500), q.ChargeCents)
	require.Equal(t, int64(4500), q.CreditCents)
}

func TestQuoteRejectsUnavailablePlanOrPeriod(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	other, otherPer := e.plan("Outro", g.ID, [2]int64{1, 9000})
	u := e.user("a@example.com", e.free.ID)

	_, err := e.svc.Quote(e.ctx, u, p.ID, otherPer[0].ID)
	require.ErrorIs(t, err, ErrPlanUnavailable, "período de outro plano")
	_, err = e.svc.Quote(e.ctx, u, 9999, per[0].ID)
	require.ErrorIs(t, err, ErrPlanUnavailable)

	_, err = e.db.Plan.UpdateOneID(other.ID).SetIsActive(false).Save(e.ctx)
	require.NoError(t, err)
	_, err = e.svc.Quote(e.ctx, u, other.ID, otherPer[0].ID)
	require.ErrorIs(t, err, ErrPlanUnavailable, "plano inativo")

	_, err = e.db.PlanPeriod.UpdateOneID(per[0].ID).SetIsActive(false).Save(e.ctx)
	require.NoError(t, err)
	_, err = e.svc.Quote(e.ctx, u, p.ID, per[0].ID)
	require.ErrorIs(t, err, ErrPlanUnavailable, "período inativo")
}

func TestCheckoutCreatesOrderAndCharge(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{6, 50000})
	u := e.user("a@example.com", e.free.ID)

	res, err := e.svc.Checkout(e.ctx, u, CheckoutRequest{
		PlanID: p.ID, PeriodID: per[0].ID, Name: "Maria Silva", TaxID: "529.982.247-25", Phone: "11999998888",
	})
	require.NoError(t, err)
	require.False(t, res.Free)
	require.Equal(t, "https://pay/1", res.PaymentURL)
	require.Equal(t, int64(50000), res.ChargeCents)

	require.Len(t, e.provider.charges, 1)
	ch := e.provider.charges[0]
	require.Equal(t, int64(50000), ch.AmountCents)
	require.Equal(t, "cus_1", ch.CustomerID)
	// (h) compra nova vence em billing_due_days (3) a partir de agora.
	require.Equal(t, e.now.Add(3*24*time.Hour), ch.DueDate)

	o, err := e.db.Order.Get(e.ctx, res.OrderID)
	require.NoError(t, err)
	require.Equal(t, order.StatusPending, o.Status)
	require.Equal(t, order.KindNew, o.Kind)
	require.Equal(t, 6, o.Months)
	require.Equal(t, "pay_1", *o.AsaasPaymentID)
	require.Equal(t, ch.ExternalRef, itoa(o.ID))

	// Dados do comprador ficam no usuário; o plano só muda quando o pagamento chega.
	got := e.reload(u)
	require.Equal(t, "52998224725", got.TaxID)
	require.Equal(t, "11999998888", got.Phone)
	require.Equal(t, "sandbox:cus_1", got.AsaasCustomerID)
	require.Equal(t, e.free.ID, got.GroupUsers)
	require.Nil(t, got.PlanID)
	require.Equal(t, "Maria Silva", e.provider.customers[0].Name)
	require.Equal(t, "52998224725", e.provider.customers[0].TaxID)
}

func TestCheckoutReplacesPendingOrderAndReusesCustomer(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000}, [2]int64{12, 100000})
	u := e.user("a@example.com", e.free.ID)
	req := CheckoutRequest{PlanID: p.ID, PeriodID: per[0].ID, Name: "Maria", TaxID: "52998224725", Phone: "11999998888"}

	first, err := e.svc.Checkout(e.ctx, u, req)
	require.NoError(t, err)
	u = e.reload(u)
	req.PeriodID = per[1].ID
	second, err := e.svc.Checkout(e.ctx, u, req)
	require.NoError(t, err)

	old, err := e.db.Order.Get(e.ctx, first.OrderID)
	require.NoError(t, err)
	require.Equal(t, order.StatusCancelled, old.Status)
	require.Equal(t, []string{"pay_1"}, e.provider.cancelled, "a cobrança anterior é cancelada no provedor")
	require.Len(t, e.provider.customers, 1, "o cliente do Asaas é criado uma vez")

	pending, err := e.svc.d.Orders.PendingByUser(e.ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, second.OrderID, pending.ID)
}

func TestCheckoutInvalidTaxIDCreatesNothing(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)

	for _, bad := range []string{"", "111.111.111-11", "529.982.247-24", "abc"} {
		_, err := e.svc.Checkout(e.ctx, u, CheckoutRequest{PlanID: p.ID, PeriodID: per[0].ID, Name: "Maria", TaxID: bad})
		require.ErrorIs(t, err, ErrInvalidTaxID, bad)
	}
	n, err := e.db.Order.Query().Count(e.ctx)
	require.NoError(t, err)
	require.Equal(t, 0, n)
	require.Empty(t, e.provider.charges)
}

func TestCheckoutUsesStoredTaxIDWhenRequestOmitsIt(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	u, err := e.db.User.UpdateOne(u).SetTaxID("52998224725").SetAsaasCustomerID("sandbox:cus_old").Save(e.ctx)
	require.NoError(t, err)

	_, err = e.svc.Checkout(e.ctx, u, CheckoutRequest{PlanID: p.ID, PeriodID: per[0].ID})
	require.NoError(t, err)
	require.Equal(t, "cus_old", e.provider.charges[0].CustomerID)
	require.Empty(t, e.provider.customers)
}

func TestCheckoutProviderFailureCancelsOrder(t *testing.T) {
	e := newEnv(t)
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	e.provider.failCharge = true

	_, err := e.svc.Checkout(e.ctx, u, CheckoutRequest{PlanID: p.ID, PeriodID: per[0].ID, Name: "Maria", TaxID: "52998224725"})
	require.Error(t, err)

	pending, err := e.svc.d.Orders.PendingByUser(e.ctx, u.ID)
	require.NoError(t, err)
	require.Nil(t, pending, "nenhum pedido pendente sem cobrança")
	n, err := e.db.Order.Query().Where(orderStatusCancelled).Count(e.ctx)
	require.NoError(t, err)
	require.Equal(t, 1, n)
}

func TestCheckoutFreeChangeGrantsWithoutProvider(t *testing.T) {
	e := newEnv(t)
	proGroup := e.group("Pro")
	cheapGroup := e.group("Cheap")
	basic, basicPer := e.plan("Básico", proGroup.ID, [2]int64{1, 10000})
	cheap, cheapPer := e.plan("Barato", cheapGroup.ID, [2]int64{1, 3000})
	u := e.onPlan(e.user("a@example.com", e.free.ID), basic, basicPer[0], e.now.Add(-20*24*time.Hour), e.now.Add(10*24*time.Hour), 10000)

	res, err := e.svc.Checkout(e.ctx, u, CheckoutRequest{PlanID: cheap.ID, PeriodID: cheapPer[0].ID, Name: "Maria", TaxID: "52998224725"})
	require.NoError(t, err)
	require.True(t, res.Free)
	require.Empty(t, e.provider.charges, "troca gratuita não cobra")
	require.Empty(t, e.provider.customers)

	got := e.reload(u)
	require.Equal(t, cheapGroup.ID, got.GroupUsers)
	require.Equal(t, cheap.ID, *got.PlanID)
	require.Equal(t, e.free.ID, *got.PreviousGroupID, "grupo de origem preservado")
	require.Equal(t, e.now.AddDate(0, 1, 0), *got.PlanExpiresAt, "novo vencimento conta a partir de agora")

	o, err := e.db.Order.Get(e.ctx, res.OrderID)
	require.NoError(t, err)
	require.Equal(t, order.StatusPaid, o.Status)
	require.Equal(t, int64(0), o.AmountCents)
	require.Equal(t, int64(3000), o.CreditCents)
}
