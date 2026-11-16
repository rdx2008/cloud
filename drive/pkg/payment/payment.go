// Package payment defines the thin boundary between billing and a payment provider.
package payment

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// Customer is the buyer as the provider needs to know them.
type Customer struct {
	Name, TaxID, Email, Phone string
}

// ChargeRequest asks the provider for one standalone charge.
type ChargeRequest struct {
	CustomerID  string
	AmountCents int64
	DueDate     time.Time
	Description string
	ExternalRef string // our Order id
}

// Charge is a created charge: its provider id and the page where the customer pays.
type Charge struct {
	ID, PaymentURL string
}

// Event is a parsed webhook notification.
type Event struct {
	Type        string
	ChargeID    string
	ExternalRef string
}

// RejectedError means the provider refused the request because of what the customer sent
// (an invalid phone number, a CPF it does not accept...). Message is safe to show to the customer.
type RejectedError struct{ Message string }

func (e *RejectedError) Error() string { return "payment: rejected: " + e.Message }

// ErrUnauthorized is returned by ParseWebhook when the webhook token does not match.
var ErrUnauthorized = errors.New("payment: webhook unauthorized")

// Provider is implemented once per payment provider.
type Provider interface {
	EnsureCustomer(ctx context.Context, c Customer) (string, error)
	CreateCharge(ctx context.Context, r ChargeRequest) (*Charge, error)
	CancelCharge(ctx context.Context, chargeID string) error
	Ping(ctx context.Context) error
	ParseWebhook(r *http.Request) (*Event, error)
}
