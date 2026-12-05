# Bundle-Kit — کیت توسعه NoaPay برای زبان Go

SDK رسمی و کامل برای اتصال به درگاه پرداخت کارت‌به‌کارت **NoaPay (نوآپی)** — نسخه `v1.0.0`.

این پکیج از هر دو نسخه API پشتیبانی می‌کند:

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
go get github.com/DevParsi/bundle-kit/noapay@main
```

---

## ⚙️ پیکربندی

مقادیر را از متغیرهای محیطی بخوانید:

```bash
export NOAPAY_API_KEY="کلید 64 کاراکتری hex"
export NOAPAY_WEBHOOK_SECRET="secret وب‌هوک (همان‌طور که هست، hex-decode نکنید)"
export NOAPAY_BASE_URL="https://noapay.org"   # اختیاری
```

```go
import "github.com/DevParsi/bundle-kit/noapay"

cfg, err := noapay.FromEnv()
if err != nil {
    log.Fatal(err)
}
```

اگر می‌خواهید مقادیر را دستی بدهید:

```go
cfg := &noapay.Config{
    BaseURL:       noapay.DefaultBaseURL,
    APIKey:        "your_api_key",
    WebhookSecret: "your_webhook_secret",
    HTTPTimeout:   20, // ثانیه (اختیاری)
}
```

---

## 🌐 استفاده در وب‌سایت — API v1

### ۱) ساخت فاکتور و ریدایرکت کاربر

```go
import (
    "github.com/DevParsi/bundle-kit/noapay"
    "github.com/DevParsi/bundle-kit/noapay/v1"
)

cli := v1.New(cfg)

amount := 150000 // تومان (عدد صحیح)
reuse := false
inv, err := cli.CreateInvoice(ctx, v1.CreateRequest{
    Amount:         &amount,
    PaymentChannel: "web",
    Metadata:       "order-1001",                    // شناسه سفارش شما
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

// ذخیره در دیتابیس سفارش شما:
// inv.InvoiceToken, inv.TotalToman, inv.ExpiresAt

// مهم: همیشه به payment_url که سرور برگردانده ریدایرکت کنید
http.Redirect(w, r, inv.PaymentURL, http.StatusSeeOther) // 303
```

**نکات مهم:**
- برای وب‌سایت همیشه `PaymentChannel: "web"` بفرستید.
- مبلغ را به **تومان** (نه ریال) و به‌صورت **عدد صحیح** بفرستید.
- `Reuse: false` بفرستید تا فاکتور منقضی‌شده دوباره احیا نشود.
- به کاربر همیشه **`TotalToman`** (نه `Amount`) را نشان دهید — ممکن است چند تومان بیشتر باشد.

### ۲) دریافت webhook

از هندلر آماده‌ی Gin استفاده کنید:

```go
import (
    "github.com/gin-gonic/gin"
    ginnoapay "github.com/DevParsi/bundle-kit/noapay/gin"
)

// DeliveryStore برای جلوگیری از پردازش تکراری
type deliveryDB struct{ /* *sql.DB یا *gorm.DB */ }

func (d *deliveryDB) Seen(id string) (bool, error) {
    // باید به‌صورت اتمی INSERT کند؛ اگر collision بود true برگرداند
    return d.insertIfNotExists(id)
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
        return nil // ping یا رویداد ناشناخته
    },
}))
```

هندلر به‌طور خودکار:
- بدنه‌ی خام را می‌خواند
- امضای `X-Starbot-Signature-V2` را با پنجره‌ی ۳۰۰ ثانیه بررسی می‌کند
- با `X-Starbot-Delivery` تکراری‌ها را رد می‌کند
- حداکثر ۳ ثانیه به `OnEvent` فرصت می‌دهد و سپس ۲۰۰ برمی‌گرداند

### ۳) بررسی وضعیت (return_url یا reconcile)

```go
inv, err := cli.GetInvoice(ctx, invoiceToken)
if err != nil { /* ... */ }

switch {
case inv.IsPaid():
    // confirmed یا completed → پرداخت شده
case inv.IsUnderReview():
    // status == "paid" → رسید ارسال شده، در حال بررسی (هنوز پرداخت نشده!)
case inv.IsFailed():
    // rejected یا expired
default:
    // pending یا opened
}
```

> 🚨 **قانون طلایی:** `status == "paid"` در v1 به معنای «رسید آپلود شده، در حال بررسی» است، نه پرداخت‌شده. فقط `confirmed` و `completed` یعنی پرداخت واقعی.

### ۴) بررسی سلامت کلید

```go
me, err := cli.Me(ctx)
// me.ApprovalStatus, me.WalletBalance, me.Stats
```

---

## 🤖 استفاده در ربات تلگرام — API v2

v2 برای وقتی است که خودتان کارت و مبلغ را در UI نشان می‌دهید و رسید را آپلود می‌کنید.

### ۱) بررسی قابلیت‌ها

```go
import "github.com/DevParsi/bundle-kit/noapay/v2"

cli := v2.New(cfg)

caps, err := cli.Capabilities(ctx)
if err != nil || !caps.Enabled {
    log.Fatal("v2 برای این کلید فعال نیست")
}
```

### ۲) ساخت فاکتور

```go
amount := 150000
uid := int64(123456789) // آیدی عددی تلگرام خریدار

