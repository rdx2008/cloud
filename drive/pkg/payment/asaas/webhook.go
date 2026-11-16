package asaas

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
)

// webhookTokenHeader is the header Asaas uses to carry the token configured on the webhook.
const webhookTokenHeader = "asaas-access-token"

// ParseWebhook authenticates the request by its token and extracts the event. When no token is
// configured the webhook is never accepted.
func (c *Client) ParseWebhook(r *http.Request) (*payment.Event, error) {
	got := r.Header.Get(webhookTokenHeader)
	if c.webhookToken == "" || subtle.ConstantTimeCompare([]byte(got), []byte(c.webhookToken)) != 1 {
		return nil, payment.ErrUnauthorized
	}

	raw, err := io.ReadAll(io.LimitReader(r.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("asaas: reading webhook: %w", err)
	}
	var body struct {
		Event   string `json:"event"`
		Payment struct {
			ID                string `json:"id"`
			ExternalReference string `json:"externalReference"`
		} `json:"payment"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("asaas: decoding webhook: %w", err)
	}
	return &payment.Event{
		Type:        body.Event,
		ChargeID:    body.Payment.ID,
		ExternalRef: body.Payment.ExternalReference,
	}, nil
}
