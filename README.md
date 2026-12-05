# Bundle-Kit — NoaPay Go SDK

Go SDK for the **NoaPay** card-to-card payment gateway — version `v1.0.0`.

| Part | Use case | Package |
|---|---|---|
| **v1** | Websites, shops, redirect buyer to NoaPay hosted checkout | `noapay/v1` |
| **v2** | Telegram bots & apps rendering the card/amount in their own UI and uploading receipts | `noapay/v2` |
| **core** | Config, errors, shared HTTP client, webhook verification | `noapay` |
| **gin** | Ready-to-use Gin webhook handler | `noapay/gin` |

> ⚠️ Server-side only. Never expose the API key or webhook secret to a browser, mobile app, or public repo.

---

## 📦 Install

```bash
go get github.com/DevParsi/bundle-kit/noapay@main
```

---

## ⚙️ Configuration

```bash
export NOAPAY_API_KEY="64-char hex key"
export NOAPAY_WEBHOOK_SECRET="webhook secret (use as-is, do NOT hex-decode)"
export NOAPAY_BASE_URL="https://noapay.org"   # optional
```

```go
import "github.com/DevParsi/bundle-kit/noapay"

cfg, err := noapay.FromEnv()
if err != nil {
    log.Fatal(err)
}
```

Or manually:

```go
cfg := &noapay.Config{
    BaseURL:       noapay.DefaultBaseURL,
    APIKey:        "your_api_key",
    WebhookSecret: "your_webhook_secret",
    HTTPTimeout:   20, // seconds, optional
}
```

---

## 🌐 Website — API v1

### 1) Create invoice and redirect

```go
import (
    "github.com/DevParsi/bundle-kit/noapay"
    "github.com/DevParsi/bundle-kit/noapay/v1"
)

cli := v1.New(cfg)

amount := 150000 // Toman (integer)
reuse := false
inv, err := cli.CreateInvoice(ctx, v1.CreateRequest{
    Amount:         &amount,
    PaymentChannel: "web",
    Metadata:       "order-1001",
    ReturnURL:      "https://shop.example.com/orders/1001",
    Reuse:          &reuse,
})
if err != nil {
    var apiErr *noapay.APIError
    if errors.As(err, &apiErr) {
        log.Printf("NoaPay error: %s (%d)", apiErr.Code, apiErr.StatusCode)
    }
    return
}

// Persist: inv.InvoiceToken, inv.TotalToman, inv.ExpiresAt
http.Redirect(w, r, inv.PaymentURL, http.StatusSeeOther) // 303
```

- Always send `PaymentChannel: "web"`.
- Amount in **Toman**, **integer**.
- Send `Reuse: false`.
- Show the buyer **`TotalToman`** (not `Amount`).

### 2) Receive webhooks

```go
import (
    "github.com/gin-gonic/gin"
    ginnoapay "github.com/DevParsi/bundle-kit/noapay/gin"
)

type deliveryDB struct{ /* *sql.DB */ }

func (d *deliveryDB) Seen(id string) (bool, error) {
    return d.insertIfNotExists(id) // atomic INSERT
}

r := gin.Default()
r.POST("/noapay/webhook", ginnoapay.WebhookHandler(ginnoapay.HandlerOptions{
    Secret:        cfg.WebhookSecret,
    DeliveryStore: &deliveryDB{},
    OnEvent: func(evt *noapay.Event) error {
        switch {
        case evt.IsPaid(): // invoice.confirmed | invoice.completed
            return markOrderPaidOnce(evt.MetadataString(), evt.TotalToman)
        case evt.Event == "order.receipt_sent":
            return markUnderReview(evt.MetadataString())
        case evt.Event == "invoice.rejected",
             evt.Event == "invoice.expired",
             evt.Event == "invoice.cancelled":
            return markOrderFailed(evt.MetadataString())
        }
        return nil
    },
}))
```

The handler: reads raw body → verifies signature (300 s window) → dedupes by `X-Starbot-Delivery` → replies 200 within 3 s.

### 3) Query status

```go
inv, err := cli.GetInvoice(ctx, invoiceToken)

switch {
case inv.IsPaid():        // confirmed or completed → paid
case inv.IsUnderReview(): // status == "paid" → under review, NOT paid
case inv.IsFailed():      // rejected or expired
default:                  // pending or opened
}
```

> 🚨 In v1, `status == "paid"` means "receipt uploaded, under review". Only `confirmed` and `completed` mean paid.

### 4) Health check

```go
me, err := cli.Me(ctx)
```

---

## 🤖 Telegram bot — API v2

### 1) Check capabilities

