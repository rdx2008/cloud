package admin

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	billingsvc "github.com/cloudreve/Cloudreve/v4/service/billing"
	"github.com/gin-gonic/gin"
)

const maxPeriodMonths = 120

type (
	PeriodInput struct {
		ID         int   `json:"id"`
		Months     int   `json:"months"`
		PriceCents int64 `json:"price_cents"`
		IsActive   bool  `json:"is_active"`
	}
	PlanInput struct {
		ID          int           `json:"id"`
		Name        string        `json:"name"`
		Description string        `json:"description"`
		GroupID     int           `json:"group_id"`
		IsActive    bool          `json:"is_active"`
		SortOrder   int           `json:"sort_order"`
		Periods     []PeriodInput `json:"periods"`
	}
	UpsertPlanService struct {
		Plan PlanInput `json:"plan" binding:"required"`
	}
	UpsertPlanParamCtx struct{}

	DeletePlanService struct {
		ID int `uri:"id" binding:"required"`
	}
	DeletePlanParamCtx struct{}
)

// validate checks what the API accepts for a plan: a name, an existing group, and periods with a
// sane duration, a price the payment provider can charge, and no repeated duration.
func (s *UpsertPlanService) validate(ctx context.Context, groups inventory.GroupClient, minChargeCents int64) error {
	p := s.Plan
	if strings.TrimSpace(p.Name) == "" {
		return serializer.NewError(serializer.CodeParamErr, "Plan name is required", nil)
	}
	if _, err := groups.GetByID(ctx, p.GroupID); err != nil {
		return serializer.NewError(serializer.CodeParamErr, "Group does not exist", err)
	}
	seen := make(map[int]struct{}, len(p.Periods))
	for _, per := range p.Periods {
		if per.Months < 1 || per.Months > maxPeriodMonths {
			return serializer.NewError(serializer.CodeParamErr, fmt.Sprintf("Period must be between 1 and %d months", maxPeriodMonths), nil)
		}
		if per.PriceCents < minChargeCents {
			return serializer.NewError(serializer.CodeParamErr, fmt.Sprintf("Price must be at least %d cents", minChargeCents), nil)
		}
		if _, dup := seen[per.Months]; dup {
			return serializer.NewError(serializer.CodeParamErr, "Two periods have the same duration", nil)
		}
		seen[per.Months] = struct{}{}
	}
	return nil
}

func (s *UpsertPlanService) Upsert(c *gin.Context) (*billingsvc.PlanResponse, error) {
	dep := dependency.FromContext(c)
	min := dep.SettingProvider().Billing(c).MinChargeCents
	if err := s.validate(c, dep.GroupClient(), min); err != nil {
		return nil, err
	}

	plan := &ent.Plan{
		ID: s.Plan.ID, Name: strings.TrimSpace(s.Plan.Name), Description: s.Plan.Description,
		GroupID: s.Plan.GroupID, IsActive: s.Plan.IsActive, SortOrder: s.Plan.SortOrder,
	}
	periods := make([]*ent.PlanPeriod, 0, len(s.Plan.Periods))
	for _, per := range s.Plan.Periods {
		periods = append(periods, &ent.PlanPeriod{ID: per.ID, Months: per.Months, PriceCents: per.PriceCents, IsActive: per.IsActive})
	}

	pc, tx, ctx, err := inventory.WithTx(c, dep.PlanClient())
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to create transaction", err)
	}
	saved, err := pc.Upsert(ctx, plan, periods)
	if err != nil {
		_ = inventory.Rollback(tx)
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to save plan", err)
	}
	if err := inventory.Commit(tx); err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to commit transaction", err)
	}

	res := billingsvc.NewPlanResponse(saved)
	return &res, nil
}

// ListPlans lists every plan, active or not, for the administrator.
func ListPlans(c *gin.Context) ([]billingsvc.PlanResponse, error) {
	plans, err := dependency.FromContext(c).PlanClient().ListAll(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list plans", err)
	}
	res := make([]billingsvc.PlanResponse, 0, len(plans))
	for _, p := range plans {
		res = append(res, billingsvc.NewPlanResponse(p))
	}
	return res, nil
}

func (s *DeletePlanService) Delete(c *gin.Context) error {
	pc := dependency.FromContext(c).PlanClient()
	if err := pc.Delete(c, s.ID); err != nil {
		return serializer.NewError(serializer.CodeParamErr, "Failed to delete plan", err)
	}
	return nil
}
