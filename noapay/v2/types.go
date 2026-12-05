package v2

type CreateRequest struct {
	UserTelegramID *int64 `json:"user_telegram_id,omitempty"`
	AmountToman    *int   `json:"amount_toman,omitempty"`
	Quantity       *int   `json:"quantity,omitempty"`
	ExternalRef    string `json:"external_ref"`
	CustomerRef    string `json:"customer_ref,omitempty"`
	ReturnURL      string `json:"return_url,omitempty"`
	CallbackURL    string `json:"callback_url,omitempty"`
	Metadata       string `json:"metadata,omitempty"`
	CardSource     string `json:"card_source,omitempty"`
	OnOpenInvoice  string `json:"on_open_invoice,omitempty"`
	FeeOnUser      *bool  `json:"fee_on_user,omitempty"`
	SplitFee       *bool  `json:"split_fee,omitempty"`
}

type Amount struct {
	Currency            string `json:"currency"`
	BaseToman           int64  `json:"base_toman"`
	UniqueOffsetToman   int64  `json:"unique_offset_toman"`
	TotalToman          int64  `json:"total_toman"`
	TotalRial           int64  `json:"total_rial"`
	PaidToman           int64  `json:"paid_toman"`
	RemainingToman      *int64 `json:"remaining_toman"`
	RemainingRial       *int64 `json:"remaining_rial"`
	ExactAmountRequired bool   `json:"exact_amount_required"`
}

type Card struct {
	Source       string `json:"source"`
	Number       string `json:"number"`
	NumberMasked string `json:"number_masked"`
	Holder       string `json:"holder"`
	Bank         string `json:"bank"`
}

type Validity struct {
	ExpiresAt        string `json:"expires_at"`
	ExpiresInSeconds int    `json:"expires_in_seconds"`
}

type Invoice struct {
	ID            string   `json:"id"`
	ExternalRef   string   `json:"external_ref"`
	Status        string   `json:"status"`
	RawStatus     string   `json:"raw_status"`
	Amount        Amount   `json:"amount"`
	Card          *Card    `json:"card,omitempty"`
	Validity      Validity `json:"validity"`
	CanChangeCard bool     `json:"can_change_card"`
	Metadata      *string  `json:"metadata"`
	HostedURL     string   `json:"hosted_url"`
}

func (i *Invoice) IsPaid() bool { return i.Status == "paid" }

type Capabilities struct {
	Version         int      `json:"version"`
	Enabled         bool     `json:"enabled"`
	KeyLabel        string   `json:"key_label"`
	SigningRequired bool     `json:"signing_required"`
	CardSources     []string `json:"card_sources"`
	OwnCardAllowed  bool     `json:"own_card_allowed"`
	Limits          struct {
		RequestsPerMinute  int `json:"requests_per_minute"`
		CreatePerMinute    int `json:"create_per_minute"`
		ReceiptPerMinute   int `json:"receipt_per_minute"`
		MaxReceiptMB       int `json:"max_receipt_mb"`
		IdempotencyKeyMax  int `json:"idempotency_key_max_chars"`
		SignatureWindowSec int `json:"signature_window_seconds"`
	} `json:"limits"`
}
