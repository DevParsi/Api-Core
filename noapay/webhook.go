package noapay

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Webhook defaults.
const (
	// WebhookTolerance is the maximum accepted clock skew between the delivery
	// timestamp and the server clock.
	WebhookTolerance = 300 * time.Second
	// DefaultMaxBodyBytes bounds a webhook body.
	DefaultMaxBodyBytes = 1 << 20
	// DefaultHandlerTimeout bounds the event handler; NoaPay gives up after 4s,
	// so the default leaves a margin when events are handled synchronously.
	DefaultHandlerTimeout = 3 * time.Second
)

var (
	// ErrMissingSecret is returned when no webhook secret is configured.
	ErrMissingSecret = errors.New("noapay: webhook secret is empty")
	// ErrMalformedSignature is returned when the signature header does not have
	// the form "t=<unix>,v1=<64 hex chars>".
	ErrMalformedSignature = errors.New("noapay: malformed webhook signature header")
	// ErrStaleTimestamp is returned when the delivery timestamp is outside the
	// 300 second window.
	ErrStaleTimestamp = errors.New("noapay: webhook timestamp outside the 300s window")
	// ErrSignatureMismatch is returned when the HMAC does not match.
	ErrSignatureMismatch = errors.New("noapay: webhook signature mismatch")
	// ErrBodyTooLarge is returned when the body exceeds MaxBodyBytes.
	ErrBodyTooLarge = errors.New("noapay: webhook body too large")
)

var signatureV2Pattern = regexp.MustCompile(`^t=(\d{10}),v1=([a-f0-9]{64})$`)

// VerifySignature authenticates a webhook using X-Starbot-Signature-V2.
//
// rawBody must be the exact bytes received: never re-encode a decoded JSON
// body first, because frameworks normalise key order and whitespace and the
// HMAC then fails. secret is the key's webhook secret used as a plain string
// (never hex-decoded). now may be zero, in which case time.Now() is used.
//
// The accepted header format is t=<unix seconds>,v1=<hex HMAC-SHA256>, where
// the signed message is "<t>.<raw body>".
func VerifySignature(rawBody []byte, signatureHeader, secret string, now time.Time) error {
	if strings.TrimSpace(secret) == "" {
		return ErrMissingSecret
	}
	match := signatureV2Pattern.FindStringSubmatch(strings.TrimSpace(signatureHeader))
	if match == nil {
		return ErrMalformedSignature
	}
	timestamp := match[1]
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return ErrMalformedSignature
	}
	if now.IsZero() {
		now = time.Now()
	}
	skew := now.Unix() - ts
	if skew > int64(WebhookTolerance/time.Second) || skew < -int64(WebhookTolerance/time.Second) {
		return fmt.Errorf("%w (skew %ds)", ErrStaleTimestamp, skew)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(rawBody)
	expected := mac.Sum(nil)
	given, err := hex.DecodeString(match[2])
	if err != nil || len(given) != sha256.Size {
		return ErrMalformedSignature
	}
	if subtle.ConstantTimeCompare(given, expected) != 1 {
		return ErrSignatureMismatch
	}
	return nil
}

