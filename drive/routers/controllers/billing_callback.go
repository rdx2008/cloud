package controllers

import (
	"errors"
	"net/http"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/pkg/billing"
	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
	"github.com/gin-gonic/gin"
)

// AsaasWebhook receives payment notifications from Asaas. The request is authenticated by the
// token configured in the billing settings. A processing failure answers 500 so Asaas retries.
func AsaasWebhook(c *gin.Context) {
	dep := dependency.FromContext(c)

	ev, err := dep.PaymentProvider(c).ParseWebhook(c.Request)
	if errors.Is(err, payment.ErrUnauthorized) {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	if err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}

	if err := dep.BillingService(c).HandleEvent(c, ev); err != nil {
		if errors.Is(err, billing.ErrUnrecoverable) {
			// Retrying cannot help and repeated failures make the provider pause the webhook for everyone:
			// answer success and leave the error in the log for the administrator.
			dep.Logger().Error("Payment event %q for charge %q cannot be applied and needs manual attention: %s", ev.Type, ev.ChargeID, err)
			c.JSON(http.StatusOK, gin.H{})
			return
		}
		dep.Logger().Error("Failed to process payment event %q for charge %q: %s", ev.Type, ev.ChargeID, err)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{})
}