inv, reused, err := cli.CreateInvoice(ctx, v2.CreateRequest{
    UserTelegramID: &uid,
    AmountToman:    &amount,
    ExternalRef:    "order-1001",
    OnOpenInvoice:  "reject",
}, "order-1001") // Idempotency-Key (تکرار امن)
```

سپس در UI تلگرام:

```go
// شماره کارت و مبلغ دقیق را به کاربر نشان دهید
msg := fmt.Sprintf(
    "کارت: %s\nبه نام: %s\nمبلغ: %d ریال\nانقضا: %s",
    inv.Card.Number,
    inv.Card.Holder,
    inv.Amount.TotalRial,
    inv.Validity.ExpiresAt,
)
```

### ۳) آپلود رسید

```go
f, _ := os.Open("receipt.jpg")
defer f.Close()

inv, err := cli.UploadReceipt(ctx, inv.ID, f, "receipt.jpg")
// status → "under_review"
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
| `paid` | ✅ پرداخت شده (در v2 این **واقعاً** پرداخت است) |
| `rejected` | رد شده |
| `partial_payment` | پرداخت ناقص (مبلغ باقی‌مانده در `amount.remaining_toman`) |
| `expired` | منقضی |
| `cancelled` | لغو شده |

---

## 🔐 تأیید دستی امضای webhook

اگر نمی‌خواهید از هندلر Gin استفاده کنید:

```go
import "github.com/DevParsi/bundle-kit/noapay"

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

> ⚠️ همیشه از **بدنه‌ی خام** استفاده کنید، نه از JSON دوباره‌سازی‌شده. اگر از Gin استفاده می‌کنید `c.GetRawData()` بزنید، نه `ShouldBindJSON`.

---

## 🧯 مدیریت خطاها

همه‌ی خطاهای API یک `*noapay.APIError` برمی‌گردانند:

```go
var apiErr *noapay.APIError
if errors.As(err, &apiErr) {
    switch apiErr.Code {
    case "RATE_LIMIT_EXCEEDED":
        // بعد از retry_after دوباره تلاش کنید
    case "OPEN_INVOICE_EXISTS":
        // data شامل open_invoice است
    case "NO_OWNER_CARDS", "OWNER_CARDS_PENDING":
        // در حالت own-card باید کارت اضافه/تأیید شود
    default:
        log.Printf("NoaPay: %s (%d) %s", apiErr.Code, apiErr.StatusCode, apiErr.Message)
    }
}

// retry فقط برای 429 و 5xx
if apiErr.IsRetryable() {
    // retry with backoff
}
```

همیشه روی `Code` (پایدار) تصمیم بگیرید، نه روی `Message` (ممکن است تغییر کند).

---

## 💰 نکات پولی

- همه‌ی مبالغ در **تومان** هستند و به‌صورت **عدد صحیح** ارسال می‌شوند.
- در پاسخ‌ها، مبالغ می‌توانند هم عدد (`150000`) باشند و هم رشته‌ی اعشاری (`"150000.00"`). پکیج از `json.Number` استفاده می‌کند تا هر دو را بپذیرد.
- برای مقایسه در webhook: `Number(evt.TotalToman) == Number(stored)`.

```go
stored, _ := strconv.ParseFloat(order.TotalToman, 64)
incoming, _ := strconv.ParseFloat(evt.TotalToman, 64)
if stored != incoming {
    // مبلغ ناهماهنگ → نادیده بگیرید
}
```

---

## 📁 ساختار پکیج

```
bundle-kit/
├── go.mod
└── noapay/
    ├── config.go          پیکربندی + FromEnv
    ├── errors.go          APIError + Envelope
    ├── client.go          HTTP client مشترک
    ├── webhook.go         تأیید امضا + Event
    ├── webhook_test.go    تست vector رسمی spec
    ├── v1/
    │   ├── types.go       CreateRequest, Invoice, MeResponse
    │   └── client.go      CreateInvoice, GetInvoice, Me
    ├── v2/
    │   ├── signing.go     canonical string + HMAC
    │   ├── types.go       CreateRequest, Invoice, Card, Capabilities
    │   └── client.go      Capabilities, CreateInvoice, GetInvoice,
    │                       UploadReceipt, CancelInvoice
    └── gin/
        └── webhook.go     WebhookHandler + DeliveryStore
```

---

## ✅ چک‌لیست ادغام

- [ ] `NOAPAY_API_KEY` و `NOAPAY_WEBHOOK_SECRET` را در env سرور قرار داده‌اید (نه در کد)
- [ ] در داشبورد NoaPay: **return host** و **webhook URL** تنظیم شده است
- [ ] اگر از حالت own-card استفاده می‌کنید: کارت تأیید‌شده + اتصال تلگرام
- [ ] URL وب‌هوک عمومی `https://` است (نه localhost، نه IP خصوصی)
- [ ] از `payment_url` برگشتی استفاده می‌کنید (نه ساخت دستی)
- [ ] به کاربر `TotalToman` را نشان می‌دهید (نه `Amount`)
- [ ] `invoice.confirmed`/`invoice.completed` = پرداخت‌شده؛ `status:"paid"` در v1 = در حال بررسی
- [ ] `X-Starbot-Delivery` را برای idempotency ذخیره می‌کنید
- [ ] هندلر وب‌هوک زیر ۴ ثانیه ۲۰۰ برمی‌گرداند
- [ ] یک cron reconcile برای سفارش‌های pending دارید

---

## 📞 پشتیبانی

- تلگرام: [@Dev_Parsi](https://t.me/Dev_Parsi)
- سورس: [github.com/DevParsi/bundle-kit/tree/main/noapay](https://github.com/DevParsi/bundle-kit/tree/main/noapay)
- مستندات NoaPay (فارسی): [https://noapay.org/docs](https://noapay.org/docs)
