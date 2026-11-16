package billing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
	"github.com/cloudreve/Cloudreve/v4/pkg/setting"
)

const oneDay = 24 * time.Hour

// RunLifecycle runs the periodic subscription work: it issues renewal invoices ahead of expiry,
// expires unpaid invoices and downgrades users whose plan ended and whose grace period is over.
// A failure for one user is reported and does not stop the others.
func (s *service) RunLifecycle(ctx context.Context) error {
	now := s.d.Now()
	cfg := s.d.Settings.Billing(ctx)
	grace := time.Duration(cfg.GraceDays) * oneDay
	lead := time.Duration(cfg.RenewLeadDays) * oneDay

	return errors.Join(
		s.issueRenewals(ctx, now, cfg, grace, lead),
		s.expirePending(ctx, now),
		s.downgradeExpired(ctx, now, grace),
	)
}

func (s *service) issueRenewals(ctx context.Context, now time.Time, cfg *setting.BillingSetting, grace, lead time.Duration) error {
	users, err := s.d.Users.ListPlanExpiringBetween(ctx, now.Add(-grace), now.Add(lead))
	if err != nil {
		return fmt.Errorf("failed to list expiring plans: %w", err)
	}
	for _, u := range users {
		if err := s.issueRenewal(ctx, u, now, cfg); err != nil {
			s.d.Warn("failed to issue renewal invoice for user %d: %s", u.ID, err)
		}
	}
	return nil
}

// issueRenewal creates the next invoice of the user's current plan and period. It does nothing when
// the user already has a pending order, when an invoice was already issued for this expiry, or when
// the plan or period was retired.
func (s *service) issueRenewal(ctx context.Context, u *ent.User, now time.Time, cfg *setting.BillingSetting) error {
	if u.PlanID == nil || u.PlanOrderID == nil || u.PlanExpiresAt == nil || u.AsaasCustomerID == "" {
		return nil
	}
	expiry := *u.PlanExpiresAt

	pending, err := s.d.Orders.PendingByUser(ctx, u.ID)
	if err != nil || pending != nil {
		return err
	}
	history, err := s.d.Orders.ListByUser(ctx, u.ID)
	if err != nil {
		return err
	}
	for _, o := range history {
		// Invoices issued for this expiry are due on or after it; paid renewals moved the expiry forward.
		if o.Kind == order.KindRenewal && !o.DueDate.Before(expiry) {
			return nil
		}
	}

	current, err := s.d.Orders.GetByID(ctx, *u.PlanOrderID)
	if err != nil {
		return err
	}
	plan, period, err := s.plan(ctx, *u.PlanID, current.PeriodID)
	if errors.Is(err, ErrPlanUnavailable) {
		return nil
	}
	if err != nil {
		return err
	}

	due := expiry
	if earliest := now.Add(time.Duration(cfg.DueDays) * oneDay); due.Before(earliest) {
		due = earliest
	}
	o, err := s.d.Orders.Create(ctx, &inventory.NewOrderArgs{
		UserID: u.ID, PlanID: plan.ID, PeriodID: period.ID, Kind: order.KindRenewal,
		Months: period.Months, AmountCents: period.PriceCents, DueDate: due,
	})
	if err != nil {
		return err
	}
	charge, err := s.d.Provider.CreateCharge(ctx, payment.ChargeRequest{
		CustomerID:  u.AsaasCustomerID,
		AmountCents: period.PriceCents,
		DueDate:     due,
		Description: fmt.Sprintf("Renovação do plano %s (%d meses)", plan.Name, period.Months),
		ExternalRef: fmt.Sprint(o.ID),
	})
	if err != nil {
		s.abandon(ctx, o.ID)
		return err
	}
	if _, err := s.d.Orders.SetCharge(ctx, o.ID, charge.ID, charge.PaymentURL); err != nil {
		return err
	}

	subject, body := s.invoiceMail(ctx, u.Nick, plan.Name, period.PriceCents, due, charge.PaymentURL)
	s.send(ctx, u, subject, body)
	return nil
}

func (s *service) expirePending(ctx context.Context, now time.Time) error {
	expired, err := s.d.Orders.ExpirePendingBefore(ctx, now)
	if err != nil {
		return fmt.Errorf("failed to expire pending orders: %w", err)
	}
	for _, o := range expired {
		if o.AsaasPaymentID == nil {
			continue
		}
		if err := s.d.Provider.CancelCharge(ctx, *o.AsaasPaymentID); err != nil {
			s.d.Warn("failed to cancel charge %s at provider: %s", *o.AsaasPaymentID, err)
		}
	}
	return nil
}

func (s *service) downgradeExpired(ctx context.Context, now time.Time, grace time.Duration) error {
	users, err := s.d.Users.ListPlanExpiredBefore(ctx, now.Add(-grace))
	if err != nil {
		return fmt.Errorf("failed to list expired plans: %w", err)
	}
	for _, u := range users {
		planName := ""
		if u.PlanID != nil {
			if plan, err := s.d.Plans.Get(ctx, *u.PlanID); err == nil {
				planName = plan.Name
			}
		}
		if err := s.downgrade(ctx, u); err != nil {
			s.d.Warn("failed to downgrade user %d: %s", u.ID, err)
			continue
		}
		subject, body := s.downgradeMail(ctx, u.Nick, planName)
		s.send(ctx, u, subject, body)
	}
	return nil
}
