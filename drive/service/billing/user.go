package billingsvc

import (
	"errors"
	"strings"
	"time"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/billing"
	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/gin-gonic/gin"
)

type (
	QuoteService struct {
		PlanID   int `json:"plan_id" binding:"required"`
		PeriodID int `json:"period_id" binding:"required"`
	}
	QuoteParamCtx struct{}

	QuoteResponse struct {
		PriceCents  int64  `json:"price_cents"`
		CreditCents int64  `json:"credit_cents"`
		ChargeCents int64  `json:"charge_cents"`
		Free        bool   `json:"free"`
		Kind        string `json:"kind"`
		// ForfeitedCents is credit above the new price that the change would lose.
		ForfeitedCents int64 `json:"forfeited_cents"`
	}

	CheckoutService struct {
		PlanID   int    `json:"plan_id" binding:"required"`
		PeriodID int    `json:"period_id" binding:"required"`
		Name     string `json:"name"`
		TaxID    string `json:"tax_id"`
		Phone    string `json:"phone"`
	}
	CheckoutParamCtx struct{}

	CheckoutResponse struct {
		OrderID     int    `json:"order_id"`
		PaymentURL  string `json:"payment_url,omitempty"`
		ChargeCents int64  `json:"charge_cents"`
		Free        bool   `json:"free"`
	}

	MePlan struct {
		ID      int    `json:"id"`
		Name    string `json:"name"`
		GroupID int    `json:"group_id"`
	}
	MeResponse struct {
		Plan         *MePlan        `json:"plan"`
		ExpiresAt    *time.Time     `json:"expires_at,omitempty"`
		GraceEndsAt  *time.Time     `json:"grace_ends_at,omitempty"`
		GroupName    string         `json:"group_name"`
		TaxID        string         `json:"tax_id,omitempty"`
		Phone        string         `json:"phone,omitempty"`
		PendingOrder *OrderResponse `json:"pending_order,omitempty"`
	}
)

// ensureEnabled hides the whole feature until the administrator turns the plans page on.
func ensureEnabled(c *gin.Context) error {
	if !dependency.FromContext(c).SettingProvider().ShopNavEnabled(c) {
		return serializer.NewError(serializer.CodeNotFound, "Plans are not enabled", nil)
	}
	return nil
}

// mapBillingError turns billing failures into API errors. Unexpected errors do not leak detail.
func mapBillingError(err error) error {
	switch {
	case errors.Is(err, billing.ErrInvalidTaxID):
		return serializer.NewError(serializer.CodeParamErr, "Invalid CPF/CNPJ", err)
	case errors.Is(err, billing.ErrInvalidPhone):
		return serializer.NewError(serializer.CodeParamErr, "Invalid phone number", err)
	case errors.Is(err, billing.ErrAdminUser):
		return serializer.NewError(serializer.CodeNoPermissionErr, "Administrators cannot buy plans", err)
	case errors.Is(err, billing.ErrPlanUnavailable):
		return serializer.NewError(serializer.CodeNotFound, "Plan is not available", err)
	}
	var rejected *payment.RejectedError
	if errors.As(err, &rejected) {
		return serializer.NewError(serializer.CodeParamErr, rejected.Message, err)
	}
	return serializer.NewError(serializer.CodeInternalSetting, "Failed to process the request", err)
}

// maskTaxID shows only the last three digits of a CPF/CNPJ.
func maskTaxID(taxID string) string {
	if taxID == "" {
		return ""
	}
	if len(taxID) <= 3 {
		return strings.Repeat("*", len(taxID))
	}
	return strings.Repeat("*", len(taxID)-3) + taxID[len(taxID)-3:]
}

