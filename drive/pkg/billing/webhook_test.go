package billing

import (
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
	"github.com/stretchr/testify/require"
)

func chargedOrder(t *testing.T, e *env, kind order.Kind) (*orderFixture, error) {
	t.Helper()
	g := e.group("Pro")
	p, per := e.plan("Básico", g.ID, [2]int64{1, 10000})
	u := e.user("a@example.com", e.free.ID)
	o := e.pending(u, p, per[0], kind)
	_, err := e.db.Order.UpdateOneID(o.ID).SetAsaasPaymentID("pay_77").SetPaymentURL("https://pay/77").Save(e.ctx)
	return &orderFixture{userID: u.ID, planID: p.ID, groupID: g.ID, orderID: o.ID}, err
}

type orderFixture struct{ userID, planID, groupID, orderID int }

func TestHandleEventReceivedThenConfirmedGrantsOnce(t *testing.T) {
	e := newEnv(t)
	f, err := chargedOrder(t, e, order.KindNew)
	require.NoError(t, err)

	require.NoError(t, e.svc.HandleEvent(e.ctx, &payment.Event{Type: "PAYMENT_RECEIVED", ChargeID: "pay_77"}))
	u, err := e.db.User.Get(e.ctx, f.userID)
	require.NoError(t, err)
	first := *u.PlanExpiresAt

	e.now = e.now.Add(2 * time.Hour)
	require.NoError(t, e.svc.HandleEvent(e.ctx, &payment.Event{Type: "PAYMENT_CONFIRMED", ChargeID: "pay_77"}))
	require.NoError(t, e.svc.HandleEvent(e.ctx, &payment.Event{Type: "PAYMENT_CONFIRMED", ChargeID: "pay_77"}))

	u, err = e.db.User.Get(e.ctx, f.userID)
	require.NoError(t, err)
	require.Equal(t, first, *u.PlanExpiresAt, "eventos repetidos ou fora de ordem concedem uma vez só")
	require.Equal(t, f.groupID, u.GroupUsers)
}

func TestHandleEventUnknownChargeAndUnknownTypeAreNoOps(t *testing.T) {
	e := newEnv(t)
	f, err := chargedOrder(t, e, order.KindNew)
	require.NoError(t, err)

	require.NoError(t, e.svc.HandleEvent(e.ctx, &payment.Event{Type: "PAYMENT_RECEIVED", ChargeID: "pay_does_not_exist"}))
	require.NoError(t, e.svc.HandleEvent(e.ctx, &payment.Event{Type: "PAYMENT_CREATED", ChargeID: "pay_77"}))
	require.NoError(t, e.svc.HandleEvent(e.ctx, &payment.Event{Type: "SOMETHING_NEW", ChargeID: "pay_77"}))

	u, err := e.db.User.Get(e.ctx, f.userID)
	require.NoError(t, err)
	require.Nil(t, u.PlanID)
	o, err := e.db.Order.Get(e.ctx, f.orderID)
	require.NoError(t, err)
	require.Equal(t, order.StatusPending, o.Status)
}

func TestHandleEventRefundAndChargebackRevoke(t *testing.T) {
	for _, evType := range []string{"PAYMENT_REFUNDED", "PAYMENT_CHARGEBACK_REQUESTED"} {
		t.Run(evType, func(t *testing.T) {
			e := newEnv(t)
			f, err := chargedOrder(t, e, order.KindNew)
			require.NoError(t, err)
			require.NoError(t, e.svc.HandleEvent(e.ctx, &payment.Event{Type: "PAYMENT_RECEIVED", ChargeID: "pay_77"}))

			require.NoError(t, e.svc.HandleEvent(e.ctx, &payment.Event{Type: evType, ChargeID: "pay_77"}))

			o, err := e.db.Order.Get(e.ctx, f.orderID)
			require.NoError(t, err)
			require.Equal(t, order.StatusRefunded, o.Status)
			u, err := e.db.User.Get(e.ctx, f.userID)
			require.NoError(t, err)
			require.Nil(t, u.PlanID)
			require.Equal(t, e.free.ID, u.GroupUsers)
		})
	}
}

func TestHandleEventOverdueAndDeletedOnlyTouchPendingOrders(t *testing.T) {
	e := newEnv(t)
	f, err := chargedOrder(t, e, order.KindNew)
	require.NoError(t, err)

	require.NoError(t, e.svc.HandleEvent(e.ctx, &payment.Event{Type: "PAYMENT_OVERDUE", ChargeID: "pay_77"}))
	o, err := e.db.Order.Get(e.ctx, f.orderID)
	require.NoError(t, err)
	require.Equal(t, order.StatusExpired, o.Status)

	// Pagamento atrasado ainda concede: o dinheiro entrou.
	require.NoError(t, e.svc.HandleEvent(e.ctx, &payment.Event{Type: "PAYMENT_RECEIVED", ChargeID: "pay_77"}))
	o, err = e.db.Order.Get(e.ctx, f.orderID)
	require.NoError(t, err)
	require.Equal(t, order.StatusPaid, o.Status)

	// Pedido pago não é afetado por exclusão ou atraso posteriores.
	require.NoError(t, e.svc.HandleEvent(e.ctx, &payment.Event{Type: "PAYMENT_DELETED", ChargeID: "pay_77"}))
	require.NoError(t, e.svc.HandleEvent(e.ctx, &payment.Event{Type: "PAYMENT_OVERDUE", ChargeID: "pay_77"}))
	o, err = e.db.Order.Get(e.ctx, f.orderID)
	require.NoError(t, err)
	require.Equal(t, order.StatusPaid, o.Status)
}

func TestHandleEventDeletedCancelsPending(t *testing.T) {
	e := newEnv(t)
	f, err := chargedOrder(t, e, order.KindNew)
	require.NoError(t, err)

	require.NoError(t, e.svc.HandleEvent(e.ctx, &payment.Event{Type: "PAYMENT_DELETED", ChargeID: "pay_77"}))
	o, err := e.db.Order.Get(e.ctx, f.orderID)
	require.NoError(t, err)
	require.Equal(t, order.StatusCancelled, o.Status)
}
