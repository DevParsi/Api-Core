// Package v1 is the NoaPay hosted-checkout API: a website creates an invoice,
// redirects the buyer to NoaPay's payment page, and learns the result from
// signed webhooks or GET /api/v1/invoice/{token}.
//
// # The status trap
//
// In API v1 the status "paid" means "receipt uploaded, under review". It does
// NOT mean paid. Only "confirmed" and "completed" are paid. [Invoice.State]
// and [StateFromStatus] encode this rule; use them instead of comparing raw
// strings.
//
// # Website defaults
//
// Always send PaymentChannel "web" and Reuse false (see
// [WebsiteInvoiceRequest]), show the buyer TotalToman, and redirect to
// PaymentURL exactly as returned.
package v1

import (
	"net/url"
	"strconv"

	"github.com/DevParsi/bundle-kit/noapay/v2"
)

// Payment channels accepted by invoice/create.
const (
	ChannelWeb     = "web"
	ChannelBot     = "bot"
	ChannelMiniapp = "miniapp"
)

// on_open_invoice strategies (bot keys with user_telegram_id).
const (
	OnOpenInvoiceAllow          = "allow"
	OnOpenInvoiceReject         = "reject"
	OnOpenInvoiceReturnExisting = "return_existing"
	OnOpenInvoiceCancelPrevious = "cancel_previous"
)

// Invoice status values returned by API v1.
const (
	StatusPending   = "pending"
	StatusOpened    = "opened"
	StatusPaid      = "paid" // receipt uploaded, UNDER REVIEW — not paid
	StatusConfirmed = "confirmed"
	StatusCompleted = "completed"
	StatusRejected  = "rejected"
	StatusExpired   = "expired"
)

// Order status values returned by GET /api/v1/orders.
const (
	OrderStatusPending        = "pending"
	OrderStatusReceiptSent    = "receipt_sent"
	OrderStatusConfirmed      = "confirmed"
	OrderStatusCompleted      = "completed"
	OrderStatusRejected       = "rejected"
	OrderStatusPartialPayment = "partial_payment"
	OrderStatusBalanceIssue   = "balance_issue"
	OrderStatusUnassigned     = "unassigned"
)

// CreateRequest is the body of POST /api/v1/invoice/create.
//
// Send Amount or Quantity (bot keys); if both are sent they must agree. Amount
// is an integer number of Toman.
type CreateRequest struct {
	// Amount is the price in Toman (integer). Required for website keys.
	Amount *int64 `json:"amount,omitempty"`
	// Quantity is the number of units (bot keys only).
	Quantity *int `json:"quantity,omitempty"`
	// PaymentChannel is "web", "bot" or "miniapp". Websites must send "web".
	PaymentChannel string `json:"payment_channel,omitempty"`
	// ReturnURL is where the buyer is sent after a final result. It must be
	// https and its host must equal the key's allowed return host.
	ReturnURL string `json:"return_url,omitempty"`
	// CustomerRef is your buyer identifier (≤64 chars, website keys).
	CustomerRef string `json:"customer_ref,omitempty"`
	// Metadata is your order id (≤255 chars), echoed in webhooks and GET.
	Metadata string `json:"metadata,omitempty"`
	// CallbackURL overrides the key's webhook URL for this invoice.
	CallbackURL string `json:"callback_url,omitempty"`
	// UserTelegramID is the buyer's numeric Telegram id.
	UserTelegramID *int64 `json:"user_telegram_id,omitempty"`
	// Reuse revives an expired invoice with the same amount. Send false.
	Reuse *bool `json:"reuse,omitempty"`
	// OnOpenInvoice controls what happens when the buyer already has an open
	// invoice: allow (default), reject, return_existing, cancel_previous.
	OnOpenInvoice string `json:"on_open_invoice,omitempty"`
	// FeeOnUser and SplitFee are platform-fee switches. Omit unless required.
	FeeOnUser *bool `json:"fee_on_user,omitempty"`
	SplitFee  *bool `json:"split_fee,omitempty"`
}

// WebsiteInvoiceRequest builds a create request for a website: Payable
// channel "web", metadata set to the order id, an optional return URL and
// reuse disabled so an expired token can never come back.
func WebsiteInvoiceRequest(amountToman int64, orderID, returnURL string) CreateRequest {
	reuse := false
	return CreateRequest{
		Amount:         &amountToman,
		PaymentChannel: ChannelWeb,
		Metadata:       orderID,
		ReturnURL:      returnURL,
		Reuse:          &reuse,
	}
}

