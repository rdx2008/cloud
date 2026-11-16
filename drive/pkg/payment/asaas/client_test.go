package asaas

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
	"github.com/stretchr/testify/require"
)

func newTestClient(t *testing.T, h http.HandlerFunc) *Client {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, "key-123", "hook-token", srv.Client())
}

func TestCreateCharge(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/v3/payments", r.URL.Path)
		require.Equal(t, "key-123", r.Header.Get("access_token"))
		var body struct {
			Customer          string      `json:"customer"`
			BillingType       string      `json:"billingType"`
			Value             json.Number `json:"value"`
			DueDate           string      `json:"dueDate"`
			Description       string      `json:"description"`
			ExternalReference string      `json:"externalReference"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, "cus_1", body.Customer)
		require.Equal(t, "UNDEFINED", body.BillingType)
		require.Equal(t, "123.45", body.Value.String())
		require.Equal(t, "2027-03-04", body.DueDate)
		require.Equal(t, "Plano Básico", body.Description)
		require.Equal(t, "42", body.ExternalReference)
		_, _ = w.Write([]byte(`{"id":"pay_9","invoiceUrl":"https://sandbox.asaas.com/i/9"}`))
	})

	charge, err := c.CreateCharge(context.Background(), payment.ChargeRequest{
		CustomerID:  "cus_1",
		AmountCents: 12345,
		DueDate:     time.Date(2027, 3, 4, 15, 0, 0, 0, time.UTC),
		Description: "Plano Básico",
		ExternalRef: "42",
	})
	require.NoError(t, err)
	require.Equal(t, "pay_9", charge.ID)
	require.Equal(t, "https://sandbox.asaas.com/i/9", charge.PaymentURL)
}

func TestCreateChargeAmountFormatting(t *testing.T) {
	var got string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Value json.Number `json:"value"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = body.Value.String()
		_, _ = w.Write([]byte(`{"id":"p","invoiceUrl":"u"}`))
	})
	for cents, want := range map[int64]string{500: "5.00", 1990: "19.90", 100000: "1000.00", 5: "0.05"} {
		_, err := c.CreateCharge(context.Background(), payment.ChargeRequest{CustomerID: "c", AmountCents: cents, DueDate: time.Now()})
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
}

func TestCreateChargeProviderError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"errors":[{"code":"invalid_value","description":"O valor mínimo é R$ 5,00"}]}`))
	})
	_, err := c.CreateCharge(context.Background(), payment.ChargeRequest{CustomerID: "c", AmountCents: 100, DueDate: time.Now()})
	require.Error(t, err)
	require.Contains(t, err.Error(), "O valor mínimo é R$ 5,00")
}

func TestEnsureCustomer(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/v3/customers", r.URL.Path)
		var body map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, "Maria", body["name"])
		require.Equal(t, "52998224725", body["cpfCnpj"])
		require.Equal(t, "maria@example.com", body["email"])
		require.Equal(t, "11999998888", body["mobilePhone"])
		_, _ = w.Write([]byte(`{"id":"cus_7"}`))
	})
	id, err := c.EnsureCustomer(context.Background(), payment.Customer{
		Name: "Maria", TaxID: "52998224725", Email: "maria@example.com", Phone: "11999998888",
	})
	require.NoError(t, err)
	require.Equal(t, "cus_7", id)
}

func TestCancelCharge(t *testing.T) {
	called := false
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		require.Equal(t, http.MethodDelete, r.Method)
		require.Equal(t, "/v3/payments/pay_9", r.URL.Path)
		_, _ = w.Write([]byte(`{"deleted":true,"id":"pay_9"}`))
	})
	require.NoError(t, c.CancelCharge(context.Background(), "pay_9"))
	require.True(t, called)
}

func TestPing(t *testing.T) {
	ok := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v3/finance/balance", r.URL.Path)
		_, _ = w.Write([]byte(`{"balance":0}`))
	})
	require.NoError(t, ok.Ping(context.Background()))

	denied := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"errors":[{"code":"invalid_access_token","description":"A chave de API informada é inválida"}]}`))
	})
	err := denied.Ping(context.Background())
	require.Error(t, err)
	require.Contains(t, err.Error(), "A chave de API informada é inválida")
}
