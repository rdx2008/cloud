package billing

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
)

// plan loads an active plan and one of its active periods.
func (s *service) plan(ctx context.Context, planID, periodID int) (*ent.Plan, *ent.PlanPeriod, error) {
	p, err := s.d.Plans.Get(ctx, planID)
	if ent.IsNotFound(err) || (err == nil && !p.IsActive) {
		return nil, nil, ErrPlanUnavailable
	}
	if err != nil {
		return nil, nil, err
	}
	per, err := s.d.Plans.GetPeriod(ctx, periodID)
	if ent.IsNotFound(err) || (err == nil && (per.PlanID != p.ID || !per.IsActive)) {
		return nil, nil, ErrPlanUnavailable
	}
	if err != nil {
		return nil, nil, err
	}
	return p, per, nil
}

func (s *service) Quote(ctx context.Context, u *ent.User, planID, periodID int) (*Quote, error) {
	_, per, err := s.plan(ctx, planID, periodID)
	if err != nil {
		return nil, err
	}
	now := s.d.Now()
	price := per.PriceCents

	kind := order.KindNew
	var credit int64
	if u.PlanID != nil {
		if *u.PlanID == planID {
			kind = order.KindRenewal
		} else {
			kind = order.KindChange
			credit = s.currentCredit(ctx, u, now)
		}
	}

	charge, free := ChargeAfterCredit(price, credit, s.d.Settings.Billing(ctx).MinChargeCents)
	applied := price - charge
	if applied < 0 {
		applied = 0
	}
	var forfeited int64
	if credit > price {
		forfeited = credit - price
	}
	return &Quote{PriceCents: price, CreditCents: applied, ChargeCents: charge, Free: free, Kind: kind, ForfeitedCents: forfeited}, nil
}

// currentCredit is the value of what is left of everything the user prepaid on the current plan:
// the paid orders back to (and including) the one that started this stay on the plan, so early
// renewals count too. Orders of other plans, refunded and unpaid ones do not.
func (s *service) currentCredit(ctx context.Context, u *ent.User, now time.Time) int64 {
	if u.PlanID == nil {
		return 0
	}
	orders, err := s.d.Orders.ListByUser(ctx, u.ID) // newest first
	if err != nil {
		return 0
	}
	var total int64
	for _, o := range orders {
		if o.Status != order.StatusPaid || o.PlanID != *u.PlanID || o.PeriodStart == nil || o.PeriodEnd == nil {
			continue
		}
		total += ProrationCredit(o.AmountCents+o.CreditCents, *o.PeriodStart, *o.PeriodEnd, now)
		if o.Kind != order.KindRenewal {
			break
		}
	}
	return total
}

// isAdministrator reports whether the user belongs to a group with administrator permission.
func (s *service) isAdministrator(ctx context.Context, u *ent.User) (bool, error) {
	g, err := s.d.Groups.GetByID(ctx, u.GroupUsers)
	if err != nil {
		return false, fmt.Errorf("failed to load user group: %w", err)
	}
	return g.Permissions != nil && g.Permissions.Enabled(int(types.GroupPermissionIsAdmin)), nil
}

func (s *service) Checkout(ctx context.Context, u *ent.User, r CheckoutRequest) (*CheckoutResult, error) {
	taxInput := r.TaxID
	if taxInput == "" {
		taxInput = u.TaxID
	}
	taxID, ok := NormalizeTaxID(taxInput)
	if !ok {
		return nil, ErrInvalidTaxID
	}
	name, phoneInput := r.Name, r.Phone
	if name == "" {
		name = u.Nick
	}
	if phoneInput == "" {
		phoneInput = u.Phone
	}
	phone, ok := NormalizePhone(phoneInput)
	if !ok {
		return nil, ErrInvalidPhone
	}
	if admin, err := s.isAdministrator(ctx, u); err != nil {
		return nil, err
	} else if admin {
		return nil, ErrAdminUser
	}

	plan, per, err := s.plan(ctx, r.PlanID, r.PeriodID)
	if err != nil {
		return nil, err
	}
	quote, err := s.Quote(ctx, u, r.PlanID, r.PeriodID)
	if err != nil {
		return nil, err
	}

	// A user has at most one pending order: a new purchase replaces it.
	if err := s.cancelPending(ctx, u.ID); err != nil {
		return nil, err
	}

	now := s.d.Now()
	cfg := s.d.Settings.Billing(ctx)
	o, err := s.d.Orders.Create(ctx, &inventory.NewOrderArgs{
		UserID: u.ID, PlanID: plan.ID, PeriodID: per.ID, Kind: quote.Kind, Months: per.Months,
		AmountCents: quote.ChargeCents, CreditCents: quote.CreditCents,
		DueDate: now.Add(time.Duration(cfg.DueDays) * 24 * time.Hour),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create order: %w", err)
	}

	if quote.Free {
		if err := s.Grant(ctx, o.ID); err != nil {
			return nil, err
		}
		return &CheckoutResult{OrderID: o.ID, Free: true}, nil
	}

	customerID := providerCustomerID(cfg.Env, u.AsaasCustomerID)
	if customerID == "" {
		customerID, err = s.d.Provider.EnsureCustomer(ctx, payment.Customer{
			Name: name, TaxID: taxID, Email: u.Email, Phone: phone,
		})
		if err != nil {
			s.abandon(ctx, o.ID)
			return nil, fmt.Errorf("failed to create customer: %w", err)
		}
	}
	if _, err := s.d.Users.SetBilling(ctx, u.ID, taxID, phone, customerKey(cfg.Env, customerID)); err != nil {
		s.abandon(ctx, o.ID)
		return nil, fmt.Errorf("failed to save billing data: %w", err)
	}

	charge, err := s.d.Provider.CreateCharge(ctx, payment.ChargeRequest{
		CustomerID:  customerID,
		AmountCents: quote.ChargeCents,
		DueDate:     o.DueDate,
		Description: fmt.Sprintf("Plano %s (%d meses)", plan.Name, per.Months),
		ExternalRef: fmt.Sprint(o.ID),
	})
	if err != nil {
		s.abandon(ctx, o.ID)
		return nil, fmt.Errorf("failed to create charge: %w", err)
	}
	if _, err := s.d.Orders.SetCharge(ctx, o.ID, charge.ID, charge.PaymentURL); err != nil {
		return nil, fmt.Errorf("failed to save charge: %w", err)
	}

	return &CheckoutResult{OrderID: o.ID, PaymentURL: charge.PaymentURL, ChargeCents: quote.ChargeCents}, nil
}

// cancelPending cancels the user's pending order, also at the provider.
func (s *service) cancelPending(ctx context.Context, uid int) error {
	pending, err := s.d.Orders.PendingByUser(ctx, uid)
	if err != nil || pending == nil {
		return err
	}
	if _, err := s.d.Orders.SetStatus(ctx, pending.ID, order.StatusCancelled); err != nil {
		return err
	}
	if pending.AsaasPaymentID != nil {
		if err := s.d.Provider.CancelCharge(ctx, *pending.AsaasPaymentID); err != nil {
			s.d.Warn("failed to cancel charge %s at provider: %s", *pending.AsaasPaymentID, err)
		}
	}
	return nil
}

// abandon cancels an order whose charge could not be created.
func (s *service) abandon(ctx context.Context, orderID int) {
	if _, err := s.d.Orders.SetStatus(ctx, orderID, order.StatusCancelled); err != nil {
		s.d.Warn("failed to cancel order %d: %s", orderID, err)
	}
}
