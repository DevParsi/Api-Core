// Package v2 is the NoaPay "custom gateway" API for Telegram bots and apps
// that render the card and amount in their own UI and upload receipts
// themselves.
//
// Every call except GET /api/v2 is signed with the key's webhook secret; the
// SDK always signs, because signing is always accepted. Create calls support
// an Idempotency-Key so retries cannot duplicate an invoice.
//
// Status values in v2 are normalised and "paid" really means paid. See
// [Invoice.State].
package v2

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/DevParsi/bundle-kit/noapay/v2"
)

// Normalised v2 invoice status values.
const (
	StatusAwaitingPayment = "awaiting_payment"
	StatusUnderReview     = "under_review"
	StatusPaid            = "paid"
	StatusRejected        = "rejected"
	StatusPartialPayment  = "partial_payment"
	StatusExpired         = "expired"
	StatusCancelled       = "cancelled"
)

// Card sources.
const (
	CardSourcePlatform = "platform"
	CardSourceOwn      = "own"
)

// on_open_invoice strategies. The v2 default is reject.
const (
	OnOpenInvoiceReject         = "reject"
	OnOpenInvoiceReturnExisting = "return_existing"
	OnOpenInvoiceCancelPrevious = "cancel_previous"
	OnOpenInvoiceAllow          = "allow"
)

// Limits mirrors capabilities.limits.
type Limits struct {
	RequestsPerMinute      int `json:"requests_per_minute"`
	CreatePerMinute        int `json:"create_per_minute"`
	ReceiptPerMinute       int `json:"receipt_per_minute"`
	WritePerMinute         int `json:"write_per_minute"`
	MaxReceiptMB           int `json:"max_receipt_mb"`
	IdempotencyKeyMaxChars int `json:"idempotency_key_max_chars"`
	SignatureWindowSeconds int `json:"signature_window_seconds"`
}

// Capabilities is the response of GET /api/v2. It works even when the custom
// gateway is disabled for the key, so check Enabled before using the rest of
// the package.
type Capabilities struct {
	Version         int      `json:"version"`
	Enabled         bool     `json:"enabled"`
	KeyLabel        string   `json:"key_label"`
	SigningRequired bool     `json:"signing_required"`
	CardSources     []string `json:"card_sources"`
	OwnCardAllowed  bool     `json:"own_card_allowed"`
	Limits          Limits   `json:"limits"`
	RequestID       string   `json:"request_id,omitempty"`
}

// Amount is the money block of a v2 invoice. Show TotalToman (and TotalRial)
// exactly: the buyer must transfer the offset-inclusive total.
type Amount struct {
	Currency            string        `json:"currency"`
	BaseToman           noapay.Toman  `json:"base_toman"`
	UniqueOffsetToman   noapay.Toman  `json:"unique_offset_toman"`
	TotalToman          noapay.Toman  `json:"total_toman"`
	TotalRial           int64         `json:"total_rial"`
	PaidToman           noapay.Toman  `json:"paid_toman"`
	RemainingToman      *noapay.Toman `json:"remaining_toman"`
	RemainingRial       *int64        `json:"remaining_rial"`
	ExactAmountRequired bool          `json:"exact_amount_required"`
}

// Card is the destination card shown while an invoice is open.
type Card struct {
	Source       string `json:"source"`
	Number       string `json:"number"`
	NumberMasked string `json:"number_masked"`
	Holder       string `json:"holder"`
	Bank         string `json:"bank"`
}

// Validity is the expiry block. Count down ExpiresInSeconds.
type Validity struct {
	ExpiresAt        string `json:"expires_at"`
	ExpiresInSeconds int    `json:"expires_in_seconds"`
}

// Customer identifies the buyer.
type Customer struct {
	TelegramID *int64 `json:"telegram_id"`
}

