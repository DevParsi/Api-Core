package ginnoapay

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/DevParsi/Api-Core/noapay"
)

type DeliveryStore interface {
	Seen(deliveryID string) (bool, error)
}

type HandlerOptions struct {
	Secret        string
	DeliveryStore DeliveryStore
	OnEvent       func(evt *noapay.Event) error
	Now           func() time.Time
}

func WebhookHandler(opts HandlerOptions) gin.HandlerFunc {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return func(c *gin.Context) {
		raw, err := c.GetRawData()
		if err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		sig := c.GetHeader("X-Starbot-Signature-V2")
		if err := noapay.VerifyWebhook(raw, sig, opts.Secret, opts.Now()); err != nil {
			c.Status(http.StatusUnauthorized)
			return
		}
		delivery := c.GetHeader("X-Starbot-Delivery")
		if opts.DeliveryStore != nil && delivery != "" {
			seen, err := opts.DeliveryStore.Seen(delivery)
			if err != nil {
				c.Status(http.StatusInternalServerError)
				return
			}
			if seen {
				c.Status(http.StatusOK)
				return
			}
		}
		var evt noapay.Event
		if err := json.Unmarshal(raw, &evt); err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		if opts.OnEvent != nil {
			done := make(chan error, 1)
			go func() { done <- opts.OnEvent(&evt) }()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
			}
		}
		c.Status(http.StatusOK)
	}
}
