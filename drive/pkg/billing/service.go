package billing

import (
	"context"
	"errors"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
	"github.com/cloudreve/Cloudreve/v4/pkg/setting"
)

var (
	// ErrPlanUnavailable means the plan or period does not exist, is inactive, or does not match.
	ErrPlanUnavailable = errors.New("billing: plan or period unavailable")
	// ErrInvalidTaxID means the CPF/CNPJ failed validation.
	ErrInvalidTaxID = errors.New("billing: invalid tax id")
	// ErrInvalidPhone means the phone number failed validation.
	ErrInvalidPhone = errors.New("billing: invalid phone")
	// ErrAdminUser means administrators cannot buy plans: the plan group would replace their admin group.
	ErrAdminUser = errors.New("billing: administrators cannot buy plans")
	// ErrUnrecoverable marks a failure that retrying can never fix (the order, plan, group or user is gone).
	// Webhook handlers answer success for it instead of asking the provider to retry forever.
	ErrUnrecoverable = errors.New("billing: unrecoverable")
)

// Deps are the collaborators of the billing service.
type Deps struct {
	Users    inventory.UserClient
	Groups   inventory.GroupClient
	Plans    inventory.PlanClient
	Orders   inventory.OrderClient
	Provider payment.Provider
	Settings setting.Provider
	// Mail sends one e-mail; nil disables e-mail.
	Mail func(ctx context.Context, to, subject, body string) error
	// Warn reports non-fatal problems; nil discards them.
	Warn func(format string, args ...any)
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
}

// Quote is the price a user would pay for a plan period right now.
type Quote struct {
	PriceCents  int64
	CreditCents int64 // value of the unused current plan applied to this purchase
	ChargeCents int64
	Free        bool
	Kind        order.Kind
	// ForfeitedCents is credit that exceeds the new price and is lost by the change.
	ForfeitedCents int64
}

// CheckoutRequest is what the user submits to buy a plan period.
type CheckoutRequest struct {
	PlanID, PeriodID int
	// Name, TaxID and Phone fall back to what is already stored on the user.
	Name, TaxID, Phone string
}

// CheckoutResult is the created order and where to pay it.
type CheckoutResult struct {
	OrderID     int
	PaymentURL  string
	ChargeCents int64
	Free        bool
}

// Service is the plan and subscription lifecycle.
type Service interface {
	Quote(ctx context.Context, u *ent.User, planID, periodID int) (*Quote, error)
	Checkout(ctx context.Context, u *ent.User, r CheckoutRequest) (*CheckoutResult, error)
	// Grant applies a paid order to its user. It is idempotent: a second call changes nothing.
	Grant(ctx context.Context, orderID int) error
	// Revoke takes back a paid order after a refund or chargeback.
	Revoke(ctx context.Context, orderID int) error
	// HandleEvent applies a payment provider notification.
	HandleEvent(ctx context.Context, ev *payment.Event) error
	// RunLifecycle issues renewal invoices, expires unpaid ones and downgrades ended plans.
	RunLifecycle(ctx context.Context) error
}

type service struct {
	d Deps
}

// NewService builds the billing service.
func NewService(d Deps) Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Warn == nil {
		d.Warn = func(string, ...any) {}
	}
	return &service{d: d}
}
