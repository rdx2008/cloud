// Package asaas implements payment.Provider on top of the Asaas v3 REST API.
package asaas

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
)

const (
	// SandboxURL and ProductionURL are the API roots for each environment.
	SandboxURL    = "https://api-sandbox.asaas.com"
	ProductionURL = "https://api.asaas.com"

	maxResponseBytes = 1 << 20
)

// Client talks to Asaas. Use NewClient.
type Client struct {
	baseURL      string
	apiKey       string
	webhookToken string
	http         *http.Client
}

var _ payment.Provider = (*Client)(nil)

// NewClient builds a client. A nil httpc gets a default client with a 15 second timeout.
func NewClient(baseURL, apiKey, webhookToken string, httpc *http.Client) *Client {
	if httpc == nil {
		httpc = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{
		baseURL:      strings.TrimRight(baseURL, "/"),
		apiKey:       apiKey,
		webhookToken: webhookToken,
		http:         httpc,
	}
}

type apiError struct {
	Errors []struct {
		Code        string `json:"code"`
		Description string `json:"description"`
	} `json:"errors"`
}

// do sends a JSON request and decodes a JSON response. Non-2xx answers become errors that
// carry the description Asaas returned.
func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		buf, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("access_token", c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "cloudreve-billing")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("asaas: request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("asaas: reading response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var ae apiError
		if json.Unmarshal(raw, &ae) == nil && len(ae.Errors) > 0 {
			msgs := make([]string, 0, len(ae.Errors))
			for _, e := range ae.Errors {
				msgs = append(msgs, e.Description)
			}
			joined := strings.Join(msgs, "; ")
			// Validation problems (HTTP 4xx other than credentials) are about what the customer sent.
			if resp.StatusCode >= 400 && resp.StatusCode < 500 &&
				resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
				return &payment.RejectedError{Message: joined}
			}
			return fmt.Errorf("asaas: %s (HTTP %d)", joined, resp.StatusCode)
		}
		return fmt.Errorf("asaas: HTTP %d", resp.StatusCode)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("asaas: decoding response: %w", err)
		}
	}
	return nil
}

// EnsureCustomer creates the customer at Asaas and returns its id.
func (c *Client) EnsureCustomer(ctx context.Context, cu payment.Customer) (string, error) {
	in := map[string]string{
		"name":        cu.Name,
		"cpfCnpj":     cu.TaxID,
		"email":       cu.Email,
		"mobilePhone": cu.Phone,
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.do(ctx, http.MethodPost, "/v3/customers", in, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

// CreateCharge creates a standalone charge of billing type UNDEFINED, which lets the payer
// choose Pix or card on the provider's payment page.
func (c *Client) CreateCharge(ctx context.Context, r payment.ChargeRequest) (*payment.Charge, error) {
	in := map[string]any{
		"customer":          r.CustomerID,
		"billingType":       "UNDEFINED",
		"value":             json.Number(centsToReais(r.AmountCents)),
		"dueDate":           r.DueDate.Format("2006-01-02"),
		"description":       r.Description,
		"externalReference": r.ExternalRef,
	}
	var out struct {
		ID         string `json:"id"`
		InvoiceURL string `json:"invoiceUrl"`
	}
	if err := c.do(ctx, http.MethodPost, "/v3/payments", in, &out); err != nil {
		return nil, err
	}
	return &payment.Charge{ID: out.ID, PaymentURL: out.InvoiceURL}, nil
}

// CancelCharge removes a charge that has not been paid.
func (c *Client) CancelCharge(ctx context.Context, chargeID string) error {
	return c.do(ctx, http.MethodDelete, "/v3/payments/"+chargeID, nil, nil)
}

// Ping checks the credentials by reading the account balance.
func (c *Client) Ping(ctx context.Context) error {
	return c.do(ctx, http.MethodGet, "/v3/finance/balance", nil, nil)
}

// centsToReais formats integer cents as a decimal amount without floating point.
func centsToReais(cents int64) string {
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}
