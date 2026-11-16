package controllers

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/pkg/billing"
	"github.com/stretchr/testify/require"
)

// C2: a failure that retrying cannot fix must not make the provider retry (and pause) forever.
func TestAsaasWebhookAnswersOKForUnrecoverableFailures(t *testing.T) {
	svc := &recordingBilling{err: fmt.Errorf("%w: plan 3 was deleted", billing.ErrUnrecoverable)}
	require.Equal(t, http.StatusOK, serveAsaasWebhook(t, svc, "hook-token", asaasEventBody).Code)
	require.Len(t, svc.events, 1)
}
