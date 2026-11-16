package asaas

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
	"github.com/stretchr/testify/require"
)

const eventBody = `{"event":"PAYMENT_RECEIVED","payment":{"id":"pay_9","externalReference":"42"}}`

func hookRequest(token, body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/v4/callback/asaas", strings.NewReader(body))
	if token != "" {
		r.Header.Set("asaas-access-token", token)
	}
	return r
}

func TestParseWebhook(t *testing.T) {
	c := NewClient("http://x", "key", "hook-token", nil)

	ev, err := c.ParseWebhook(hookRequest("hook-token", eventBody))
	require.NoError(t, err)
	require.Equal(t, "PAYMENT_RECEIVED", ev.Type)
	require.Equal(t, "pay_9", ev.ChargeID)
	require.Equal(t, "42", ev.ExternalRef)
}

func TestParseWebhookUnauthorized(t *testing.T) {
	c := NewClient("http://x", "key", "hook-token", nil)

	_, err := c.ParseWebhook(hookRequest("wrong", eventBody))
	require.ErrorIs(t, err, payment.ErrUnauthorized)

	_, err = c.ParseWebhook(hookRequest("", eventBody))
	require.ErrorIs(t, err, payment.ErrUnauthorized)

	// Sem token configurado o webhook nunca é aceito.
	open := NewClient("http://x", "key", "", nil)
	_, err = open.ParseWebhook(hookRequest("", eventBody))
	require.ErrorIs(t, err, payment.ErrUnauthorized)
}

func TestParseWebhookBadBody(t *testing.T) {
	c := NewClient("http://x", "key", "hook-token", nil)
	_, err := c.ParseWebhook(hookRequest("hook-token", "not json"))
	require.Error(t, err)
	require.NotErrorIs(t, err, payment.ErrUnauthorized)
}
