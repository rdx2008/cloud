// Package billingsvc holds the HTTP-facing services of plans, checkout and orders.
package billingsvc

import (
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
)

type PeriodResponse struct {
	ID         int   `json:"id"`
	Months     int   `json:"months"`
	PriceCents int64 `json:"price_cents"`
	IsActive   bool  `json:"is_active"`
}

type PlanResponse struct {
	ID          int              `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	GroupID     int              `json:"group_id"`
	IsActive    bool             `json:"is_active"`
	SortOrder   int              `json:"sort_order"`
	Periods     []PeriodResponse `json:"periods"`
}

// NewPlanResponse converts a plan with its loaded periods.
func NewPlanResponse(p *ent.Plan) PlanResponse {
	res := PlanResponse{
		ID: p.ID, Name: p.Name, Description: p.Description, GroupID: p.GroupID,
		IsActive: p.IsActive, SortOrder: p.SortOrder, Periods: []PeriodResponse{},
	}
	for _, per := range p.Edges.Periods {
		res.Periods = append(res.Periods, PeriodResponse{ID: per.ID, Months: per.Months, PriceCents: per.PriceCents, IsActive: per.IsActive})
	}
	return res
}

type OrderResponse struct {
	ID          int        `json:"id"`
	PlanID      int        `json:"plan_id"`
	PeriodID    int        `json:"period_id"`
	Kind        string     `json:"kind"`
	Months      int        `json:"months"`
	AmountCents int64      `json:"amount_cents"`
	CreditCents int64      `json:"credit_cents"`
	Status      string     `json:"status"`
	PaymentURL  string     `json:"payment_url,omitempty"`
	DueDate     time.Time  `json:"due_date"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
	PeriodStart *time.Time `json:"period_start,omitempty"`
	PeriodEnd   *time.Time `json:"period_end,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// NewOrderResponse converts an order.
func NewOrderResponse(o *ent.Order) OrderResponse {
	return OrderResponse{
		ID: o.ID, PlanID: o.PlanID, PeriodID: o.PeriodID, Kind: string(o.Kind), Months: o.Months,
		AmountCents: o.AmountCents, CreditCents: o.CreditCents, Status: string(o.Status),
		PaymentURL: o.PaymentURL, DueDate: o.DueDate, PaidAt: o.PaidAt,
		PeriodStart: o.PeriodStart, PeriodEnd: o.PeriodEnd, CreatedAt: o.CreatedAt,
	}
}

// AdminOrderResponse adds who bought what, for the administrator's list.
type AdminOrderResponse struct {
	OrderResponse
	UserEmail string `json:"user_email"`
	UserNick  string `json:"user_nick"`
	PlanName  string `json:"plan_name"`
}
