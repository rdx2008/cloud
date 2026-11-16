package controllers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/pkg/billing"
	"github.com/cloudreve/Cloudreve/v4/pkg/logging"
	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
	"github.com/cloudreve/Cloudreve/v4/pkg/payment/asaas"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type recordingBilling struct {
	billing.Service
	events []*payment.Event
	err    error
}

func (r *recordingBilling) HandleEvent(ctx context.Context, ev *payment.Event) error {
	r.events = append(r.events, ev)
	return r.err
}

type billingTestDep struct {
	dependency.Dep
	provider payment.Provider
	svc      billing.Service
}

func (d billingTestDep) PaymentProvider(context.Context) payment.Provider { return d.provider }
func (d billingTestDep) BillingService(context.Context) billing.Service   { return d.svc }
func (d billingTestDep) Logger() logging.Logger {
	return logging.NewConsoleLogger(logging.LevelError)
}

const asaasEventBody = `{"event":"PAYMENT_RECEIVED","payment":{"id":"pay_9","externalReference":"42"}}`

func serveAsaasWebhook(t *testing.T, svc *recordingBilling, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.ContextWithFallback = true
	dep := billingTestDep{provider: asaas.NewClient("http://unused", "key", "hook-token", nil), svc: svc}
	engine.POST("/callback/asaas", func(c *gin.Context) {
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), dependency.DepCtx{}, dep))
	}, AsaasWebhook)

	req := httptest.NewRequest(http.MethodPost, "/callback/asaas", strings.NewReader(body))
	if token != "" {
		req.Header.Set("asaas-access-token", token)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestAsaasWebhookRejectsWrongOrMissingToken(t *testing.T) {
	svc := &recordingBilling{}
	require.Equal(t, http.StatusUnauthorized, serveAsaasWebhook(t, svc, "wrong", asaasEventBody).Code)
	require.Equal(t, http.StatusUnauthorized, serveAsaasWebhook(t, svc, "", asaasEventBody).Code)
	require.Empty(t, svc.events, "nada é processado sem token válido")
}

func TestAsaasWebhookProcessesEvent(t *testing.T) {
	svc := &recordingBilling{}
	rec := serveAsaasWebhook(t, svc, "hook-token", asaasEventBody)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, svc.events, 1)
	require.Equal(t, "PAYMENT_RECEIVED", svc.events[0].Type)
	require.Equal(t, "pay_9", svc.events[0].ChargeID)
}

func TestAsaasWebhookBadBodyAndProcessingFailure(t *testing.T) {
	svc := &recordingBilling{}
	require.Equal(t, http.StatusBadRequest, serveAsaasWebhook(t, svc, "hook-token", "not json").Code)

	svc.err = errors.New("db down")
	require.Equal(t, http.StatusInternalServerError, serveAsaasWebhook(t, svc, "hook-token", asaasEventBody).Code,
		"falha interna devolve 500 para o Asaas tentar de novo")
}