// Validate performs the local checks that avoid a guaranteed API error.
func (r CreateRequest) Validate() error {
	if r.Amount != nil && *r.Amount <= 0 {
		return &noapay.APIError{Code: noapay.CodeInvalidAmount, Message: "amount must be a positive integer number of Toman"}
	}
	if r.Amount == nil && r.Quantity == nil {
		return &noapay.APIError{Code: noapay.CodeInvalidAmount, Message: "amount or quantity is required"}
	}
	if r.Quantity != nil && *r.Quantity <= 0 {
		return &noapay.APIError{Code: noapay.CodeInvalidQuantity, Message: "quantity must be positive"}
	}
	switch r.PaymentChannel {
	case "", ChannelWeb, ChannelBot, ChannelMiniapp:
	default:
		return &noapay.APIError{Code: noapay.CodeInvalidPaymentChannel, Message: "payment_channel must be web, bot or miniapp"}
	}
	switch r.OnOpenInvoice {
	case "", OnOpenInvoiceAllow, OnOpenInvoiceReject, OnOpenInvoiceReturnExisting, OnOpenInvoiceCancelPrevious:
	default:
		return &noapay.APIError{Code: noapay.CodeInvalidOnOpenInvoice, Message: "invalid on_open_invoice value"}
	}
	if len(r.Metadata) > 255 {
		return &noapay.APIError{Code: noapay.CodeValidationError, Message: "metadata must be at most 255 characters"}
	}
	if len(r.CustomerRef) > 64 {
		return &noapay.APIError{Code: noapay.CodeValidationError, Message: "customer_ref must be at most 64 characters"}
	}
	if len(r.ReturnURL) > 500 {
		return &noapay.APIError{Code: noapay.CodeValidationError, Message: "return_url must be at most 500 characters"}
	}
	return nil
}

