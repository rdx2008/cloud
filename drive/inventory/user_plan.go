package inventory

import (
	"context"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/user"
)

// SetPlanArgs describes a change to a user's paid plan state. When ClearPlan is set, the plan,
// order, expiry and previous-group fields are cleared and the other plan fields are ignored.
// GroupID, when set, also moves the user to that group.
type SetPlanArgs struct {
	GroupID         *int
	PlanID          *int
	OrderID         *int
	ExpiresAt       *time.Time
	PreviousGroupID *int
	ClearPlan       bool
}

func (c *userClient) SetPlan(ctx context.Context, uid int, a SetPlanArgs) (*ent.User, error) {
	upd := c.client.User.UpdateOneID(uid)
	if a.GroupID != nil {
		upd.SetGroupID(*a.GroupID)
	}
	if a.ClearPlan {
		upd.ClearPlanID().ClearPlanOrderID().ClearPlanExpiresAt().ClearPreviousGroupID()
	} else {
		if a.PlanID != nil {
			upd.SetPlanID(*a.PlanID)
		}
		if a.OrderID != nil {
			upd.SetPlanOrderID(*a.OrderID)
		}
		if a.ExpiresAt != nil {
			upd.SetPlanExpiresAt(*a.ExpiresAt)
		}
		if a.PreviousGroupID != nil {
			upd.SetPreviousGroupID(*a.PreviousGroupID)
		}
	}
	return upd.Save(ctx)
}

func (c *userClient) ListPlanExpiringBetween(ctx context.Context, from, to time.Time) ([]*ent.User, error) {
	return c.client.User.Query().
		Where(user.PlanExpiresAtNotNil(), user.PlanExpiresAtGTE(from), user.PlanExpiresAtLTE(to)).
		All(ctx)
}

func (c *userClient) ListPlanExpiredBefore(ctx context.Context, t time.Time) ([]*ent.User, error) {
	return c.client.User.Query().
		Where(user.PlanExpiresAtNotNil(), user.PlanExpiresAtLT(t)).
		All(ctx)
}

func (c *userClient) SetBilling(ctx context.Context, uid int, taxID, phone, customerID string) (*ent.User, error) {
	return c.client.User.UpdateOneID(uid).
		SetTaxID(taxID).
		SetPhone(phone).
		SetAsaasCustomerID(customerID).
		Save(ctx)
}
