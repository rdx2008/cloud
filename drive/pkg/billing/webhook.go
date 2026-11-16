package billing

import (
	"context"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
)

// HandleEvent applies a payment provider notification. Unknown charges and unknown event types
// are ignored, so the provider can always be answered with success.
func (s *service) HandleEvent(ctx context.Context, ev *payment.Event) error {
	switch ev.Type {
	case "PAYMENT_CONFIRMED", "PAYMENT_RECEIVED":
		o, err := s.orderOf(ctx, ev)
		if err != nil || o == nil {
			return err
		}
		return s.Grant(ctx, o.ID)
	case "PAYMENT_REFUNDED", "PAYMENT_CHARGEBACK_REQUESTED":
		o, err := s.orderOf(ctx, ev)
		if err != nil || o == nil {
			return err
		}
		return s.Revoke(ctx, o.ID)
	case "PAYMENT_OVERDUE":
		return s.closePending(ctx, ev, order.StatusExpired)
	case "PAYMENT_DELETED":
		return s.closePending(ctx, ev, order.StatusCancelled)
	}
	return nil
}

func (s *service) orderOf(ctx context.Context, ev *payment.Event) (*ent.Order, error) {
	if ev.ChargeID == "" {
		return nil, nil
	}
	o, err := s.d.Orders.GetByAsaasID(ctx, ev.ChargeID)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return o, err
}

// closePending moves a still-pending order to a closed status; paid orders are never touched.
func (s *service) closePending(ctx context.Context, ev *payment.Event, to order.Status) error {
	o, err := s.orderOf(ctx, ev)
	if err != nil || o == nil || o.Status != order.StatusPending {
		return err
	}
	_, err = s.d.Orders.SetStatus(ctx, o.ID, to)
	return err
}