```go
import "github.com/DevParsi/bundle-kit/noapay/v2"

cli := v2.New(cfg)
caps, err := cli.Capabilities(ctx)
if err != nil || !caps.Enabled {
    log.Fatal("v2 is not enabled for this key")
}
```

### 2) Create invoice

```go
amount := 150000
uid := int64(123456789)

inv, reused, err := cli.CreateInvoice(ctx, v2.CreateRequest{
    UserTelegramID: &uid,
    AmountToman:    &amount,
    ExternalRef:    "order-1001",
    OnOpenInvoice:  "reject",
}, "order-1001") // Idempotency-Key

msg := fmt.Sprintf(
    "Card: %s\nHolder: %s\nAmount: %d Rial\nExpires: %s",
    inv.Card.Number, inv.Card.Holder,
    inv.Amount.TotalRial, inv.Validity.ExpiresAt,
)
```

### 3) Upload receipt

```go
f, _ := os.Open("receipt.jpg")
defer f.Close()

inv, err := cli.UploadReceipt(ctx, inv.ID, f, "receipt.jpg")
```

### 4) Cancel invoice

```go
inv, alreadyCancelled, err := cli.CancelInvoice(ctx, inv.ID)
```

### v2 status values

| Status | Meaning |
|---|---|
| `awaiting_payment` | waiting for the buyer |
| `under_review` | receipt uploaded, under review |
| `paid` | ✅ paid (in v2 this is actually paid) |
| `rejected` | receipt rejected |
| `partial_payment` | underpaid (`amount.remaining_toman`) |
| `expired` | timed out |
| `cancelled` | cancelled |

---

## 🔐 Manual webhook verification

```go
func myWebhook(w http.ResponseWriter, r *http.Request) {
    raw, _ := io.ReadAll(r.Body)
    sig := r.Header.Get("X-Starbot-Signature-V2")

    if err := noapay.VerifyWebhook(raw, sig, cfg.WebhookSecret, time.Now()); err != nil {
        http.Error(w, "unauthorized", http.StatusUnauthorized)
        return
    }

    var evt noapay.Event
    json.Unmarshal(raw, &evt)
    if evt.IsPaid() {
        markPaid(evt.MetadataString(), evt.TotalToman)
    }
    w.WriteHeader(http.StatusOK)
}
```

> ⚠️ Always verify against the raw body. In Gin use `c.GetRawData()`, not `ShouldBindJSON`.

---

## 🧯 Error handling

```go
var apiErr *noapay.APIError
if errors.As(err, &apiErr) {
    switch apiErr.Code {
    case "RATE_LIMIT_EXCEEDED":
        // retry after retry_after
    case "OPEN_INVOICE_EXISTS":
        // data.open_invoice
    case "NO_OWNER_CARDS", "OWNER_CARDS_PENDING":
        // own-card: card not approved
    default:
        log.Printf("NoaPay: %s (%d) %s", apiErr.Code, apiErr.StatusCode, apiErr.Message)
    }
}

if apiErr.IsRetryable() { // 429 or 5xx
    // retry with backoff
}
```

Branch on `Code` (stable), never `Message`.

---

## 💰 Money rules

- All amounts are **Toman**, **integer**.
- Responses: number (`150000`) or string (`"150000.00"`). The SDK uses `json.Number`.
- Compare in webhooks:

```go
stored, _ := strconv.ParseFloat(order.TotalToman, 64)
incoming, _ := strconv.ParseFloat(evt.TotalToman, 64)
if stored != incoming { /* ignore */ }
```

---

## 📁 Package layout

```
bundle-kit/
├── go.mod
└── noapay/
    ├── config.go
    ├── errors.go
    ├── client.go
    ├── webhook.go
    ├── webhook_test.go
    ├── v1/{types.go, client.go}
    ├── v2/{signing.go, types.go, client.go}
    └── gin/webhook.go
```

---

## ✅ Integration checklist

- [ ] `NOAPAY_API_KEY` and `NOAPAY_WEBHOOK_SECRET` in server env
- [ ] return host and webhook URL configured in NoaPay dashboard
- [ ] own-card: approved card + connected Telegram
- [ ] webhook URL is public `https://`
- [ ] use the returned `payment_url`
- [ ] show `TotalToman` to the buyer
- [ ] `confirmed`/`completed` = paid; v1 `paid` = under review
- [ ] persist `X-Starbot-Delivery` for idempotency
- [ ] webhook handler replies within 4 s
- [ ] reconcile cron for pending orders

---

## 📞 Support

- Telegram: [@Dev_Parsi](https://t.me/Dev_Parsi)
- Source: [github.com/DevParsi/bundle-kit/tree/main/noapay](https://github.com/DevParsi/bundle-kit/tree/main/noapay)
- NoaPay docs (Persian): [https://noapay.org/docs](https://noapay.org/docs)