// VerifyLegacySignature validates the legacy X-Starbot-Signature header, which
// is a plain hex HMAC-SHA256 of the raw body with no timestamp. Prefer V2.
func VerifyLegacySignature(rawBody []byte, signatureHeader, secret string) error {
	if strings.TrimSpace(secret) == "" {
		return ErrMissingSecret
	}
	givenHex := strings.ToLower(strings.TrimSpace(signatureHeader))
	if len(givenHex) != sha256.Size*2 {
		return ErrMalformedSignature
	}
	given, err := hex.DecodeString(givenHex)
	if err != nil {
		return ErrMalformedSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(rawBody)
	if subtle.ConstantTimeCompare(given, mac.Sum(nil)) != 1 {
		return ErrSignatureMismatch
	}
	return nil
}

// verifyHeaders verifies the signature headers of a webhook request, using
// X-Starbot-Signature-V2 and optionally falling back to the legacy header.
func verifyHeaders(rawBody []byte, headers http.Header, secret string, now time.Time, allowLegacy bool) error {
	if headers == nil {
		return ErrMalformedSignature
	}
	if sig := headers.Get("X-Starbot-Signature-V2"); sig != "" {
		if now.IsZero() {
			now = time.Now()
		}
		return VerifySignature(rawBody, sig, secret, now)
	}
	if allowLegacy {
		if sig := headers.Get("X-Starbot-Signature"); sig != "" {
			return VerifyLegacySignature(rawBody, sig, secret)
		}
	}
	return ErrMalformedSignature
}

// Event is a parsed NoaPay webhook payload.
//
// Unknown fields are ignored, as required by the API contract, so new NoaPay
// fields never break an integration.
type Event struct {
	Event          string          `json:"event"`
	InvoiceToken   *string         `json:"invoice_token"`
	OrderCode      *string         `json:"order_code"`
	Status         string          `json:"status"`
	Quantity       *int            `json:"quantity"`
	StarsCount     *int            `json:"stars_count"`
	TotalToman     Toman           `json:"total_toman"`
	Metadata       json.RawMessage `json:"metadata"`
	Timestamp      string          `json:"timestamp"`
	APIVersion     *int            `json:"api_version,omitempty"`
	ExternalRef    *string         `json:"external_ref,omitempty"`
	PaidToman      *Toman          `json:"paid_toman,omitempty"`
	RemainingToman *Toman          `json:"remaining_toman,omitempty"`
	Reason         *string         `json:"reason,omitempty"`
	BuyerInfo      json.RawMessage `json:"buyer_info,omitempty"`

	// DeliveryID is the X-Starbot-Delivery header of the delivery.
	DeliveryID string `json:"-"`
}

// ParseEvent decodes a webhook body. Verify the signature first.
func ParseEvent(rawBody []byte) (*Event, error) {
	var evt Event
	if err := json.Unmarshal(rawBody, &evt); err != nil {
		return nil, fmt.Errorf("noapay: decode webhook: %w", err)
	}
	if strings.TrimSpace(evt.Event) == "" {
		return nil, errors.New("noapay: webhook has no event name")
	}
	return &evt, nil
}

// IsPaid reports whether the event marks a verified payment.
// Both invoice.confirmed and invoice.completed may arrive; handle each
// idempotently.
func (e *Event) IsPaid() bool {
	if e == nil {
		return false
	}
	return e.Event == "invoice.confirmed" || e.Event == "invoice.completed" ||
		e.Status == "confirmed" || e.Status == "completed"
}

// IsReceiptSent reports whether the buyer uploaded a receipt that is awaiting
// review (not paid).
func (e *Event) IsReceiptSent() bool {
	if e == nil {
		return false
	}
	return e.Event == "order.receipt_sent" || e.Status == "receipt_sent"
}

// IsFailed reports whether the payment failed for good.
func (e *Event) IsFailed() bool {
	return e != nil && (e.IsRejected() || e.IsExpired() || e.IsCancelled())
}

// IsRejected reports a rejected receipt.
func (e *Event) IsRejected() bool {
	return e != nil && (e.Event == "invoice.rejected" || e.Status == "rejected")
}

// IsExpired reports an invoice that timed out or was cancelled by an admin.
func (e *Event) IsExpired() bool {
	return e != nil && (e.Event == "invoice.expired" || e.Status == "expired")
}

// IsCancelled reports a cancelled invoice.
func (e *Event) IsCancelled() bool {
	return e != nil && (e.Event == "invoice.cancelled" || e.Status == "cancelled")
}

// IsPartialPayment reports an underpaid v2 invoice; RemainingToman is due.
func (e *Event) IsPartialPayment() bool {
	return e != nil && (e.Event == "order.partial_payment" || e.Status == "partial_payment")
}

// IsPing reports the dashboard test event. Answer 200; it has no invoice.
func (e *Event) IsPing() bool { return e != nil && e.Event == "ping" }

// State maps the event to the version-independent order state.
func (e *Event) State() State {
	switch {
	case e == nil:
		return StatePending
	case e.IsPaid():
		return StatePaid
	case e.IsReceiptSent() || e.IsPartialPayment():
		return StateUnderReview
	case e.IsCancelled():
		return StateCancelled
	case e.IsFailed():
		return StateFailed
	default:
		return StatePending
	}
}

// MetadataString returns the string metadata (your order id), or "".
func (e *Event) MetadataString() string {
	if e == nil || len(e.Metadata) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(e.Metadata, &s); err == nil {
		return s
	}
	return ""
}

// MetadataObject decodes object metadata such as {"test":true} from ping
// events. It returns nil for string metadata.
func (e *Event) MetadataObject() map[string]any {
	if e == nil || len(e.Metadata) == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(e.Metadata, &m); err == nil {
		return m
	}
	return nil
}

// InvoiceTokenString returns the invoice token or "".
func (e *Event) InvoiceTokenString() string {
	if e == nil || e.InvoiceToken == nil {
		return ""
	}
	return *e.InvoiceToken
}

// DeliveryStore records webhook deliveries so that retries and the
// confirmed/completed pair are processed once.
//
// Claim must be atomic. In SQL: INSERT INTO noapay_deliveries(id) VALUES($1)
// ON CONFLICT DO NOTHING, then first = rows affected == 1.
type DeliveryStore interface {
	// Claim marks deliveryID as handled and reports whether this call was the
	// first to see it.
	Claim(deliveryID string) (first bool, err error)
}

// DeliveryReleaser is an optional extension of [DeliveryStore]: when an event
// handler fails, the SDK releases the claim so that a NoaPay retry can be
// processed again.
type DeliveryReleaser interface {
	Release(deliveryID string) error
}

// MemoryDeliveryStore is an in-memory [DeliveryStore] for tests and
// single-process tools. Use a database in production: a restart forgets the
// claims.
type MemoryDeliveryStore struct {
	mu      sync.Mutex
	seen    map[string]time.Time
	ttl     time.Duration
	lastGC  time.Time
	maxSize int
}

// NewMemoryDeliveryStore returns a store that expires deliveries after ttl.
// A non-positive ttl defaults to 24 hours.
func NewMemoryDeliveryStore(ttl time.Duration) *MemoryDeliveryStore {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &MemoryDeliveryStore{
		seen:    make(map[string]time.Time),
		ttl:     ttl,
		lastGC:  time.Now(),
		maxSize: 100_000,
	}
}

// Claim implements [DeliveryStore].
func (s *MemoryDeliveryStore) Claim(deliveryID string) (bool, error) {
	if deliveryID == "" {
		return true, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if len(s.seen) >= s.maxSize || now.Sub(s.lastGC) > time.Minute {
		for id, at := range s.seen {
			if now.Sub(at) > s.ttl {
				delete(s.seen, id)
			}
		}
		s.lastGC = now
	}
	if _, ok := s.seen[deliveryID]; ok {
		return false, nil
	}
	s.seen[deliveryID] = now
	return true, nil
}

// Release implements [DeliveryReleaser].
func (s *MemoryDeliveryStore) Release(deliveryID string) error {
	if deliveryID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.seen, deliveryID)
	return nil
}

// Len returns the number of stored deliveries (tests).
func (s *MemoryDeliveryStore) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.seen)
}

