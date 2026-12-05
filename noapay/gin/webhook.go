// Package ginnoapay provides a Gin handler for NoaPay webhooks. It verifies the
// signature over the raw body, deduplicates deliveries and acknowledges within
// NoaPay's 4 second deadline.
package ginnoapay

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/DevParsi/bundle-kit/noapay/v2"
)

// HandlerOptions is the webhook configuration, identical to
// [noapay.WebhookOptions].
type HandlerOptions = noapay.WebhookOptions

// NewHandler builds a Gin handler and reports configuration errors.
func NewHandler(opts HandlerOptions) (gin.HandlerFunc, error) {
	webhook, err := noapay.NewWebhook(opts)
	if err != nil {
		return nil, err
	}
	limit := webhook.MaxBodyBytes()
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodPost {
			c.Header("Allow", http.MethodPost)
			c.Status(http.StatusMethodNotAllowed)
			return
		}
		raw, err := io.ReadAll(io.LimitReader(c.Request.Body, limit+1))
		if err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		if int64(len(raw)) > limit {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		result := webhook.Process(c.Request.Context(), raw, c.Request.Header)
		if result.StatusCode != http.StatusOK {
			c.Status(result.StatusCode)
			return
		}
		c.String(http.StatusOK, "ok")
	}, nil
}

// WebhookHandler is NewHandler for setups where the secret is known to be
// configured. It panics when the options are invalid, which can only happen at
// startup; use NewHandler to handle the error instead.
func WebhookHandler(opts HandlerOptions) gin.HandlerFunc {
	handler, err := NewHandler(opts)
	if err != nil {
		panic("ginnoapay: " + err.Error())
	}
	return handler
}