// Invoice is a v2 invoice.
type Invoice struct {
	ID                   string          `json:"id"`
	ExternalRef          string          `json:"external_ref"`
	Status               string          `json:"status"`
	RawStatus            string          `json:"raw_status"`
	Order                json.RawMessage `json:"order"`
	Amount               Amount          `json:"amount"`
	Card                 *Card           `json:"card"`
	Validity             Validity        `json:"validity"`
	CanChangeCard        bool            `json:"can_change_card"`
	CardChangeRetryAfter int             `json:"card_change_retry_after"`
	Customer             *Customer       `json:"customer"`
	Metadata             *string         `json:"metadata"`
	HostedURL            string          `json:"hosted_url"`
	CreatedAt            string          `json:"created_at"`
	UpdatedAt            string          `json:"updated_at"`
}

// IsPaid reports a verified payment (in v2, status "paid" really is paid).
func (i *Invoice) IsPaid() bool { return i != nil && i.Status == StatusPaid }

// IsUnderReview reports an uploaded receipt awaiting review.
func (i *Invoice) IsUnderReview() bool {
	return i != nil && (i.Status == StatusUnderReview || i.Status == StatusPartialPayment)
}

// IsOpen reports whether the invoice still accepts a receipt or a card change.
func (i *Invoice) IsOpen() bool {
	return i != nil && (i.Status == StatusAwaitingPayment || i.Status == StatusPartialPayment)
}

// IsFailed reports a rejected, expired or cancelled invoice.
func (i *Invoice) IsFailed() bool {
	return i != nil && (i.Status == StatusRejected || i.Status == StatusExpired || i.Status == StatusCancelled)
}

// State maps the v2 status onto [noapay.State].
func (i *Invoice) State() noapay.State {
	if i == nil {
		return noapay.StatePending
	}
	switch i.Status {
	case StatusPaid:
		return noapay.StatePaid
	case StatusUnderReview:
		return noapay.StateUnderReview
	case StatusRejected, StatusExpired:
		return noapay.StateFailed
	case StatusCancelled:
		return noapay.StateCancelled
	default:
		return noapay.StatePending
	}
}

// CreateRequest is the body of POST /api/v2/invoices. Unknown fields are
// rejected by the API, so only the documented fields exist here.
//
// Send AmountToman or Quantity. Bot keys require UserTelegramID; website keys
// may send CustomerRef instead.
type CreateRequest struct {
	UserTelegramID *int64 `json:"user_telegram_id,omitempty"`
	AmountToman    *int64 `json:"amount_toman,omitempty"`
	Quantity       *int   `json:"quantity,omitempty"`
	ExternalRef    string `json:"external_ref,omitempty"`
	CustomerRef    string `json:"customer_ref,omitempty"`
	ReturnURL      string `json:"return_url,omitempty"`
	CallbackURL    string `json:"callback_url,omitempty"`
	Metadata       string `json:"metadata,omitempty"`
	CardSource     string `json:"card_source,omitempty"`
	OnOpenInvoice  string `json:"on_open_invoice,omitempty"`
	FeeOnUser      *bool  `json:"fee_on_user,omitempty"`
	SplitFee       *bool  `json:"split_fee,omitempty"`
}

var (
	externalRefPattern = regexp.MustCompile(`^[A-Za-z0-9_.:/-]{1,64}$`)
	customerRefPattern = regexp.MustCompile(`^[A-Za-z0-9_.:@/-]{1,64}$`)
	idempotencyPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
)

