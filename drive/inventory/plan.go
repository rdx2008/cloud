package inventory

import (
	"context"
	"fmt"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/ent/plan"
	"github.com/cloudreve/Cloudreve/v4/ent/planperiod"
	"github.com/cloudreve/Cloudreve/v4/ent/user"
)

type (
	PlanClient interface {
		TxOperator
		// ListAll returns every plan with all its periods, ordered for display.
		ListAll(ctx context.Context) ([]*ent.Plan, error)
		// ListActive returns the active plans with only their active periods (months ascending).
		ListActive(ctx context.Context) ([]*ent.Plan, error)
		// Get returns a plan with all its periods.
		Get(ctx context.Context, id int) (*ent.Plan, error)
		// GetPeriod returns one period.
		GetPeriod(ctx context.Context, id int) (*ent.PlanPeriod, error)
		// Upsert creates (ID == 0) or updates a plan and synchronizes its periods: periods with an ID
		// are updated, periods without one are created, and existing periods not listed are removed.
		Upsert(ctx context.Context, p *ent.Plan, periods []*ent.PlanPeriod) (*ent.Plan, error)
		// Delete removes a plan; it fails while any user is on it or an invoice for it is still payable.
		Delete(ctx context.Context, id int) error
		// CountUsers returns how many users are currently on the plan.
		CountUsers(ctx context.Context, id int) (int, error)
	}
)

func NewPlanClient(client *ent.Client) PlanClient {
	return &planClient{client: client}
}

type planClient struct {
	client *ent.Client
}

func (c *planClient) SetClient(newClient *ent.Client) TxOperator {
	return &planClient{client: newClient}
}

func (c *planClient) GetClient() *ent.Client {
	return c.client
}

func withAllPeriods(q *ent.PlanQuery) *ent.PlanQuery {
	return q.WithPeriods(func(pq *ent.PlanPeriodQuery) {
		pq.Order(planperiod.ByMonths(), planperiod.ByID())
	})
}

func withActivePeriods(q *ent.PlanQuery) *ent.PlanQuery {
	return q.WithPeriods(func(pq *ent.PlanPeriodQuery) {
		pq.Where(planperiod.IsActive(true)).Order(planperiod.ByMonths(), planperiod.ByID())
	})
}

func (c *planClient) ListAll(ctx context.Context) ([]*ent.Plan, error) {
	return withAllPeriods(c.client.Plan.Query()).Order(plan.BySortOrder(), plan.ByID()).All(ctx)
}

func (c *planClient) ListActive(ctx context.Context) ([]*ent.Plan, error) {
	return withActivePeriods(c.client.Plan.Query().Where(plan.IsActive(true))).
		Order(plan.BySortOrder(), plan.ByID()).All(ctx)
}

func (c *planClient) Get(ctx context.Context, id int) (*ent.Plan, error) {
	return withAllPeriods(c.client.Plan.Query().Where(plan.ID(id))).Only(ctx)
}

func (c *planClient) GetPeriod(ctx context.Context, id int) (*ent.PlanPeriod, error) {
	return c.client.PlanPeriod.Get(ctx, id)
}

func (c *planClient) Upsert(ctx context.Context, p *ent.Plan, periods []*ent.PlanPeriod) (*ent.Plan, error) {
	var saved *ent.Plan
	var err error
	if p.ID == 0 {
		saved, err = c.client.Plan.Create().
			SetName(p.Name).
			SetDescription(p.Description).
			SetGroupID(p.GroupID).
			SetIsActive(p.IsActive).
			SetSortOrder(p.SortOrder).
			Save(ctx)
	} else {
		saved, err = c.client.Plan.UpdateOneID(p.ID).
			SetName(p.Name).
			SetDescription(p.Description).
			SetGroupID(p.GroupID).
			SetIsActive(p.IsActive).
			SetSortOrder(p.SortOrder).
			Save(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to save plan: %w", err)
	}

	keep := make(map[int]struct{}, len(periods))
	for _, per := range periods {
		if per.ID > 0 {
			keep[per.ID] = struct{}{}
		}
	}
	existing, err := c.client.PlanPeriod.Query().Where(planperiod.PlanID(saved.ID)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, ex := range existing {
		if _, ok := keep[ex.ID]; !ok {
			if err := c.client.PlanPeriod.DeleteOneID(ex.ID).Exec(ctx); err != nil {
				return nil, fmt.Errorf("failed to remove period: %w", err)
			}
		}
	}

	for _, per := range periods {
		if per.ID > 0 {
			_, err = c.client.PlanPeriod.UpdateOneID(per.ID).
				SetMonths(per.Months).
				SetPriceCents(per.PriceCents).
				SetIsActive(per.IsActive).
				Save(ctx)
		} else {
			_, err = c.client.PlanPeriod.Create().
				SetPlanID(saved.ID).
				SetMonths(per.Months).
				SetPriceCents(per.PriceCents).
				SetIsActive(per.IsActive).
				Save(ctx)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to save period: %w", err)
		}
	}

	return c.Get(ctx, saved.ID)
}

func (c *planClient) CountUsers(ctx context.Context, id int) (int, error) {
	return c.client.User.Query().Where(user.PlanID(id)).Count(ctx)
}

func (c *planClient) Delete(ctx context.Context, id int) error {
	inUse, err := c.client.User.Query().Where(user.PlanID(id)).Count(ctx)
	if err != nil {
		return err
	}
	if inUse > 0 {
		return fmt.Errorf("plan is in use by %d users", inUse)
	}
	payable, err := c.client.Order.Query().Where(order.PlanID(id), order.StatusEQ(order.StatusPending)).Count(ctx)
	if err != nil {
		return err
	}
	if payable > 0 {
		return fmt.Errorf("plan has %d invoices waiting for payment", payable)
	}

	periods, err := c.client.PlanPeriod.Query().Where(planperiod.PlanID(id)).All(ctx)
	if err != nil {
		return err
	}
	for _, per := range periods {
		if err := c.client.PlanPeriod.DeleteOneID(per.ID).Exec(ctx); err != nil {
			return fmt.Errorf("failed to delete period: %w", err)
		}
	}
	if err := c.client.Plan.DeleteOneID(id).Exec(ctx); err != nil {
		return fmt.Errorf("failed to delete plan: %w", err)
	}
	return nil
}
