package noapay

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Stable machine-readable error codes returned by NoaPay. Branch on these;
// the human-readable Message may change at any time.
const (
	CodeInvalidAPIKey           = "INVALID_API_KEY"
	CodeAPIKeyDisabled          = "API_KEY_DISABLED"
	CodeAPIKeyPendingApproval   = "API_KEY_PENDING_APPROVAL"
	CodeAPIKeyRejected          = "API_KEY_REJECTED"
	CodeAPIBlocked              = "API_BLOCKED"
	CodeValidationError         = "VALIDATION_ERROR"
	CodeInvalidAmount           = "INVALID_AMOUNT"
	CodeInvalidQuantity         = "INVALID_QUANTITY"
	CodeInvalidPaymentChannel   = "INVALID_PAYMENT_CHANNEL"
	CodeInvalidOnOpenInvoice    = "INVALID_ON_OPEN_INVOICE"
	CodeInvalidSplitFee         = "INVALID_SPLIT_FEE"
	CodeInvalidReuse            = "INVALID_REUSE"
	CodeReturnHostNotAllowed    = "RETURN_HOST_NOT_ALLOWED"
	CodeWebhookHTTPSRequired    = "WEBHOOK_HTTPS_REQUIRED"
	CodeInvalidCallback         = "INVALID_CALLBACK"
	CodeInvalidJSON             = "INVALID_JSON"
	CodeFeeWalletInsufficient   = "FEE_WALLET_INSUFFICIENT"
	CodeWebClosed               = "WEB_CLOSED"
	CodeInvoiceNotFound         = "INVOICE_NOT_FOUND"
	CodeOrderNotFound           = "ORDER_NOT_FOUND"
	CodeOpenInvoiceExists       = "OPEN_INVOICE_EXISTS"
	CodeDailyLimitExceeded      = "DAILY_LIMIT_EXCEEDED"
	CodeUserPurchaseLimit       = "USER_PURCHASE_LIMIT_EXCEEDED"
	CodeBotDailyLimitExceeded   = "BOT_DAILY_LIMIT_EXCEEDED"
	CodeRateLimitExceeded       = "RATE_LIMIT_EXCEEDED"
	CodeNoCardsAvailable        = "NO_CARDS_AVAILABLE"
	CodeNoOwnerCards            = "NO_OWNER_CARDS"
	CodeOwnerCardsPending       = "OWNER_CARDS_PENDING"
	CodeNoOwner                 = "NO_OWNER"
	CodeBotOffline              = "BOT_OFFLINE"
	CodeAmountBusy              = "AMOUNT_BUSY"
	CodeCancelPreviousFailed    = "CANCEL_PREVIOUS_FAILED"
	CodeServerError             = "SERVER_ERROR"
	CodeInvalidResponse         = "INVALID_RESPONSE"
	CodeInvalidIdempotencyKey   = "INVALID_IDEMPOTENCY_KEY"
	CodeIdempotencyConflict     = "IDEMPOTENCY_CONFLICT"
	CodePlatformCardNotAllowed  = "PLATFORM_CARD_NOT_ALLOWED"
	CodeCustomGatewayDisabled   = "CUSTOM_GATEWAY_DISABLED"
	CodeInvalidCardSource       = "INVALID_CARD_SOURCE"
	CodeOwnCardNotAllowed       = "OWN_CARD_NOT_ALLOWED"
	CodeInvalidInvoiceID        = "INVALID_INVOICE_ID"
	CodeInvoiceExpired          = "INVOICE_EXPIRED"
	CodeInvoiceAlreadyProcessed = "INVOICE_ALREADY_PROCESSED"
	CodeInvoiceNotCancellable   = "INVOICE_NOT_CANCELLABLE"
	CodeNotPartialPayment       = "NOT_PARTIAL_PAYMENT"
	CodeNoFile                  = "NO_FILE"
	CodeInvalidFile             = "INVALID_FILE"
	CodeFileTooLarge            = "FILE_TOO_LARGE"
	CodeCardChangeDisabled      = "CARD_CHANGE_DISABLED"
	CodeCardChangeLimit         = "CARD_CHANGE_LIMIT"
	CodeCardChangeCooldown      = "CARD_CHANGE_COOLDOWN"
	CodeNoAlternateCard         = "NO_ALTERNATE_CARD"
	CodeReviewUnavailable       = "REVIEW_UNAVAILABLE"
	CodeSigningSecretMissing    = "SIGNING_SECRET_MISSING"
	CodeSignatureRequired       = "SIGNATURE_REQUIRED"
	CodeTimestampOutOfRange     = "TIMESTAMP_OUT_OF_RANGE"
	CodeInvalidNonce            = "INVALID_NONCE"
	CodeInvalidSignature        = "INVALID_SIGNATURE"
	CodeNonceReplayed           = "NONCE_REPLAYED"
	CodeNotFound                = "NOT_FOUND"
)

