# Api-Core — NoaPay Go SDK

SDK کامل برای اتصال به درگاه پرداخت کارت‌به‌کارت **NoaPay (نوآپی)** — نسخه `v1.0.0`.

| بخش | کاربرد | پکیج |
|---|---|---|
| **v1** | وب‌سایت‌ها، فروشگاه‌ها، ریدایرکت کاربر به صفحه‌ی پرداخت NoaPay | `noapay/v1` |
| **v2** | ربات‌های تلگرام و اپ‌هایی که خودشان کارت و مبلغ را نمایش می‌دهند و رسید را آپلود می‌کنند | `noapay/v2` |
| **core** | پیکربندی، خطاها، HTTP client مشترک، تأیید امضای webhook | `noapay` |
| **gin** | هندلر آماده‌ی Gin برای دریافت webhook | `noapay/gin` |

> ⚠️ این پکیج **فقط سمت سرور** قابل استفاده است. کلید API و secret وب‌هوک را هرگز در کد کلاینت (مرورگر، اپ موبایل، ریپو عمومی) قرار ندهید.

---

## 📦 نصب

```bash
go get github.com/DevParsi/Api-Core/noapay@NoaPay
```

---

## ⚙️ پیکربندی

```bash
export NOAPAY_API_KEY="کلید 64 کاراکتری hex"
export NOAPAY_WEBHOOK_SECRET="secret وب‌هوک (همان‌طور که هست، hex-decode نکنید)"
export NOAPAY_BASE_URL="https://noapay.org"   # اختیاری
```

```go
import "github.com/DevParsi/Api-Core/noapay"

cfg, err := noapay.FromEnv()
if err != nil {
    log.Fatal(err)
}
```

یا دستی:

```go
cfg := &noapay.Config{
    BaseURL:       noapay.DefaultBaseURL,
    APIKey:        "your_api_key",
    WebhookSecret: "your_webhook_secret",
    HTTPTimeout:   20, // ثانیه (اختیاری)
}
```

---

## 🌐 وب‌سایت — API v1

### ۱) ساخت فاکتور و ریدایرکت

```go
import (
    "github.com/DevParsi/Api-Core/noapay"
    "github.com/DevParsi/Api-Core/noapay/v1"
)

cli := v1.New(cfg)

amount := 150000 // تومان (عدد صحیح)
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

// ذخیره در دیتابیس: inv.InvoiceToken, inv.TotalToman, inv.ExpiresAt
http.Redirect(w, r, inv.PaymentURL, http.StatusSeeOther) // 303
```

- همیشه `PaymentChannel: "web"` بفرستید.
- مبلغ به **تومان** و **عدد صحیح**.
- `Reuse: false` تا فاکتور منقضی احیا نشود.
- به کاربر **`TotalToman`** نشان دهید (نه `Amount`).

### ۲) دریافت webhook

```go
import (
    "github.com/gin-gonic/gin"
    ginnoapay "github.com/DevParsi/Api-Core/noapay/gin"
)

type deliveryDB struct{ /* *sql.DB */ }

func (d *deliveryDB) Seen(id string) (bool, error) {
    return d.insertIfNotExists(id) // اتمیک INSERT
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

هندلر خودکار: بدنه خام → تأیید امضا (۳۰۰s) → dedupe با `X-Starbot-Delivery` → پاسخ ۲۰۰ تا ۳ ثانیه.

### ۳) بررسی وضعیت

```go
inv, err := cli.GetInvoice(ctx, invoiceToken)

switch {
case inv.IsPaid():        // confirmed یا completed → پرداخت شده
case inv.IsUnderReview(): // status == "paid" → در حال بررسی، هنوز پرداخت نشده
case inv.IsFailed():      // rejected یا expired
default:                  // pending یا opened
}
```

> 🚨 در v1 `status == "paid"` یعنی «رسید آپلود شده، در حال بررسی». فقط `confirmed` و `completed` یعنی پرداخت.

### ۴) بررسی سلامت

```go
me, err := cli.Me(ctx)
```

---

## 🤖 ربات تلگرام — API v2

### ۱) بررسی قابلیت‌ها

```go
import "github.com/DevParsi/Api-Core/noapay/v2"