// WebhookOptions configures a [Webhook].
type WebhookOptions struct {
	// Secret is the key's webhook secret (required).
	Secret string
	// DeliveryStore deduplicates deliveries. Strongly recommended.
	DeliveryStore DeliveryStore
	// OnEvent handles a verified event. Returning an error triggers OnError and,
	// when events are handled synchronously, a 500 response so NoaPay retries.
	OnEvent func(ctx context.Context, evt *Event) error
	// OnError receives handler failures. Optional.
	OnError func(ctx context.Context, evt *Event, err error)
	// Logger records background handler failures. Optional.
	Logger *slog.Logger
	// Now overrides the clock (tests).
	Now func() time.Time
	// MaxBodyBytes bounds the body. Default: 1 MiB.
	MaxBodyBytes int64
	// SyncEvents handles events before responding. The default false answers
	// 200 immediately and handles the event in the background, which keeps
	// NoaPay's 4 second delivery deadline safe.
	SyncEvents bool
	// AllowLegacySignature also accepts the legacy X-Starbot-Signature header.
	AllowLegacySignature bool
	// HandlerTimeout bounds OnEvent. Default: 3s.
	HandlerTimeout time.Duration
}

// Webhook verifies, deduplicates and dispatches NoaPay webhooks. It is safe
// for concurrent use.
type Webhook struct {
	opts WebhookOptions
}