// buildMe assembles the user's subscription summary. plan is nil when the user has no paid plan.
func buildMe(u *ent.User, plan *ent.Plan, groupName string, graceDays int) *MeResponse {
	me := &MeResponse{GroupName: groupName, TaxID: maskTaxID(u.TaxID), Phone: u.Phone}
	if plan == nil {
		return me
	}
	me.Plan = &MePlan{ID: plan.ID, Name: plan.Name, GroupID: plan.GroupID}
	if u.PlanExpiresAt != nil {
		exp := *u.PlanExpiresAt
		grace := exp.AddDate(0, 0, graceDays)
		me.ExpiresAt = &exp
		me.GraceEndsAt = &grace
	}
	return me
}

// ListPlans returns the plans on sale.
func ListPlans(c *gin.Context) ([]PlanResponse, error) {
	if err := ensureEnabled(c); err != nil {
		return nil, err
	}
	plans, err := dependency.FromContext(c).PlanClient().ListActive(c)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list plans", err)
	}
	res := make([]PlanResponse, 0, len(plans))
	for _, p := range plans {
		res = append(res, NewPlanResponse(p))
	}
	return res, nil
}

func (s *QuoteService) Quote(c *gin.Context) (*QuoteResponse, error) {
	if err := ensureEnabled(c); err != nil {
		return nil, err
	}
	u := inventory.UserFromContext(c)
	q, err := dependency.FromContext(c).BillingService(c).Quote(c, u, s.PlanID, s.PeriodID)
	if err != nil {
		return nil, mapBillingError(err)
	}
	return newQuoteResponse(q), nil
}

func newQuoteResponse(q *billing.Quote) *QuoteResponse {
	return &QuoteResponse{
		PriceCents: q.PriceCents, CreditCents: q.CreditCents, ChargeCents: q.ChargeCents,
		Free: q.Free, Kind: string(q.Kind), ForfeitedCents: q.ForfeitedCents,
	}
}

func (s *CheckoutService) Checkout(c *gin.Context) (*CheckoutResponse, error) {
	if err := ensureEnabled(c); err != nil {
		return nil, err
	}
	u := inventory.UserFromContext(c)
	res, err := dependency.FromContext(c).BillingService(c).Checkout(c, u, billing.CheckoutRequest{
		PlanID: s.PlanID, PeriodID: s.PeriodID, Name: s.Name, TaxID: s.TaxID, Phone: s.Phone,
	})
	if err != nil {
		return nil, mapBillingError(err)
	}
	return &CheckoutResponse{OrderID: res.OrderID, PaymentURL: res.PaymentURL, ChargeCents: res.ChargeCents, Free: res.Free}, nil
}

// GetMe returns the current user's plan, expiry and pending invoice.
func GetMe(c *gin.Context) (*MeResponse, error) {
	if err := ensureEnabled(c); err != nil {
		return nil, err
	}
	dep := dependency.FromContext(c)
	u := inventory.UserFromContext(c)

	var plan *ent.Plan
	if u.PlanID != nil {
		if p, err := dep.PlanClient().Get(c, *u.PlanID); err == nil {
			plan = p
		}
	}
	groupName := ""
	if g, err := dep.GroupClient().GetByID(c, u.GroupUsers); err == nil {
		groupName = g.Name
	}

	me := buildMe(u, plan, groupName, dep.SettingProvider().Billing(c).GraceDays)
	pending, err := dep.OrderClient().PendingByUser(c, u.ID)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to load pending order", err)
	}
	if pending != nil {
		o := NewOrderResponse(pending)
		me.PendingOrder = &o
	}
	return me, nil
}

// ListMyOrders returns the current user's invoices, newest first.
func ListMyOrders(c *gin.Context) ([]OrderResponse, error) {
	if err := ensureEnabled(c); err != nil {
		return nil, err
	}
	orders, err := dependency.FromContext(c).OrderClient().ListByUser(c, inventory.UserFromContext(c).ID)
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list orders", err)
	}
	res := make([]OrderResponse, 0, len(orders))
	for _, o := range orders {
		res = append(res, NewOrderResponse(o))
	}
	return res, nil
}
