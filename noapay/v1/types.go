package v1

import "encoding/json"

type CreateRequest struct {
	Amount         *int   `json:"amount,omitempty"`
	Quantity       *int   `json:"quantity,omitempty"`
	PaymentChannel string `json:"payment_channel,omitempty"`
	ReturnURL      string `json:"return_url,omitempty"`
	CustomerRef    string `json:"customer_ref,omitempty"`
	Metadata       string `json:"metadata,omitempty"`
	CallbackURL    string `json:"callback_url,omitempty"`
	UserTelegramID *int64 `json:"user_telegram_id,omitempty"`
	Reuse          *bool  `json:"reuse,omitempty"`
	OnOpenInvoice  string `json:"on_open_invoice,omitempty"`
	FeeOnUser      *bool  `json:"fee_on_user,omitempty"`
	SplitFee       *bool  `json:"split_fee,omitempty"`
}

type Invoice struct {
	InvoiceToken      string      `json:"invoice_token"`
	Status            string      `json:"status"`
	Metadata          string      `json:"metadata,omitempty"`
	OrderCode         *string     `json:"order_code,omitempty"`
	AmountToman       json.Number `json:"amount_toman,omitempty"`
	UniqueOffsetToman json.Number `json:"unique_offset_toman,omitempty"`
	TotalToman        json.Number `json:"total_toman"`
	TotalRial         json.Number `json:"total_rial"`
	TotalTRX          json.Number `json:"total_trx,omitempty"`
	TRXRate           json.Number `json:"trx_rate,omitempty"`
	CardNumber        string      `json:"card_number,omitempty"`
	CardHolder        string      `json:"card_holder,omitempty"`
	PaymentURL        string      `json:"payment_url"`
	MiniappURL        string      `json:"miniapp_url,omitempty"`
	WebURL            string      `json:"web_url,omitempty"`
	BotURL            string      `json:"bot_url,omitempty"`
	PaymentChannel    string      `json:"payment_channel,omitempty"`
	ExpiresAt         string      `json:"expires_at"`
	CreatedAt         string      `json:"created_at,omitempty"`
	UpdatedAt         string      `json:"updated_at,omitempty"`
}

func (i *Invoice) IsPaid() bool        { return i.Status == "confirmed" || i.Status == "completed" }
func (i *Invoice) IsFailed() bool      { return i.Status == "rejected" || i.Status == "expired" }
func (i *Invoice) IsUnderReview() bool { return i.Status == "paid" }

type MeResponse struct {
	Label          string      `json:"label"`
	IsActive       bool        `json:"is_active"`
	ApprovalStatus string      `json:"approval_status"`
	PaymentChannel string      `json:"payment_channel"`
	WalletBalance  json.Number `json:"wallet_balance_toman"`
	Stats          struct {
		TotalInvoices     int         `json:"total_invoices"`
		ConfirmedCount    int         `json:"confirmed_count"`
		RejectedCount     int         `json:"rejected_count"`
		BaseVolumeToman   json.Number `json:"base_volume_toman"`
		TotalSettledToman json.Number `json:"total_settled_toman"`
		PendingSettlement json.Number `json:"pending_settlement_toman"`
	} `json:"stats"`
}