// NewWebhook validates the options and returns a webhook processor.
func NewWebhook(opts WebhookOptions) (*Webhook, error) {
	if strings.TrimSpace(opts.Secret) == "" {
		return nil, ErrMissingSecret
	}
	if opts.MaxBodyBytes <= 0 {
		opts.MaxBodyBytes = DefaultMaxBodyBytes
	}
	if opts.HandlerTimeout <= 0 {
		opts.HandlerTimeout = DefaultHandlerTimeout
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Webhook{opts: opts}, nil
}

// Result is the outcome of [Webhook.Process].
type Result struct {
	// StatusCode is the HTTP status the adapter must return.
	StatusCode int
	// Event is the verified event, nil for invalid or oversized deliveries.
	Event *Event
	// Duplicate reports an already handled delivery (respond 200 and stop).
	Duplicate bool
	// Handled reports that OnEvent ran (or was scheduled) for this event.
	Handled bool
	// Err is the verification, decoding or handler error.
	Err error
}

// Process verifies, parses, deduplicates and dispatches one delivery. The
// caller only has to write Result.StatusCode.
func (w *Webhook) Process(ctx context.Context, rawBody []byte, headers http.Header) *Result {
	if int64(len(rawBody)) > w.opts.MaxBodyBytes {
		return &Result{StatusCode: http.StatusRequestEntityTooLarge, Err: ErrBodyTooLarge}
	}
	if err := verifyHeaders(rawBody, headers, w.opts.Secret, w.opts.Now(), w.opts.AllowLegacySignature); err != nil {
		return &Result{StatusCode: http.StatusUnauthorized, Err: err}
	}
	evt, err := ParseEvent(rawBody)
	if err != nil {
		return &Result{StatusCode: http.StatusBadRequest, Err: err}
	}
	if headers != nil {
		evt.DeliveryID = strings.TrimSpace(headers.Get("X-Starbot-Delivery"))
	}
	if evt.IsPing() {
		return &Result{StatusCode: http.StatusOK, Event: evt}
	}

	if w.opts.DeliveryStore != nil && evt.DeliveryID != "" {
		first, err := w.opts.DeliveryStore.Claim(evt.DeliveryID)
		if err != nil {
			w.log(ctx, slog.LevelError, "delivery store failed", "delivery", evt.DeliveryID, "error", err)
			return &Result{StatusCode: http.StatusInternalServerError, Event: evt, Err: fmt.Errorf("noapay: delivery store: %w", err)}
		}
		if !first {
			return &Result{StatusCode: http.StatusOK, Event: evt, Duplicate: true}
		}
	}

	if w.opts.OnEvent == nil {
		return &Result{StatusCode: http.StatusOK, Event: evt}
	}

	if w.opts.SyncEvents {
		runCtx, cancel := context.WithTimeout(ctx, w.opts.HandlerTimeout)
		defer cancel()
		if err := w.opts.OnEvent(runCtx, evt); err != nil {
			w.release(evt)
			w.reportError(runCtx, evt, err)
			return &Result{StatusCode: http.StatusInternalServerError, Event: evt, Err: err}
		}
		return &Result{StatusCode: http.StatusOK, Event: evt, Handled: true}
	}

	// Reply first, then handle, so NoaPay's 4 second deadline is never missed.
	go func(evt *Event) {
		runCtx, cancel := context.WithTimeout(context.Background(), w.opts.HandlerTimeout)
		defer cancel()
		if err := w.opts.OnEvent(runCtx, evt); err != nil {
			w.release(evt)
			w.reportError(runCtx, evt, err)
		}
	}(evt)
	return &Result{StatusCode: http.StatusOK, Event: evt, Handled: true}
}

func (w *Webhook) release(evt *Event) {
	if evt == nil || evt.DeliveryID == "" {
		return
	}
	if rel, ok := w.opts.DeliveryStore.(DeliveryReleaser); ok {
		if err := rel.Release(evt.DeliveryID); err != nil {
			w.log(context.Background(), slog.LevelWarn, "release delivery failed", "delivery", evt.DeliveryID, "error", err)
		}
	}
}

func (w *Webhook) reportError(ctx context.Context, evt *Event, err error) {
	w.log(ctx, slog.LevelError, "webhook handler failed", "event", evt.Event, "delivery", evt.DeliveryID, "error", err)
	if w.opts.OnError != nil {
		w.opts.OnError(ctx, evt, err)
	}
}

func (w *Webhook) log(ctx context.Context, level slog.Level, msg string, args ...any) {
	if w.opts.Logger == nil {
		return
	}
	w.opts.Logger.Log(ctx, level, msg, args...)
}

// ServeHTTP implements http.Handler. Mount it at your webhook path, for
// example http.Handle("/noapay/webhook", webhook).
func (w *Webhook) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		rw.Header().Set("Allow", http.MethodPost)
		http.Error(rw, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(rw, r.Body, w.opts.MaxBodyBytes))
	if err != nil {
		status := http.StatusBadRequest
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			status = http.StatusRequestEntityTooLarge
		}
		http.Error(rw, http.StatusText(status), status)
		return
	}
	result := w.Process(r.Context(), raw, r.Header)
	if result.StatusCode == http.StatusOK {
		rw.Header().Set("Content-Type", "text/plain; charset=utf-8")
		rw.WriteHeader(http.StatusOK)
		_, _ = rw.Write([]byte("ok"))
		return
	}
	http.Error(rw, http.StatusText(result.StatusCode), result.StatusCode)
}

// MaxBodyBytes returns the configured body limit.
func (w *Webhook) MaxBodyBytes() int64 { return w.opts.MaxBodyBytes }
