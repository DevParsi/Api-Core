package noapay

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"time"
)

var sigV2Re = regexp.MustCompile(`^t=(\d{10}),v1=([a-f0-9]{64})$`)

func VerifyWebhook(rawBody []byte, signatureHeader, secret string, now time.Time) error {
	m := sigV2Re.FindStringSubmatch(signatureHeader)
	if m == nil {
		return errors.New("noapay: malformed X-Starbot-Signature-V2")
	}
	ts, _ := strconv.ParseInt(m[1], 10, 64)
	if d := now.Unix() - ts; d > 300 || d < -300 {
		return errors.New("noapay: webhook timestamp out of range")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(m[1]))
	mac.Write([]byte("."))
	mac.Write(rawBody)
	expected := mac.Sum(nil)
	given, err := hex.DecodeString(m[2])
	if err != nil || len(given) != len(expected) {
		return errors.New("noapay: bad signature hex")
	}
	if subtle.ConstantTimeCompare(given, expected) != 1 {
		return errors.New("noapay: signature mismatch")
	}
	return nil
}

type Event struct {
	Event          string          `json:"event"`
	InvoiceToken   *string         `json:"invoice_token"`
	OrderCode      *string         `json:"order_code"`
	Status         string          `json:"status"`
	TotalToman     string          `json:"total_toman"`
	Metadata       json.RawMessage `json:"metadata"`
	Quantity       *int            `json:"quantity"`
	APIVersion     *int            `json:"api_version,omitempty"`
	ExternalRef    *string         `json:"external_ref,omitempty"`
	PaidToman      *string         `json:"paid_toman,omitempty"`
	RemainingToman *string         `json:"remaining_toman,omitempty"`
	Reason         *string         `json:"reason,omitempty"`
	Timestamp      string          `json:"timestamp"`
}

func (e *Event) MetadataString() string {
	if len(e.Metadata) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(e.Metadata, &s); err == nil {
		return s
	}
	return ""
}

func (e *Event) IsPaid() bool {
	return e.Event == "invoice.confirmed" || e.Event == "invoice.completed"
}