// Validate performs the local checks that avoid a guaranteed API error.
func (r CreateRequest) Validate() error {
	if r.AmountToman == nil && r.Quantity == nil {
		return &noapay.APIError{Code: noapay.CodeInvalidAmount, Message: "amount_toman or quantity is required"}
	}
	if r.AmountToman != nil && *r.AmountToman <= 0 {
		return &noapay.APIError{Code: noapay.CodeInvalidAmount, Message: "amount_toman must be a positive integer number of Toman"}
	}
	if r.Quantity != nil && *r.Quantity <= 0 {
		return &noapay.APIError{Code: noapay.CodeInvalidQuantity, Message: "quantity must be positive"}
	}
	if r.ExternalRef != "" && !externalRefPattern.MatchString(r.ExternalRef) {
		return &noapay.APIError{Code: noapay.CodeValidationError, Message: "external_ref must be 1-64 chars of [A-Za-z0-9_.:/-]"}
	}
	if r.CustomerRef != "" && !customerRefPattern.MatchString(r.CustomerRef) {
		return &noapay.APIError{Code: noapay.CodeValidationError, Message: "customer_ref must be 1-64 chars of [A-Za-z0-9_.:@/-]"}
	}
	if len(r.Metadata) > 255 {
		return &noapay.APIError{Code: noapay.CodeValidationError, Message: "metadata must be at most 255 characters"}
	}
	switch r.CardSource {
	case "", CardSourcePlatform, CardSourceOwn:
	default:
		return &noapay.APIError{Code: noapay.CodeInvalidCardSource, Message: "card_source must be platform or own"}
	}
	switch r.OnOpenInvoice {
	case "", OnOpenInvoiceReject, OnOpenInvoiceReturnExisting, OnOpenInvoiceCancelPrevious, OnOpenInvoiceAllow:
	default:
		return &noapay.APIError{Code: noapay.CodeInvalidOnOpenInvoice, Message: "invalid on_open_invoice value"}
	}
	return nil
}

// ValidateIdempotencyKey checks the Idempotency-Key shape before sending.
func ValidateIdempotencyKey(key string) error {
	if key == "" {
		return nil
	}
	if !idempotencyPattern.MatchString(key) {
		return &noapay.APIError{Code: noapay.CodeInvalidIdempotencyKey, Message: "Idempotency-Key must be 1-128 chars of [A-Za-z0-9_.:-]"}
	}
	return nil
}

// Created is the response of POST /api/v2/invoices. ReusedOpenInvoice is true
// when on_open_invoice returned an existing open invoice (HTTP 200).
type Created struct {
	Invoice           Invoice `json:"invoice"`
	ReusedOpenInvoice bool    `json:"reused_open_invoice"`
}

// ReceiptResult is the response of a receipt upload. Receipt is "submitted",
// or "remaining" for a partial-payment top-up.
type ReceiptResult struct {
	Invoice Invoice `json:"invoice"`
	Receipt string  `json:"receipt"`
}

// CancelResult is the response of cancelling an invoice.
type CancelResult struct {
	Invoice          Invoice `json:"invoice"`
	AlreadyCancelled bool    `json:"already_cancelled"`
}

// ListParams filters GET /api/v2/invoices. Exactly one of UserTelegramID,
// ExternalRef or CustomerRef is normally used.
type ListParams struct {
	UserTelegramID *int64
	ExternalRef    string
	CustomerRef    string
	Open           bool
	Limit          int
}

// Values renders the parameters as a query string.
func (p ListParams) Values() url.Values {
	q := url.Values{}
	if p.UserTelegramID != nil {
		q.Set("user_telegram_id", strconv.FormatInt(*p.UserTelegramID, 10))
	}
	if p.ExternalRef != "" {
		q.Set("external_ref", p.ExternalRef)
	}
	if p.CustomerRef != "" {
		q.Set("customer_ref", p.CustomerRef)
	}
	if p.Open {
		q.Set("open", "1")
	}
	if p.Limit > 0 {
		if p.Limit > 50 {
			p.Limit = 50
		}
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	return q
}

// MaxReceiptBytes is the largest receipt the API accepts (10 MB).
const MaxReceiptBytes = 10 << 20

// MaxBase64ReceiptBytes is the largest JSON base64 body the API accepts (1 MB).
const MaxBase64ReceiptBytes = 1 << 20

var receiptMIME = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
}

// ReceiptContentType guesses an accepted receipt media type from a filename.
func ReceiptContentType(filename string) string {
	if mime, ok := receiptMIME[strings.ToLower(filepath.Ext(filename))]; ok {
		return mime
	}
	return "application/octet-stream"
}
