package asaas

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
	"github.com/stretchr/testify/require"
)

// I8: validation errors from the provider reach the customer; credential problems do not.
func TestProviderRejectionIsTypedForValidationErrorsOnly(t *testing.T) {
	invalidPhone := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"errors":[{"code":"invalid_object","description":"O telefone informado é inválido"}]}`))
	})
	_, err := invalidPhone.EnsureCustomer(context.Background(), payment.Customer{Name: "Maria", TaxID: "52998224725"})
	var rejected *payment.RejectedError
	require.True(t, errors.As(err, &rejected))
	require.Equal(t, "O telefone informado é inválido", rejected.Message)

	badKey := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"errors":[{"code":"invalid_access_token","description":"A chave de API informada é inválida"}]}`))
	})
	_, err = badKey.CreateCharge(context.Background(), payment.ChargeRequest{CustomerID: "c", AmountCents: 1000, DueDate: time.Now()})
	require.Error(t, err)
	require.False(t, errors.As(err, &rejected), "problema de credencial é do administrador, não do cliente")
}
