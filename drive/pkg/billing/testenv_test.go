package billing

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/enttest"
	"github.com/cloudreve/Cloudreve/v4/ent/order"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/conf"
	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
	"github.com/cloudreve/Cloudreve/v4/pkg/setting"
	"github.com/stretchr/testify/require"
)

// fakeProvider records what billing asks of the payment provider.
type fakeProvider struct {
	customers  []payment.Customer
	charges    []payment.ChargeRequest
	cancelled  []string
	failCharge bool
}

func (f *fakeProvider) EnsureCustomer(ctx context.Context, c payment.Customer) (string, error) {
	f.customers = append(f.customers, c)
	return fmt.Sprintf("cus_%d", len(f.customers)), nil
}

func (f *fakeProvider) CreateCharge(ctx context.Context, r payment.ChargeRequest) (*payment.Charge, error) {
	if f.failCharge {
		return nil, fmt.Errorf("provider down")
	}
	f.charges = append(f.charges, r)
	n := len(f.charges)
	return &payment.Charge{ID: fmt.Sprintf("pay_%d", n), PaymentURL: fmt.Sprintf("https://pay/%d", n)}, nil
}

func (f *fakeProvider) CancelCharge(ctx context.Context, id string) error {
	f.cancelled = append(f.cancelled, id)
	return nil
}

func (f *fakeProvider) Ping(ctx context.Context) error { return nil }

func (f *fakeProvider) ParseWebhook(r *http.Request) (*payment.Event, error) {
	return nil, nil
}

// fakeSettings answers the two settings billing reads; the embedded nil Provider panics on any other call.
type fakeSettings struct {
	setting.Provider
	billing      setting.BillingSetting
	defaultGroup int
}

func (f fakeSettings) Billing(ctx context.Context) *setting.BillingSetting { return &f.billing }
func (f fakeSettings) DefaultGroup(ctx context.Context) int                { return f.defaultGroup }
func (f fakeSettings) SiteBasic(ctx context.Context) *setting.SiteBasic {
	return &setting.SiteBasic{Name: "Drive Teste"}
}
func (f fakeSettings) SiteURL(ctx context.Context) *url.URL {
	u, _ := url.Parse("https://drive.example.com")
	return u
}

type sentMail struct{ To, Subject, Body string }

type env struct {
	t        *testing.T
	ctx      context.Context
	db       *ent.Client
	svc      *service
	provider *fakeProvider
	now      time.Time
	free     *ent.Group
	mails    []sentMail
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db := enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "billing.db"))
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	e := &env{
		t: t, ctx: context.Background(), db: db, provider: &fakeProvider{},
		now: time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC),
	}
	e.free = e.group("Free")
	e.svc = NewService(Deps{
		Users:    inventory.NewUserClient(db),
		Groups:   inventory.NewGroupClient(db, conf.SQLite3DB, nil),
		Plans:    inventory.NewPlanClient(db),
		Orders:   inventory.NewOrderClient(db, conf.SQLite3DB),
		Provider: e.provider,
		Settings: fakeSettings{
			billing:      setting.BillingSetting{Env: "sandbox", RenewLeadDays: 7, GraceDays: 5, DueDays: 3, MinChargeCents: 500},
			defaultGroup: e.free.ID,
		},
		Mail: func(ctx context.Context, to, subject, body string) error {
			e.mails = append(e.mails, sentMail{to, subject, body})
			return nil
		},
		Now: func() time.Time { return e.now },
	}).(*service)
	return e
}

func (e *env) group(name string) *ent.Group {
	g, err := e.db.Group.Create().SetName(name).SetPermissions(&boolset.BooleanSet{}).Save(e.ctx)
	require.NoError(e.t, err)
	return g
}

func (e *env) user(email string, groupID int) *ent.User {
	u, err := e.db.User.Create().SetEmail(email).SetNick("Nick " + email).SetGroupID(groupID).Save(e.ctx)
	require.NoError(e.t, err)
	return u
}

// plan creates an active plan on its own group with one period per (months, priceCents) pair.
func (e *env) plan(name string, groupID int, periods ...[2]int64) (*ent.Plan, []*ent.PlanPeriod) {
	p, err := e.db.Plan.Create().SetName(name).SetGroupID(groupID).Save(e.ctx)
	require.NoError(e.t, err)
	var out []*ent.PlanPeriod
	for _, pr := range periods {
		per, err := e.db.PlanPeriod.Create().SetPlanID(p.ID).SetMonths(int(pr[0])).SetPriceCents(pr[1]).Save(e.ctx)
		require.NoError(e.t, err)
		out = append(out, per)
	}
	return p, out
}

// onPlan puts a user on a plan with a paid order covering [start, end] for amountCents.
func (e *env) onPlan(u *ent.User, p *ent.Plan, per *ent.PlanPeriod, start, end time.Time, amountCents int64) *ent.User {
	o, err := e.db.Order.Create().
		SetUserID(u.ID).SetPlanID(p.ID).SetPeriodID(per.ID).SetKind(order.KindNew).
		SetMonths(per.Months).SetAmountCents(amountCents).SetStatus(order.StatusPaid).
		SetDueDate(start).SetPaidAt(start).SetPeriodStart(start).SetPeriodEnd(end).Save(e.ctx)
	require.NoError(e.t, err)
	upd, err := e.db.User.UpdateOneID(u.ID).
		SetGroupID(p.GroupID).SetPlanID(p.ID).SetPlanOrderID(o.ID).SetPlanExpiresAt(end).
		SetPreviousGroupID(e.free.ID).Save(e.ctx)
	require.NoError(e.t, err)
	return upd
}

func (e *env) reload(u *ent.User) *ent.User {
	got, err := e.db.User.Get(e.ctx, u.ID)
	require.NoError(e.t, err)
	return got
}

func (e *env) pending(u *ent.User, p *ent.Plan, per *ent.PlanPeriod, kind order.Kind) *ent.Order {
	o, err := e.db.Order.Create().
		SetUserID(u.ID).SetPlanID(p.ID).SetPeriodID(per.ID).SetKind(kind).
		SetMonths(per.Months).SetAmountCents(per.PriceCents).SetStatus(order.StatusPending).
		SetDueDate(e.now.Add(72 * time.Hour)).Save(e.ctx)
	require.NoError(e.t, err)
	return o
}
