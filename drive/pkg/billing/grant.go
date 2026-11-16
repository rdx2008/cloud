package billing

import (
	"context"
	"fmt"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory"
)

func (s *service) Grant(ctx context.Context, orderID int) error {
	o, err := s.d.Orders.GetByID(ctx, orderID)
	if ent.IsNotFound(err) {
		return fmt.Errorf("%w: order %d does not exist", ErrUnrecoverable, orderID)
	}
	if err != nil {
		return fmt.Errorf("failed to load order: %w", err)
	}
	plan, err := s.d.Plans.Get(ctx, o.PlanID)
	if ent.IsNotFound(err) {
		return fmt.Errorf("%w: plan %d of order %d was deleted", ErrUnrecoverable, o.PlanID, o.ID)
	}
	if err != nil {
		return fmt.Errorf("failed to load plan: %w", err)
	}
	if _, err := s.d.Groups.GetByID(ctx, plan.GroupID); ent.IsNotFound(err) {
		return fmt.Errorf("%w: group %d of plan %d was deleted", ErrUnrecoverable, plan.GroupID, plan.ID)
	} else if err != nil {
		return fmt.Errorf("failed to load group: %w", err)
	}

	orders, tx, ctx, err := inventory.WithTx(ctx, s.d.Orders)
	if err != nil {
		return err
	}
	users, _ := inventory.InheritTx(ctx, s.d.Users)

	u, err := users.GetByID(ctx, o.UserID)
	if ent.IsNotFound(err) {
		_ = inventory.Rollback(tx)
		return fmt.Errorf("%w: user %d does not exist", ErrUnrecoverable, o.UserID)
	}
	if err != nil {
		_ = inventory.Rollback(tx)
		return fmt.Errorf("failed to load user: %w", err)
	}

	now := s.d.Now()
	start := now
	var expires = AddMonths(now, o.Months)
	// Whatever the order kind says, a payment for the plan the user is already on adds time.
	sameActivePlan := u.PlanID != nil && *u.PlanID == o.PlanID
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
