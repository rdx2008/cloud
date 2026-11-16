package inventory

import (
	"context"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/pkg/conf"
)

type (
	NewOrderArgs struct {
		UserID      int
		PlanID      int
		PeriodID    int
		Kind        order.Kind
		Months      int
		AmountCents int64
		CreditCents int64
		DueDate     time.Time
	}
	ListOrderParameters struct {
		*PaginationArgs
		// Status filters by status when not empty.
		Status order.Status
		// UserID filters by user when not zero.
		UserID int
	}
	ListOrderResult struct {
		*PaginationResults
		Orders []*ent.Order
	}

	OrderClient interface {
		TxOperator
		// Create creates a pending order.
		Create(ctx context.Context, a *NewOrderArgs) (*ent.Order, error)
		GetByID(ctx context.Context, id int) (*ent.Order, error)
		GetByAsaasID(ctx context.Context, asaasID string) (*ent.Order, error)
		// PendingByUser returns the user's pending order, or nil when there is none.
		PendingByUser(ctx context.Context, uid int) (*ent.Order, error)
		SetStatus(ctx context.Context, id int, s order.Status) (*ent.Order, error)
		// SetCharge stores the provider charge id and payment page of the order.
		SetCharge(ctx context.Context, id int, asaasID, url string) (*ent.Order, error)
		// MarkPaid atomically moves an order to paid with the period it granted. It reports false,
		// changing nothing, when the order is already paid or refunded.
		MarkPaid(ctx context.Context, id int, paidAt, periodStart, periodEnd time.Time) (bool, error)
		// MarkRefunded atomically moves a paid order to refunded. It reports false for any other status.
		MarkRefunded(ctx context.Context, id int) (bool, error)
		// ListByUser returns a user's orders, newest first.
		ListByUser(ctx context.Context, uid int) ([]*ent.Order, error)
		List(ctx context.Context, a *ListOrderParameters) (*ListOrderResult, error)
		// ExpirePendingBefore expires pending orders whose due date is before t and returns them.
		ExpirePendingBefore(ctx context.Context, t time.Time) ([]*ent.Order, error)
	}
)

func NewOrderClient(client *ent.Client, dbType conf.DBType) OrderClient {
	return &orderClient{client: client, maxSQlParam: sqlParamLimit(dbType)}
}

type orderClient struct {
	client      *ent.Client
	maxSQlParam int
}

func (c *orderClient) SetClient(newClient *ent.Client) TxOperator {
	return &orderClient{client: newClient, maxSQlParam: c.maxSQlParam}
}

func (c *orderClient) GetClient() *ent.Client {
	return c.client
}

func (c *orderClient) Create(ctx context.Context, a *NewOrderArgs) (*ent.Order, error) {
	return c.client.Order.Create().
		SetUserID(a.UserID).
		SetPlanID(a.PlanID).
		SetPeriodID(a.PeriodID).
		SetKind(a.Kind).
		SetMonths(a.Months).
		SetAmountCents(a.AmountCents).
		SetCreditCents(a.CreditCents).
		SetStatus(order.StatusPending).
		SetDueDate(a.DueDate).
		Save(ctx)
}

func (c *orderClient) GetByID(ctx context.Context, id int) (*ent.Order, error) {
	return c.client.Order.Get(ctx, id)
}

func (c *orderClient) GetByAsaasID(ctx context.Context, asaasID string) (*ent.Order, error) {
	return c.client.Order.Query().Where(order.AsaasPaymentID(asaasID)).Only(ctx)
}

func (c *orderClient) PendingByUser(ctx context.Context, uid int) (*ent.Order, error) {
	o, err := c.client.Order.Query().
		Where(order.UserID(uid), order.StatusEQ(order.StatusPending)).
		Order(order.ByID(sql.OrderDesc())).
		First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return o, err
}

func (c *orderClient) SetStatus(ctx context.Context, id int, s order.Status) (*ent.Order, error) {
	return c.client.Order.UpdateOneID(id).SetStatus(s).Save(ctx)
}

func (c *orderClient) SetCharge(ctx context.Context, id int, asaasID, url string) (*ent.Order, error) {
	return c.client.Order.UpdateOneID(id).SetAsaasPaymentID(asaasID).SetPaymentURL(url).Save(ctx)
}

func (c *orderClient) MarkPaid(ctx context.Context, id int, paidAt, periodStart, periodEnd time.Time) (bool, error) {
	n, err := c.client.Order.Update().
		Where(order.ID(id), order.StatusNotIn(order.StatusPaid, order.StatusRefunded)).
		SetStatus(order.StatusPaid).
		SetPaidAt(paidAt).
		SetPeriodStart(periodStart).
		SetPeriodEnd(periodEnd).
		Save(ctx)
	return n > 0, err
}

func (c *orderClient) MarkRefunded(ctx context.Context, id int) (bool, error) {
	n, err := c.client.Order.Update().
		Where(order.ID(id), order.StatusEQ(order.StatusPaid)).
		SetStatus(order.StatusRefunded).
		Save(ctx)
	return n > 0, err
}

func (c *orderClient) ListByUser(ctx context.Context, uid int) ([]*ent.Order, error) {
	return c.client.Order.Query().
		Where(order.UserID(uid)).
		Order(order.ByID(sql.OrderDesc())).
		All(ctx)
}

func (c *orderClient) List(ctx context.Context, a *ListOrderParameters) (*ListOrderResult, error) {
	query := c.client.Order.Query()
	if a.Status != "" {
		query.Where(order.StatusEQ(a.Status))
	}
	if a.UserID != 0 {
		query.Where(order.UserID(a.UserID))
	}

	pageSize := capPageSize(c.maxSQlParam, a.PageSize, 10)
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, err
	}
	orders, err := query.Clone().
		Order(order.ByID(sql.OrderDesc())).
		Limit(pageSize).
		Offset(a.Page * pageSize).
		All(ctx)
	if err != nil {
		return nil, err
	}

	return &ListOrderResult{
		Orders: orders,
		PaginationResults: &PaginationResults{
			TotalItems: total,
			Page:       a.Page,
			PageSize:   pageSize,
		},
	}, nil
}

func (c *orderClient) ExpirePendingBefore(ctx context.Context, t time.Time) ([]*ent.Order, error) {
	late, err := c.client.Order.Query().
		Where(order.StatusEQ(order.StatusPending), order.DueDateLT(t)).
		IDs(ctx)
	if err != nil || len(late) == 0 {
		return nil, err
	}
	if _, err := c.client.Order.Update().
		Where(order.IDIn(late...), order.StatusEQ(order.StatusPending)).
		SetStatus(order.StatusExpired).
		Save(ctx); err != nil {
		return nil, err
	}
	return c.client.Order.Query().
		Where(order.IDIn(late...), order.StatusEQ(order.StatusExpired)).
		All(ctx)
}
