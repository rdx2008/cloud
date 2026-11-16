package billing

import (
	"context"
	"fmt"

	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/inventory"
)

func (s *service) Grant(ctx context.Context, orderID int) error {
	o, err := s.d.Orders.GetByID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("failed to load order: %w", err)
	}
	plan, err := s.d.Plans.Get(ctx, o.PlanID)
	if err != nil {
		return fmt.Errorf("failed to load plan: %w", err)
	}

	orders, tx, ctx, err := inventory.WithTx(ctx, s.d.Orders)
	if err != nil {
		return err
	}
	users, _ := inventory.InheritTx(ctx, s.d.Users)

	u, err := users.GetByID(ctx, o.UserID)
	if err != nil {
		_ = inventory.Rollback(tx)
		return fmt.Errorf("failed to load user: %w", err)
	}

	now := s.d.Now()
	start := now
	var expires = AddMonths(now, o.Months)
	sameActivePlan := o.Kind == order.KindRenewal && u.PlanID != nil && *u.PlanID == o.PlanID
	if sameActivePlan {
		expires = NextExpiry(u.PlanExpiresAt, now, o.Months)
		if u.PlanExpiresAt != nil && u.PlanExpiresAt.After(now) {
			start = *u.PlanExpiresAt
		}
	}

	changed, err := orders.MarkPaid(ctx, o.ID, now, start, expires)
	if err != nil {
		_ = inventory.Rollback(tx)
		return fmt.Errorf("failed to mark order paid: %w", err)
	}
	if !changed {
		_ = inventory.Rollback(tx)
		return nil
	}

	args := inventory.SetPlanArgs{GroupID: &plan.GroupID, PlanID: &o.PlanID, OrderID: &o.ID, ExpiresAt: &expires}
	if u.PlanID == nil {
		// Only the first activation remembers where to return to.
		previous := u.GroupUsers
		args.PreviousGroupID = &previous
	}
	if _, err := users.SetPlan(ctx, u.ID, args); err != nil {
		_ = inventory.Rollback(tx)
		return fmt.Errorf("failed to apply plan: %w", err)
	}
	if err := inventory.Commit(tx); err != nil {
		return err
	}
	fireHooks(&activatedHooks, ctx, u.ID, plan.ID)
	subject, body := s.paidMail(ctx, u.Nick, plan.Name, expires)
	s.send(ctx, u, subject, body)
	return nil
}