// APIError is a structured failure returned by the NoaPay API.
//
// It implements error and supports errors.As. Use [IsCode] or
// [APIError.IsCode] to branch on Code, which is stable, and never parse
// Message.
type APIError struct {
	// StatusCode is the HTTP status of the response (0 for transport errors
	// synthesised by the SDK).
	StatusCode int
	// Code is the machine-readable NoaPay error_code.
	Code string
	// Message is the human-readable error text (Persian or English).
	Message string
	// Data is the raw `data` member of the error envelope. Some errors —
	// notably OPEN_INVOICE_EXISTS — carry details such as open_invoice.
	Data json.RawMessage
	// RequestID is the X-Request-Id / request_id value, when supplied.
	RequestID string
	// RetryAfter is the server-requested delay before a retry is safe.
	RetryAfter time.Duration
	// Header holds the response headers.
	Header http.Header
}

// Error implements error.
func (e *APIError) Error() string {
	if e == nil {
		return "noapay: <nil>"
	}
	status := ""
	if e.StatusCode != 0 {
		status = " " + strconv.Itoa(e.StatusCode)
	}
	code := ""
	if e.Code != "" {
		code = " " + e.Code
	}
	msg := strings.TrimSpace(e.Message)
	if msg == "" {
		msg = http.StatusText(e.StatusCode)
	}
	out := "noapay" + status + code
	if msg != "" {
		out += ": " + msg
	}
	if e.RequestID != "" {
		out += " (request_id " + e.RequestID + ")"
	}
	return out
}

// IsRetryable reports whether the request may be retried after a short delay:
// 429 responses and 5xx server errors.
func (e *APIError) IsRetryable() bool {
	if e == nil {
		return false
	}
	return e.StatusCode == http.StatusTooManyRequests || e.StatusCode >= 500
}

// IsCode reports whether the error code equals any of the supplied values.
func (e *APIError) IsCode(codes ...string) bool {
	if e == nil {
		return false
	}
	for _, code := range codes {
		if e.Code == code {
			return true
		}
	}
	return false
}

// IsNotFound reports whether the resource does not exist (or belongs to
// another key).
func (e *APIError) IsNotFound() bool {
	return e.IsCode(CodeInvoiceNotFound, CodeOrderNotFound, CodeNotFound) || (e != nil && e.StatusCode == http.StatusNotFound)
}

// Is makes errors.Is(err, CodeError(code)) match this API error.
func (e *APIError) Is(target error) bool {
	other, ok := target.(*codeError)
	return ok && e != nil && e.Code == other.code
}

type codeError struct{ code string }

func (c *codeError) Error() string { return c.code }

// CodeError returns an error that matches any [APIError] carrying code via
// errors.Is. It is a convenience for switch-free checks:
//
//	if errors.Is(err, noapay.CodeError(noapay.CodeRateLimitExceeded)) { ... }
func CodeError(code string) error { return &codeError{code: code} }

// Is supports errors.Is(err, noapay.CodeError(code)).
func (c *codeError) Is(target error) bool {
	other, ok := target.(*codeError)
	return ok && other.code == c.code
}

// ErrorCode extracts the NoaPay error code from any error in the chain.
// It returns "" when err is not an API error.
func ErrorCode(err error) string {
	if apiErr := AsAPIError(err); apiErr != nil {
		return apiErr.Code
	}
	return ""
}

// IsCode reports whether err is an [APIError] with one of the given codes.
func IsCode(err error, codes ...string) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.IsCode(codes...)
}

// AsAPIError returns the [APIError] in err's chain, or nil.
func AsAPIError(err error) *APIError {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr
	}
	return nil
}

// IsRetryable reports whether err is an API error that may be retried.
func IsRetryable(err error) bool {
	apiErr := AsAPIError(err)
	return apiErr != nil && apiErr.IsRetryable()
}

// TransportError wraps a network-level failure (DNS, TLS, timeout, connection
// reset) that happened before a usable HTTP response was received.
type TransportError struct {
	OP  string
	Err error
}

func (e *TransportError) Error() string {
	return fmt.Sprintf("noapay: transport error during %s: %v", e.OP, e.Err)
}

func (e *TransportError) Unwrap() error { return e.Err }

// Envelope is the response shape shared by both API versions.
//
// Success responses: {"success":true,"data":{…},"error":null,"error_code":null}
// Error responses:   {"success":false,"data":null,"error":"…","error_code":"…"}
type Envelope struct {
	Success    bool            `json:"success"`
	Data       json.RawMessage `json:"data"`
	Error      *string         `json:"error"`
	ErrorCode  *string         `json:"error_code"`
	RequestID  string          `json:"request_id,omitempty"`
	RetryAfter json.Number     `json:"retry_after,omitempty"`
}

// RateLimit is the draft-standard RateLimit-* view of a response.
type RateLimit struct {
	Limit     int
	Remaining int
	Reset     time.Duration
	ResetAt   time.Time
}

func parseRateLimit(header http.Header) RateLimit {
	var rl RateLimit
	if header == nil {
		return rl
	}
	rl.Limit = atoiDefault(header.Get("RateLimit-Limit"), 0)
	rl.Remaining = atoiDefault(header.Get("RateLimit-Remaining"), -1)
	if reset := header.Get("RateLimit-Reset"); reset != "" {
		if secs, err := strconv.Atoi(strings.TrimSpace(reset)); err == nil {
			rl.Reset = time.Duration(secs) * time.Second
			rl.ResetAt = time.Now().Add(rl.Reset)
		}
	}
	return rl
}

func atoiDefault(s string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return fallback
	}
	return n
}