cli := v2.New(cfg)
caps, err := cli.Capabilities(ctx)
if err != nil || !caps.Enabled {
    log.Fatal("v2 برای این کلید فعال نیست")
}
```

### ۲) ساخت فاکتور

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
    "کارت: %s\nبه نام: %s\nمبلغ: %d ریال\nانقضا: %s",
    inv.Card.Number, inv.Card.Holder,
    inv.Amount.TotalRial, inv.Validity.ExpiresAt,
)
```

### ۳) آپلود رسید

```go
f, _ := os.Open("receipt.jpg")
defer f.Close()

inv, err := cli.UploadReceipt(ctx, inv.ID, f, "receipt.jpg")
```

### ۴) لغو فاکتور

```go
inv, alreadyCancelled, err := cli.CancelInvoice(ctx, inv.ID)
```

### وضعیت‌های v2

| Status | معنی |
|---|---|
| `awaiting_payment` | در انتظار پرداخت |
| `under_review` | رسید ارسال شده، در حال بررسی |
| `paid` | ✅ پرداخت شده (در v2 واقعاً پرداخت است) |
| `rejected` | رد شده |
| `partial_payment` | پرداخت ناقص (`amount.remaining_toman`) |
| `expired` | منقضی |
| `cancelled` | لغو شده |

---

## 🔐 تأیید دستی webhook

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

> ⚠️ همیشه بدنه‌ی خام. در Gin از `c.GetRawData()` نه `ShouldBindJSON`.

---

## 🧯 خطاها

```go
var apiErr *noapay.APIError
if errors.As(err, &apiErr) {
    switch apiErr.Code {
    case "RATE_LIMIT_EXCEEDED":
        // retry after retry_after
    case "OPEN_INVOICE_EXISTS":
        // data.open_invoice
    case "NO_OWNER_CARDS", "OWNER_CARDS_PENDING":
        // own-card: کارت تأیید نشده
    default:
        log.Printf("NoaPay: %s (%d) %s", apiErr.Code, apiErr.StatusCode, apiErr.Message)
    }
}

if apiErr.IsRetryable() { // 429 یا 5xx
    // retry with backoff
}
```

همیشه روی `Code` تصمیم بگیرید نه `Message`.

---

## 💰 قوانین پولی

- همه مبالغ **تومان** و **عدد صحیح**.
- پاسخ‌ها: عدد (`150000`) یا رشته (`"150000.00"`). پکیج از `json.Number` استفاده می‌کند.
- مقایسه در webhook:

```go
stored, _ := strconv.ParseFloat(order.TotalToman, 64)
incoming, _ := strconv.ParseFloat(evt.TotalToman, 64)
if stored != incoming { /* نادیده بگیر */ }
```

---

## 📁 ساختار

```
noapay/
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

## ✅ چک‌لیست ادغام

- [ ] `NOAPAY_API_KEY` و `NOAPAY_WEBHOOK_SECRET` در env سرور
- [ ] return host و webhook URL در داشبورد NoaPay
- [ ] own-card: کارت تأیید‌شده + اتصال تلگرام
- [ ] webhook عمومی `https://`
- [ ] استفاده از `payment_url` برگشتی
- [ ] نمایش `TotalToman` به کاربر
- [ ] `confirmed`/`completed` = پرداخت؛ v1 `paid` = در حال بررسی
- [ ] ذخیره `X-Starbot-Delivery` برای idempotency
- [ ] پاسخ webhook زیر ۴ ثانیه
- [ ] cron reconcile برای pending

---

## 📞 پشتیبانی

- تلگرام: [@Dev_Parsi](https://t.me/Dev_Parsi)
- سورس: [github.com/DevParsi/Api-Core/tree/NoaPay/noapay](https://github.com/DevParsi/Api-Core/tree/NoaPay/noapay)
- مستندات NoaPay (فارسی): [https://noapay.org/docs](https://noapay.org/docs)
