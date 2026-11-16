package controllers

import (
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/cloudreve/Cloudreve/v4/service/admin"
	billingsvc "github.com/cloudreve/Cloudreve/v4/service/billing"
	"github.com/gin-gonic/gin"
)

// respond writes the standard envelope: the data on success, the error otherwise.
func respond(c *gin.Context, data any, err error) {
	if err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{Data: data})
}

// AdminListPlans lists every plan.
func AdminListPlans(c *gin.Context) {
	res, err := admin.ListPlans(c)
	respond(c, res, err)
}

// AdminUpsertPlan creates or updates a plan with its periods.
func AdminUpsertPlan(c *gin.Context) {
	service := ParametersFromContext[*admin.UpsertPlanService](c, admin.UpsertPlanParamCtx{})
	res, err := service.Upsert(c)
	respond(c, res, err)
}

// AdminDeletePlan deletes a plan that no user is on.
func AdminDeletePlan(c *gin.Context) {
	service := ParametersFromContext[*admin.DeletePlanService](c, admin.DeletePlanParamCtx{})
	respond(c, nil, service.Delete(c))
}

// AdminListOrders lists orders with filters.
func AdminListOrders(c *gin.Context) {
	service := ParametersFromContext[*admin.ListOrdersService](c, admin.ListOrdersParamCtx{})
	res, err := service.List(c)
	respond(c, res, err)
}

// AdminOrderMarkPaid settles an order by hand.
func AdminOrderMarkPaid(c *gin.Context) {
	service := ParametersFromContext[*admin.OrderActionService](c, admin.OrderActionParamCtx{})
	respond(c, nil, service.MarkPaid(c))
}

// AdminOrderCancel cancels a pending order.
func AdminOrderCancel(c *gin.Context) {
	service := ParametersFromContext[*admin.OrderActionService](c, admin.OrderActionParamCtx{})
	respond(c, nil, service.Cancel(c))
}

// AdminPingPayment tests the payment provider credentials.
func AdminPingPayment(c *gin.Context) {
	respond(c, nil, admin.PingProvider(c))
}

// BillingPlans lists the plans on sale.
func BillingPlans(c *gin.Context) {
	res, err := billingsvc.ListPlans(c)
	respond(c, res, err)
}

// BillingQuote prices a plan period for the current user.
func BillingQuote(c *gin.Context) {
	service := ParametersFromContext[*billingsvc.QuoteService](c, billingsvc.QuoteParamCtx{})
	res, err := service.Quote(c)
	respond(c, res, err)
}

// BillingCheckout creates the order and the charge for a plan period.
func BillingCheckout(c *gin.Context) {
	service := ParametersFromContext[*billingsvc.CheckoutService](c, billingsvc.CheckoutParamCtx{})
	res, err := service.Checkout(c)
	respond(c, res, err)
}

// BillingMe returns the current user's subscription.
func BillingMe(c *gin.Context) {
	res, err := billingsvc.GetMe(c)
	respond(c, res, err)
}

// BillingOrders lists the current user's invoices.
func BillingOrders(c *gin.Context) {
	res, err := billingsvc.ListMyOrders(c)
	respond(c, res, err)
}
