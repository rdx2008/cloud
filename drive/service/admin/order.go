package admin

import (
	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	billingsvc "github.com/cloudreve/Cloudreve/v4/service/billing"
	"github.com/gin-gonic/gin"
)

type (
	ListOrdersService struct {
		Page     int    `json:"page"`
		PageSize int    `json:"page_size"`
		Status   string `json:"status"`
		UserID   int    `json:"user_id"`
	}
	ListOrdersParamCtx struct{}

	ListOrdersResponse struct {
		Orders     []billingsvc.AdminOrderResponse `json:"orders"`
		Pagination *inventory.PaginationResults    `json:"pagination"`
	}

	OrderActionService struct {
		ID int `uri:"id" binding:"required"`
	}
	OrderActionParamCtx struct{}
)

// canMarkPaid reports whether an administrator may settle an order by hand. A late payment of an
// expired or cancelled order is still money received.
func canMarkPaid(s order.Status) bool {
	return s == order.StatusPending || s == order.StatusExpired || s == order.StatusCancelled
}

// canCancel reports whether an order can be cancelled: only invoices still waiting for payment.
func canCancel(s order.Status) bool {
	return s == order.StatusPending
}

// pageIndex converts the 1-based page the admin UI sends to the 0-based index the clients use.
func pageIndex(page int) int {
	if page < 1 {
		return 0
	}
	return page - 1
}

func (s *ListOrdersService) List(c *gin.Context) (*ListOrdersResponse, error) {
	dep := dependency.FromContext(c)
	res, err := dep.OrderClient().List(c, &inventory.ListOrderParameters{
		PaginationArgs: &inventory.PaginationArgs{Page: pageIndex(s.Page), PageSize: s.PageSize},
		Status:         order.Status(s.Status),
		UserID:         s.UserID,
	})
	if err != nil {
		return nil, serializer.NewError(serializer.CodeDBError, "Failed to list orders", err)
	}

	users, plans := dep.UserClient(), dep.PlanClient()
	planNames := map[int]string{}
	items := make([]billingsvc.AdminOrderResponse, 0, len(res.Orders))
	for _, o := range res.Orders {
		item := billingsvc.AdminOrderResponse{OrderResponse: billingsvc.NewOrderResponse(o)}
		if u, err := users.GetByID(c, o.UserID); err == nil {
			item.UserEmail, item.UserNick = u.Email, u.Nick
		}
		if name, ok := planNames[o.PlanID]; ok {
			item.PlanName = name
		} else if p, err := plans.Get(c, o.PlanID); err == nil {
			planNames[o.PlanID] = p.Name
			item.PlanName = p.Name
		}
		items = append(items, item)
	}
	return &ListOrdersResponse{Orders: items, Pagination: res.PaginationResults}, nil
}

// MarkPaid settles an order by hand with the same effect as the payment confirmation.
func (s *OrderActionService) MarkPaid(c *gin.Context) error {
	dep := dependency.FromContext(c)
	o, err := dep.OrderClient().GetByID(c, s.ID)
	if err != nil {
		return serializer.NewError(serializer.CodeNotFound, "Order not found", err)
	}
	if !canMarkPaid(o.Status) {
		return serializer.NewError(serializer.CodeParamErr, "Order cannot be marked as paid in its current status", nil)
	}
	if err := dep.BillingService(c).Grant(c, o.ID); err != nil {
		return serializer.NewError(serializer.CodeInternalSetting, "Failed to grant the plan", err)
	}
	dep.Logger().Info("Administrator %d marked order %d as paid", inventory.UserFromContext(c).ID, o.ID)
	return nil
}

// Cancel cancels a pending order, also at the payment provider.
func (s *OrderActionService) Cancel(c *gin.Context) error {
	dep := dependency.FromContext(c)
	o, err := dep.OrderClient().GetByID(c, s.ID)
	if err != nil {
		return serializer.NewError(serializer.CodeNotFound, "Order not found", err)
	}
	if !canCancel(o.Status) {
		return serializer.NewError(serializer.CodeParamErr, "Only pending orders can be cancelled", nil)
	}
	if _, err := dep.OrderClient().SetStatus(c, o.ID, order.StatusCancelled); err != nil {
		return serializer.NewError(serializer.CodeDBError, "Failed to cancel order", err)
	}
	if o.AsaasPaymentID != nil {
		if err := dep.PaymentProvider(c).CancelCharge(c, *o.AsaasPaymentID); err != nil {
			dep.Logger().Warning("Failed to cancel charge %s at the payment provider: %s", *o.AsaasPaymentID, err)
		}
	}
	dep.Logger().Info("Administrator %d cancelled order %d", inventory.UserFromContext(c).ID, o.ID)
	return nil
}

// PingProvider checks the payment provider credentials.
func PingProvider(c *gin.Context) error {
	if err := dependency.FromContext(c).PaymentProvider(c).Ping(c); err != nil {
		return serializer.NewError(serializer.CodeParamErr, "Payment provider test failed", err)
	}
	return nil
}
