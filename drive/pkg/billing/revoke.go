package billing

import (
	"context"
	"fmt"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/inventory"
)

// Revoke takes back what a paid order granted (refund or chargeback): the order becomes refunded
// and its months leave the user's expiry. If nothing is left, the user is downgraded at once.
func (s *service) Revoke(ctx context.Context, orderID int) error {
	o, err := s.d.Orders.GetByID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("failed to load order: %w", err)
	}
	if o.Status != order.StatusPaid {
		return nil
	}

	orders, tx, ctx, err := inventory.WithTx(ctx, s.d.Orders)
	if err != nil {
		return err
	}
	users, _ := inventory.InheritTx(ctx, s.d.Users)

	changed, err := orders.MarkRefunded(ctx, o.ID)
	if err != nil {
		_ = inventory.Rollback(tx)
		return fmt.Errorf("failed to mark order refunded: %w", err)
	}
	if !changed {
		_ = inventory.Rollback(tx)
		return nil
	}

	u, err := users.GetByID(ctx, o.UserID)
	if err != nil {
		_ = inventory.Rollback(tx)
		return fmt.Errorf("failed to load user: %w", err)
	}
	downgradeNow := false
	if u.PlanID != nil && *u.PlanID == o.PlanID && u.PlanExpiresAt != nil {
		expiry := AddMonths(*u.PlanExpiresAt, -o.Months)
		if _, err := users.SetPlan(ctx, u.ID, inventory.SetPlanArgs{ExpiresAt: &expiry}); err != nil {
			_ = inventory.Rollback(tx)
			return fmt.Errorf("failed to update expiry: %w", err)
		}
		downgradeNow = !expiry.After(s.d.Now())
	}
	if err := inventory.Commit(tx); err != nil {
		return err
	}

	if downgradeNow {
		fresh, err := s.d.Users.GetByID(ctx, o.UserID)
		if err != nil {
			return fmt.Errorf("failed to reload user: %w", err)
		}
		if err := s.downgrade(ctx, fresh); err != nil {
			return err
		}
	}

	// The refunded order may have funded a later plan change through its credit. The user has moved
	// on to another plan, so take back the credited changes too: otherwise they keep the new plan free.
	if u.PlanID != nil && *u.PlanID != o.PlanID {
		return s.revokeFundedChanges(ctx, o, *u.PlanID)
	}
	return nil
}

// revokeFundedChanges revokes the paid, credited plan changes to currentPlan made after the refunded order.
func (s *service) revokeFundedChanges(ctx context.Context, refunded *ent.Order, currentPlan int) error {
	history, err := s.d.Orders.ListByUser(ctx, refunded.UserID)
	if err != nil {
		return err
	}
	for _, h := range history {
		if h.Kind == order.KindChange && h.Status == order.StatusPaid && h.CreditCents > 0 &&
			h.ID > refunded.ID && h.PlanID == currentPlan {
			if err := s.Revoke(ctx, h.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// downgrade ends a user's paid plan. The user returns to the group they came from, or to the
// default group when that is unknown or gone. A user an administrator already moved to another
// group keeps that group: only the plan fields are cleared. Files are never touched.
func (s *service) downgrade(ctx context.Context, u *ent.User) error {
	if u.PlanID == nil {
		return nil
	}
	planID := *u.PlanID

	args := inventory.SetPlanArgs{ClearPlan: true}
	plan, err := s.d.Plans.Get(ctx, planID)
	if err != nil && !ent.IsNotFound(err) {
		return fmt.Errorf("failed to load plan %d: %w", planID, err)
	}
	if err == nil && u.GroupUsers == plan.GroupID {
		target := s.d.Settings.DefaultGroup(ctx)
		if u.PreviousGroupID != nil {
			if _, err := s.d.Groups.GetByID(ctx, *u.PreviousGroupID); err == nil {
				target = *u.PreviousGroupID
			}
		}
		args.GroupID = &target
	}
	if _, err := s.d.Users.SetPlan(ctx, u.ID, args); err != nil {
		return fmt.Errorf("failed to downgrade user: %w", err)
	}
	fireHooks(&expiredHooks, ctx, u.ID, planID)
	return nil
}