// Invoice is a v1 invoice, as returned by create and GET.
//
// Money fields are exact Toman values: the create response sends JSON numbers
// and GET sends decimal strings, and both decode into [noapay.Toman].
type Invoice struct {
	InvoiceToken string  `json:"invoice_token"`
	Status       string  `json:"status"`
	OrderCode    *string `json:"order_code"`
	Metadata     string  `json:"metadata,omitempty"`

	AmountToman       noapay.Toman `json:"amount_toman"`
	UniqueOffsetToman noapay.Toman `json:"unique_offset_toman,omitempty"`
	// TotalToman is what the buyer must pay. Show exactly this number.
	TotalToman noapay.Toman `json:"total_toman"`
	TotalRial  int64        `json:"total_rial"`
	TotalTRX   string       `json:"total_trx,omitempty"`
	TRXRate    string       `json:"trx_rate,omitempty"`
	FeeOnUser  bool         `json:"fee_on_user,omitempty"`
	SplitFee   bool         `json:"split_fee,omitempty"`

	Quantity   *int `json:"quantity,omitempty"`
	StarsCount *int `json:"stars_count,omitempty"`

	CardNumber string `json:"card_number,omitempty"`
	CardHolder string `json:"card_holder,omitempty"`

	PaymentURL        string `json:"payment_url"`
	MiniappURL        string `json:"miniapp_url,omitempty"`
	WebURL            string `json:"web_url,omitempty"`
	BotURL            string `json:"bot_url,omitempty"`
	PaymentChannel    string `json:"payment_channel,omitempty"`
	EstimatedDelivery string `json:"estimated_delivery,omitempty"`

	ExpiresAt string `json:"expires_at"`
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// IsPaid reports a verified payment: status confirmed or completed.
func (i *Invoice) IsPaid() bool {
	return i != nil && (i.Status == StatusConfirmed || i.Status == StatusCompleted)
}

// IsUnderReview reports an uploaded receipt awaiting review (v1 "paid").
func (i *Invoice) IsUnderReview() bool { return i != nil && i.Status == StatusPaid }

// IsFailed reports a rejected or expired/cancelled invoice.
func (i *Invoice) IsFailed() bool {
	return i != nil && (i.Status == StatusRejected || i.Status == StatusExpired)
}

// IsPending reports that the buyer has not completed the payment flow.
func (i *Invoice) IsPending() bool {
	return i != nil && (i.Status == StatusPending || i.Status == StatusOpened)
}

// State maps the raw v1 status onto the SDK's version-independent state.
func (i *Invoice) State() noapay.State {
	if i == nil {
		return noapay.StatePending
	}
	return StateFromStatus(i.Status)
}

// StateFromStatus maps a v1 invoice status to [noapay.State].
//
//	confirmed, completed      -> StatePaid
//	paid (receipt uploaded)   -> StateUnderReview
//	rejected, expired         -> StateFailed
//	pending, opened           -> StatePending
func StateFromStatus(status string) noapay.State {
	switch status {
	case StatusConfirmed, StatusCompleted:
		return noapay.StatePaid
	case StatusPaid:
		return noapay.StateUnderReview
	case StatusRejected, StatusExpired:
		return noapay.StateFailed
	default:
		return noapay.StatePending
	}
}

// Order is an invoice that has an uploaded receipt, from the orders API.
type Order struct {
	OrderCode       string       `json:"order_code"`
	Status          string       `json:"status"`
	TotalAmount     noapay.Toman `json:"total_amount"`
	TotalAmountRial int64        `json:"total_amount_rial"`
	TotalAmountTRX  string       `json:"total_amount_trx"`
	TRXRate         string       `json:"trx_rate"`
	RejectReason    *string      `json:"reject_reason"`
	CreatedAt       string       `json:"created_at"`
	UpdatedAt       string       `json:"updated_at"`
	InvoiceToken    string       `json:"invoice_token"`
	Metadata        string       `json:"metadata"`
	Quantity        *int         `json:"quantity"`
	StarsCount      *int         `json:"stars_count"`
	CallbackURL     string       `json:"callback_url,omitempty"`
}

// IsPaid reports a verified payment.
func (o *Order) IsPaid() bool {
	return o != nil && (o.Status == OrderStatusConfirmed || o.Status == OrderStatusCompleted)
}

// State maps the order status onto [noapay.State]. The internal review states
// (partial_payment, balance_issue, unassigned) are pending.
func (o *Order) State() noapay.State {
	if o == nil {
		return noapay.StatePending
	}
	switch o.Status {
	case OrderStatusConfirmed, OrderStatusCompleted:
		return noapay.StatePaid
	case OrderStatusReceiptSent:
		return noapay.StateUnderReview
	case OrderStatusRejected:
		return noapay.StateFailed
	default:
		return noapay.StatePending
	}
}

// Pagination describes an orders page.
type Pagination struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
	Pages int `json:"pages"`
}

// OrderList is the response of GET /api/v1/orders.
type OrderList struct {
	Orders     []Order    `json:"orders"`
	Pagination Pagination `json:"pagination"`
}

// OrdersParams filters the orders list. Empty Status means all.
type OrdersParams struct {
	Status string
	Page   int
	Limit  int
}

// Values renders the parameters as a query string.
func (p OrdersParams) Values() url.Values {
	q := url.Values{}
	switch p.Status {
	case OrderStatusPending, OrderStatusReceiptSent, OrderStatusConfirmed, OrderStatusCompleted, OrderStatusRejected:
		q.Set("status", p.Status)
	}
	if p.Page > 0 {
		q.Set("page", strconv.Itoa(p.Page))
	}
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	return q
}

// KeyStats is the counters block of GET /api/v1/me.
type KeyStats struct {
	TotalInvoices          int          `json:"total_invoices"`
	ConfirmedCount         int          `json:"confirmed_count"`
	RejectedCount          int          `json:"rejected_count"`
	BaseVolumeToman        noapay.Toman `json:"base_volume_toman"`
	TotalSettledToman      noapay.Toman `json:"total_settled_toman"`
	PendingSettlementToman noapay.Toman `json:"pending_settlement_toman"`
}

// Me is the response of GET /api/v1/me: key information and counters. Use it
// as a connectivity and configuration health check.
type Me struct {
	Label              string       `json:"label"`
	IsActive           bool         `json:"is_active"`
	ApprovalStatus     string       `json:"approval_status"`
	PaymentChannel     string       `json:"payment_channel"`
	FeeOnUser          bool         `json:"fee_on_user"`
	EffectiveFeeToman  noapay.Toman `json:"effective_fee_toman"`
	WalletBalanceToman noapay.Toman `json:"wallet_balance_toman"`
	Stats              KeyStats     `json:"stats"`
}
