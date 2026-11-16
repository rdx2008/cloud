package admin

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBillingSecretsMasked(t *testing.T) {
	got := maskSettings(map[string]string{
		"asaas_api_key":       "abc",
		"asaas_webhook_token": "",
		"site_name":           "x",
	})
	require.Equal(t, secretMask, got["asaas_api_key"])
	require.Equal(t, "", got["asaas_webhook_token"], "segredo vazio continua vazio")
	require.Equal(t, "x", got["site_name"])
}

func TestBillingSecretsMaskedWritesDropped(t *testing.T) {
	got := filterMaskedWrites(map[string]string{
		"asaas_api_key":       secretMask,
		"asaas_webhook_token": "novo-token",
		"asaas_env":           "production",
	})
	require.NotContains(t, got, "asaas_api_key")
	require.Equal(t, "novo-token", got["asaas_webhook_token"])
	require.Equal(t, "production", got["asaas_env"])
}
