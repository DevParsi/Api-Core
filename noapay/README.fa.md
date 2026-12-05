# SDK گو (Go) برای NoaPay — نسخه ۲.۰.۰

یک SDK کامل و سمت‌سرور برای درگاه پرداخت **کارت‌به‌کارت نوآپی (NoaPay)**:
هر دو نسخه API، بررسی امضای وب‌هوک، کار با مبلغ تومان به‌صورت دقیق، امضای درخواست‌های v2،
Idempotency، تلاش مجدد خودکار و هندلر آمادهٔ وب‌هوک برای `net/http` و Gin.

| پکیج | کاربرد |
|---|---|
| `github.com/DevParsi/bundle-kit/noapay/v2` | تنظیمات، کلاینت HTTP، خطاها، مبلغ دقیق تومان، تأیید و پردازش وب‌هوک |
| `github.com/DevParsi/bundle-kit/noapay/v2/v1` | وب‌سایت و فروشگاه: پرداخت میزبانی‌شده، سفارش‌ها، همگام‌سازی دوره‌ای |
| `github.com/DevParsi/bundle-kit/noapay/v2/v2` | ربات تلگرام و اپ: درخواست امضاشده، نمایش کارت در UI خودتان، رسید، تغییر کارت، لغو |
| `github.com/DevParsi/bundle-kit/noapay/v2/gin` | هندلر وب‌هوک برای Gin |

> 🧩 **مسیر ماژول.** این یک ماژول تودرتوی Go است که مسیرش با `/v2` تمام می‌شود (نسخه‌بندی معنایی
> import در Go)، بنابراین تگ انتشار `noapay/v2.0.0` است و دستور نصب پایین درست کار می‌کند.
> در مسیر پکیج ربات، `/v2` آخر مربوط به **API گیت‌وی سفارشی** است، نه نسخهٔ ماژول؛ در صورت تمایل
> آن را alias کنید: `noapayv2 "github.com/DevParsi/bundle-kit/noapay/v2/v2"`.

> 🔐 **فقط سمت سرور.** کلید API و Secret وب‌هوک هرگز نباید در مرورگر، اپ موبایل، ریپوی عمومی یا
> باندل فرانت‌اند قرار بگیرد. آن‌ها را از محیط (Environment) بخوانید.

نیازمند Go 1.22 یا بالاتر. به‌جز آداپتور اختیاری Gin هیچ وابستگی خارجی ندارد.

---

## فهرست

1. [نصب](#نصب)
2. [تنظیمات](#تنظیمات)
3. [تنظیم یک‌بارهٔ پنل](#تنظیم-یکبارهٔ-پنل)
4. [جریان وب‌سایت — API v1](#جریان-وبسایت--api-v1)
5. [وب‌هوک](#وبهوک)
6. [ماشین حالت سفارش](#ماشین-حالت-سفارش)
7. [کار همگام‌سازی دوره‌ای (Reconcile)](#کار-همگامسازی-دورهای-reconcile)
8. [جریان ربات تلگرام — API v2](#جریان-ربات-تلگرام--api-v2)
9. [مبلغ: تومان دقیق](#مبلغ-تومان-دقیق)
10. [خطاها، محدودیت نرخ و تلاش مجدد](#خطاها-محدودیت-نرخ-و-تلاش-مجدد)
11. [چک‌لیست امنیتی](#چکلیست-امنیتی)
12. [نمونه‌های اجرایی](#نمونههای-اجرایی)
13. [تست](#تست)
14. [رفع اشکال](#رفع-اشکال)
15. [ساختار پکیج‌ها](#ساختار-پکیجها)

---

## نصب

```bash
# انتشار نسخهٔ ۲.۰.۰ — تگ در این مخزن noapay/v2.0.0 است
# (ماژول تودرتو در پوشهٔ noapay/ که مسیرش با /v2 تمام می‌شود).
go get github.com/DevParsi/bundle-kit/noapay/v2@v2.0.0

# آخرین کامیت شاخهٔ پیش‌فرض، مثلاً پیش از انتشار تگ
go get github.com/DevParsi/bundle-kit/noapay/v2@latest
```

نگه‌دارندهٔ مخزن تگ انتشار را با پیشوند ماژول می‌سازد:

```bash
git tag -a noapay/v2.0.0 -m "noapay v2.0.0"
git push origin noapay/v2.0.0
```

```go
import (
    "github.com/DevParsi/bundle-kit/noapay/v2"    // هسته: تنظیمات، مبلغ، وب‌هوک
    "github.com/DevParsi/bundle-kit/noapay/v2/v1" // پرداخت میزبانی‌شده (API v1)
    "github.com/DevParsi/bundle-kit/noapay/v2/v2" // گیت‌وی سفارشی (API v2)
)
```

---

## تنظیمات

```bash
export NOAPAY_API_KEY="کلید ۶۴ کاراکتری hex"
export NOAPAY_WEBHOOK_SECRET="Secret وب‌هوک، دقیقاً همان‌طور که نمایش داده شده — آن را hex-decode نکنید"
export NOAPAY_BASE_URL="https://noapay.org"   # اختیاری، همین مقدار پیش‌فرض است
```

```go
cfg, err := noapay.FromEnv()
if err != nil {
    log.Fatal(err) // NOAPAY_API_KEY تنظیم نشده است
}
```

یا به‌صورت دستی:

```go
cfg := noapay.DefaultConfig()
cfg.BaseURL = noapay.DefaultBaseURL
cfg.APIKey = os.Getenv("NOAPAY_API_KEY")
cfg.WebhookSecret = os.Getenv("NOAPAY_WEBHOOK_SECRET")
cfg.HTTPTimeout = 30 * time.Second // پیش‌فرض ۲۰ ثانیه برای هر تلاش
cfg.MaxRetries = 3                 // برای 429 و 5xxهای قابل تکرار؛ مقدار -1 تلاش مجدد را خاموش می‌کند

if err := cfg.Validate(); err != nil {
    log.Fatal(err)
}
```

SDK پیش از اولین درخواست، کلید، آدرس پایه و طول Secret را بررسی می‌کند.
اگر برنامه‌ای فقط وب‌هوک تأیید می‌کند و درخواستی به API نمی‌فرستد، نه کلید API لازم دارد و نه
کلاینت: کافی است `NOAPAY_WEBHOOK_SECRET` را بخوانید و به `noapay.NewWebhook` بدهید
(بخش [وب‌هوک](#وبهوک)).

بررسی سلامت کلید بعد از deploy:

```go
client, err := v1.New(cfg)
if err != nil { log.Fatal(err) }

me, err := client.Me(ctx)
if err != nil { log.Fatal(err) }
log.Printf("key %q active=%v approval=%s channel=%s", me.Label, me.IsActive, me.ApprovalStatus, me.PaymentChannel)
```

| فیلد `GET /api/v1/me` | معنی |
|---|---|
| `IsActive`، `ApprovalStatus` | کلید فعال و تأییدشده است |
| `PaymentChannel` | کانال پیش‌فرض کلید (اغلب `bot`؛ وب‌سایت باید خودش `web` بفرستد) |
| `WalletBalanceToman`، `EffectiveFeeToman` | کیف پول کارمزد و کارمزد مؤثر |
| `Stats` | تعداد فاکتورها، تأیید/رد و حجم تسویه |

---

## تنظیم یک‌بارهٔ پنل

در [noapay.org](https://noapay.org) → داشبورد → **API keys**:

1. **ساخت کلید.** کلید API و **Secret وب‌هوک** فقط **یک‌بار** نمایش داده می‌شوند؛ هر دو را در محیط
   سرور ذخیره کنید. اگر کلید نیاز به تأیید داشته باشد، تا تأیید نشدن پاسخ
   `403 API_KEY_PENDING_APPROVAL` است.
2. **Return host** (`allowed_return_host`): دقیقاً دامنهٔ سایت شما، مثلاً `shop.example.com`.
   `return_url` باید `https://` و با همین دامنه باشد، وگرنه `400 RETURN_HOST_NOT_ALLOWED`.
3. **Webhook URL** (همان `callback_url` پیش‌فرض کلید): آدرس عمومی `https://` مانند
   `https://shop.example.com/noapay/webhook`. آدرس `http://`، لوکال‌هاست یا IP خصوصی با
   `400 WEBHOOK_HTTPS_REQUIRED` رد می‌شود.
4. **حالت کارت شخصی (کلیدهای جدید وب‌سایت):** یک کارت دریافت اضافه کنید (نیازمند تأیید نوآپی) و
   حساب تلگرام خود را وصل کنید؛ در غیر این صورت ساخت فاکتور با `503 NO_OWNER_CARDS` /
   `503 OWNER_CARDS_PENDING` و بارگذاری رسید با `503 NO_OWNER` شکست می‌خورد.
   در **حالت کارت پلتفرم** کارت‌ها و بررسی‌کننده‌های نوآپی استفاده می‌شوند و کد شما تغییری نمی‌کند.
5. **v2 (گیت‌وی سفارشی):** از نوآپی بخواهید برای این کلید فعال شود. نتیجه را با `GET /api/v2` یا
   `client.Capabilities(ctx)` ببینید.
6. دکمهٔ **تست وب‌هوک** داشبورد را بزنید: یک رویداد `ping` امضاشده به آدرس شما می‌فرستد؛ هندلر `200`
   برمی‌گرداند و کار دیگری نمی‌کند.

**Sandbox وجود ندارد.** همهٔ فاکتورها واقعی‌اند؛ با مبلغ کم تست کنید.

---

## جریان وب‌سایت — API v1

```
سرور شما ──POST /api/v1/invoice/create──► NoaPay   (ذخیرهٔ invoice_token و total_toman)
خریدار   ◄──ریدایرکت 303 به data.payment_url──────   (کارت، مبلغ دقیق، تایمر ۶۰ دقیقه)
NoaPay   ──order.receipt_sent──────────────►         رسید بارگذاری شد، در حال بررسی
NoaPay   ──invoice.confirmed / completed───►         پرداخت شد → یک‌بار سفارش را تکمیل کنید
NoaPay   ──invoice.rejected / expired / cancelled──►  پرداخت نشده
خریدار   ──► return_url                              دلیل پرداخت نیست: DB یا GET وضعیت
```

### ۱) ساخت فاکتور

```go
client, err := v1.New(cfg)
if err != nil { log.Fatal(err) }

inv, err := client.CreateWebsiteInvoice(
    r.Context(),
    150000,                                   // تومان، عدد صحیح
    "order-1001",                             // metadata: شناسهٔ سفارش شما
    "https://shop.example.com/orders/1001",   // return_url روی دامنهٔ بازگشت
)
if err != nil {
    // بر اساس error_code پایدار تصمیم بگیرید (پایین‌تر)
    return
}

// invoice_token، total_toman و expires_at را همراه سفارش ذخیره کنید.
orders.Save(order{
    ID:    "order-1001",
    Token: inv.InvoiceToken,
    Total: inv.TotalToman,          // مبلغ دقیق قابل پرداخت، نه مبلغی که فرستادید
    State: "pending",
})

http.Redirect(w, r, inv.PaymentURL, http.StatusSeeOther) // 303، همیشه همین URL برگشتی
```

`CreateWebsiteInvoice` خودش `payment_channel: "web"` و `reuse: false` می‌فرستد.
برای کنترل کامل از `CreateInvoice` با `v1.CreateRequest` استفاده کنید:

```go
reuse := false
inv, err := client.CreateInvoice(ctx, v1.CreateRequest{
    Amount:         ptr(int64(150000)),
    PaymentChannel: v1.ChannelWeb,
    Metadata:       "order-1001",
    ReturnURL:      "https://shop.example.com/orders/1001",
    CustomerRef:    "user-42",     // حداکثر ۶۴ کاراکتر، اختیاری
    Reuse:          &reuse,        // توکن منقضی به‌طور تصادفی زنده نشود
    CallbackURL:    "",            // آدرس وب‌هوک مخصوص همین فاکتور، اختیاری
})
```

> **`TotalToman` را نمایش دهید**، نه مبلغی که فرستادید. خریدار مبلغی را می‌پردازد که ممکن است شامل
> یک «آفست یکتا برای تطبیق خودکار» و در صورت فعال بودن، کارمزد خریدار باشد. SDK این مقدار را از
> عدد JSON (در create) یا رشتهٔ اعشاری (`"150007.00"` در GET و وب‌هوک) به `noapay.Toman` دقیق تبدیل می‌کند.

### ۲) صفحهٔ بازگشت

NoaPay هیچ پارامتر اضافه‌ای به `return_url` اضافه نمی‌کند. بازگشت خریدار **دلیل پرداخت نیست**:
سفارش را از دیتابیس بخوانید و اگر هنوز در انتظار است از API بپرسید.

```go
func orderPage(w http.ResponseWriter, r *http.Request) {
    order := orders.ByID(r.PathValue("id"))
    if order == nil { http.NotFound(w, r); return }

    if !order.State.IsFinal() {
        state, _, err := client.GetState(r.Context(), order.Token)
        if err == nil {
            order.State = state
            orders.Save(order)
        }
    }
    render(w, order) // paid / under_review / pending / failed
}
```

### ۳) پرس‌وجو و همگام‌سازی

```go
inv, err := client.GetInvoice(ctx, token)        // فاکتور خام با همهٔ فیلدها
state, inv, err := client.GetState(ctx, token)   // noapay.State + فاکتور

list, err := client.ListOrders(ctx, v1.OrdersParams{
    Status: v1.OrderStatusConfirmed, // ""، pending، receipt_sent، confirmed، completed، rejected
    Page:   1,
    Limit:  50, // بین ۱ تا ۱۰۰
})
order, err := client.GetOrder(ctx, "ORD-20261031-85F3")
```

| وضعیت فاکتور v1 | معنی | سفارش شما |
|---|---|---|
| `pending` | ساخته شده، خریدار پرداخت نکرده | در انتظار |
| `opened` | در ربات تلگرام باز شده | در انتظار |
| `paid` | **رسید بارگذاری شده و در حال بررسی است — پرداخت نشده** | در حال بررسی |
| `confirmed` | پرداخت تأیید شد | **پرداخت‌شده** |
| `completed` | تأیید و بسته شد | **پرداخت‌شده** |
| `rejected` | رسید رد شد | ناموفق |
| `expired` | زمان تمام شد یا لغو شد | ناموفق / لغوشده |

`noapay.State` هر دو نسخه API را یکسان می‌کند: `StatePending`، `StateUnderReview`، `StatePaid`،
`StateFailed`، `StateCancelled`. متدهای `Invoice.IsPaid()`، `IsUnderReview()`، `IsPending()`،
`IsFailed()` و `Invoice.State()` این قاعده را کد می‌کنند تا `"paid"` هرگز اشتباهی پرداخت‌شده حساب نشود.

---

## وب‌هوک

NoaPay یک `POST <callback_url>` با بدنهٔ JSON و این هدرها می‌فرستد:

| هدر | کاربرد |
|---|---|
| `X-Starbot-Signature-V2` | `t=<unix>,v1=<hex HMAC-SHA256>` روی رشتهٔ `"<t>.<بدنهٔ خام>"` — **همین را تأیید کنید** |
| `X-Starbot-Delivery` | UUID تحویل، در همهٔ تلاش‌های مجدد یکسان — کلید حذف تکراری |
| `X-Starbot-Timestamp` | همان `<t>` |
| `X-Starbot-Event` | نام رویداد |
| `X-Starbot-Signature` | نسخهٔ قدیمی HMAC بدنه، بدون timestamp |

### رویدادها

| رویداد | وضعیت بدنه | اقدام |
|---|---|---|
| `order.receipt_sent` | `receipt_sent` | در حال بررسی (پرداخت نشده) |
| `invoice.confirmed` | `confirmed` | **پرداخت‌شده؛ یک‌بار تکمیل سفارش** |
| `invoice.completed` | `completed` | **اگر قبلاً نشده، پرداخت‌شده** |
| `invoice.rejected` | `rejected` | ناموفق |
| `invoice.expired` | `expired` | منقضی (ممکن است لغو توسط ادمین باشد) |
| `invoice.cancelled` | `expired` | لغوشده |
| `order.partial_payment` | `partial_payment` | فقط v2: در انتظار بمان؛ `RemainingToman` باقی است |
| `ping` | `test` | تست داشبورد: پاسخ ۲۰۰ |

قواعد تحویل: هر پاسخ `2xx` در کمتر از **۴ ثانیه**؛ حداکثر ۳ تلاش (حالا، +۲ ثانیه، +۶ ثانیه)؛
ریدایرکت، وضعیت غیر 2xx یا تایم‌اوت شکست محسوب می‌شود. کار سنگین را بعد از پاسخ یا در صف انجام
دهید. بعد از ۳ شکست نوآپی رها می‌کند — کار Reconcile برای همین است.

### هندلر آماده

```go
store := noapay.NewMemoryDeliveryStore(24 * time.Hour) // در production از دیتابیس استفاده کنید

hook, err := noapay.NewWebhook(noapay.WebhookOptions{
    Secret:        cfg.WebhookSecret,
    DeliveryStore: store,
    // پیش‌فرض: تأیید امضا، حذف تکراری، پاسخ فوری 200 و سپس اجرای OnEvent.
    OnEvent: func(ctx context.Context, evt *noapay.Event) error {
        order := orders.ByToken(evt.InvoiceTokenString())
        if order == nil {
            return fmt.Errorf("unknown invoice %s", evt.InvoiceTokenString())
        }
        // مبلغ رویداد باید با مبلغ ذخیره‌شده در زمان ساخت برابر باشد.
        if !evt.TotalToman.Equal(order.Total) {
            return fmt.Errorf("amount mismatch: stored %s, event %s", order.Total, evt.TotalToman)
        }
        switch {
        case evt.IsPaid():
            return orders.MarkPaidOnce(order.ID) // idempotent
        case evt.IsReceiptSent():
            return orders.MarkUnderReview(order.ID)
        case evt.IsCancelled():
            return orders.MarkCancelled(order.ID)
        case evt.IsFailed():
            return orders.MarkFailed(order.ID)
        }
        return nil
    },
    OnError: func(ctx context.Context, evt *noapay.Event, err error) {
        log.Printf("webhook %s failed: %v", evt.Event, err)
    },
    Logger: slog.Default(),
})
if err != nil { log.Fatal(err) }

http.Handle("/noapay/webhook", hook) // ServeHTTP، فقط POST
```

| گزینه | پیش‌فرض | اثر |
|---|---|---|
| `Secret` | الزامی | Secret وب‌هوک، بدون تغییر |
| `DeliveryStore` | ندارد | حذف تحویل تکراری؛ `Claim(id)` باید اتمیک باشد |
| `OnEvent` | ندارد | پردازش رویداد تأییدشده |
| `OnError` | ندارد | خطای پردازش |
| `Logger` | ندارد | لاگ تشخیصی |
| `MaxBodyBytes` | ۱ مگابایت | بدنهٔ بزرگ‌تر: `413` |
| `SyncEvents` | `false` | `false`: اول ۲۰۰، بعد پردازش در پس‌زمینه (حفظ مهلت ۴ ثانیه)؛ `true`: قبل از پاسخ و `500` در صورت خطا |
| `AllowLegacySignature` | `false` | پذیرش `X-Starbot-Signature` هم |
| `HandlerTimeout` | ۳ ثانیه | سقف زمان `OnEvent` |
| `Now` | `time.Now` | ساعت قابل تزریق برای تست |

`Process(ctx, raw, headers)` یک `*noapay.Result` برمی‌گرداند (`StatusCode`، `Event`، `Duplicate`،
`Handled`، `Err`) تا همین منطق را در فریم‌ورک دیگری هم استفاده کنید.

### حذف تحویل تکراری در SQL (production)

```sql
CREATE TABLE noapay_deliveries (
    id         text PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now()
);
```

```go
type pgDeliveryStore struct{ db *sql.DB }

func (s *pgDeliveryStore) Claim(id string) (bool, error) {
    res, err := s.db.Exec(`INSERT INTO noapay_deliveries(id) VALUES ($1) ON CONFLICT DO NOTHING`, id)
    if err != nil { return false, err }
    n, _ := res.RowsAffected()
    return n == 1, nil
}

// اختیاری: تلاش مجدد نوآپی بتواند هندلر شکست‌خورده را دوباره اجرا کند.
func (s *pgDeliveryStore) Release(id string) error {
    _, err := s.db.Exec(`DELETE FROM noapay_deliveries WHERE id = $1`, id)
    return err
}
```

هر دو رویداد `invoice.confirmed` و `invoice.completed` ممکن است برسند: «پرداخت‌شده» را برای سفارشِ
پرداخت‌شده بی‌اثر کنید و تکمیل سفارش را فقط یک‌بار انجام دهید.

### تأیید دستی امضا

```go
raw, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20)) // بایت‌های دقیق دریافتی

if err := noapay.VerifySignature(raw, r.Header.Get("X-Starbot-Signature-V2"),
    cfg.WebhookSecret, time.Now()); err != nil {
    http.Error(w, "unauthorized", http.StatusUnauthorized) // 401
    return
}
evt, err := noapay.ParseEvent(raw)
```

هرگز روی خروجی `json.Marshal` یا `json_encode` امضا را بررسی نکنید: فریم‌ورک‌ها ترتیب کلیدها و
فاصله‌ها را تغییر می‌دهند و HMAC شکست می‌خورد. Secret را hex-decode نکنید و از کلید API به‌عنوان
کلید HMAC استفاده نکنید. اختلاف مجاز ساعت ۳۰۰ ثانیه است و خطاهای `ErrStaleTimestamp`،
`ErrSignatureMismatch`، `ErrMalformedSignature` و `ErrMissingSecret` قابل تفکیک‌اند.

### Gin

```go
r.POST("/noapay/webhook", ginnoapay.WebhookHandler(ginnoapay.HandlerOptions{
    Secret:        cfg.WebhookSecret,
    DeliveryStore: store,
    OnEvent:       onEvent,
}))
// یا بدون helper پنیک‌کننده:
handler, err := ginnoapay.NewHandler(opts)
```

---

## ماشین حالت سفارش

```
pending ──receipt_sent──► under_review ──confirmed/completed──► paid   (فقط یک‌بار تکمیل)
   │                          │
   └────────rejected/expired──┴──────────────────────────────► failed
   └────────cancelled─────────────────────────────────────────► cancelled
```

قواعدی که SDK برایتان تضمین می‌کند:

* فقط `confirmed`/`completed` سفارش را پرداخت‌شده می‌کند؛ `"paid"` در v1 یعنی «در حال بررسی».
* `return_url` هرگز دلیل پرداخت نیست.
* مبلغ رویداد تأییدشده باید با مبلغ ذخیره‌شده برابر باشد.
* پرداخت‌شده کردن دوباره بی‌اثر است؛ تکمیل سفارش یک‌بار انجام می‌شود.
* حرکت فقط رو به جلوست: رویداد تکراری یا کهنه، سفارش پرداخت‌شده را به عقب برنمی‌گرداند.

---

## کار همگام‌سازی دوره‌ای (Reconcile)

هر ۱۰ دقیقه برای سفارش‌های در انتظار اجرا کنید:

```go
for _, update := range client.Reconcile(ctx, orders.Pending()) {
    if update.Err != nil {
        // ErrAmountMismatch یک هشدار جدی است: آن سفارش را هرگز پرداخت‌شده نکنید.
        log.Printf("%s: %v", update.OrderID, update.Err)
        continue
    }
    if update.Changed { orders.SetState(update.OrderID, update.State) }
    if update.Paid    { orders.FulfilOnce(update.OrderID) }
}
```

`Reconcile` حالت‌های نهایی را رد می‌کند، هر فاکتور را با `GET /api/v1/invoice/{token}` می‌گیرد،
مبلغ را مقایسه می‌کند (فاکتور زنده‌شده یا reuse‌شده هرگز نمی‌تواند سفارش دیگری را پرداخت کند) و
`Paid`، `Changed`، `AmountMismatch` و `Err` را گزارش می‌دهد. برای ماندن در محدودیت ۱۰۰ درخواست در
دقیقه، ترتیبی اجرا می‌شود.

---

## جریان ربات تلگرام — API v2

از v2 استفاده کنید وقتی **ربات شما کارت و مبلغ را خودش نمایش می‌دهد** و رسید را خودش بارگذاری
می‌کند. همهٔ درخواست‌ها با Secret وب‌هوک همان کلید امضا می‌شوند؛ SDK همیشه امضا می‌کند چون امضا همیشه
پذیرفته می‌شود.

```go
bot, err := v2.New(cfg)
if err != nil { log.Fatal(err) }

caps, err := bot.Capabilities(ctx)
if err != nil { log.Fatal(err) }
if !caps.Enabled {
    log.Fatal("گیت‌وی سفارشی (v2) برای این کلید فعال نیست")
}
```

### ساخت فاکتور (Idempotent)

```go
tgID   := int64(123456789) // شناسهٔ عددی تلگرام خریدار
amount := int64(150000)

created, err := bot.CreateInvoice(ctx, v2.CreateRequest{
    UserTelegramID: &tgID,
    AmountToman:    &amount,
    ExternalRef:    "order-1001",           // شناسهٔ سفارش شما، ۱ تا ۶۴ کاراکتر از [A-Za-z0-9_.:/-]
    OnOpenInvoice:  v2.OnOpenInvoiceReject, // پیش‌فرض v2؛ return_existing / cancel_previous / allow
    Metadata:       "subscription",
}, "order-1001") // Idempotency-Key: تلاش مجدد همان فاکتور را برمی‌گرداند
if err != nil { return err }

inv := created.Invoice
fmt.Printf("کارت: %s\nبه نام: %s\nمبلغ: %s تومان (%d ریال)\nمهلت: %d ثانیه\n",
    inv.Card.Number, inv.Card.Holder, inv.Amount.TotalToman, inv.Amount.TotalRial,
    inv.Validity.ExpiresInSeconds)
```

همان Idempotency-Key با بدنهٔ متفاوت `409 IDEMPOTENCY_CONFLICT` می‌دهد؛ پس کلید را از سفارش بسازید،
نه از زمان فعلی.

| وضعیت v2 | معنی | حالت |
|---|---|---|
| `awaiting_payment` | در انتظار خریدار | در انتظار |
| `under_review` | رسید بارگذاری شده | در حال بررسی |
| `paid` | **پرداخت‌شده** (در v2 واقعاً پرداخت‌شده است) | پرداخت‌شده |
| `partial_payment` | کم‌پرداخت؛ `RemainingToman` باقی است | در حال بررسی و هنوز باز |
| `rejected` | رسید رد شد | ناموفق |
| `expired` | منقضی شد | ناموفق |
| `cancelled` | لغو شد | لغوشده |

### بارگذاری رسید

```go
f, _ := os.Open("receipt.jpg")
defer f.Close()
res, err := bot.UploadReceipt(ctx, inv.ID, f, "receipt.jpg") // multipart، حداکثر ۱۰ مگابایت
// res.Receipt == "submitted" (یا "remaining" برای تکمیل پرداخت ناقص)

// نسخه‌های حافظه‌ای و JSON:
res, err = bot.UploadReceiptBytes(ctx, inv.ID, jpegBytes, "receipt.jpg")
res, err = bot.UploadReceiptBase64(ctx, inv.ID, jpegBytes) // بدنهٔ JSON حداکثر ۱ مگابایت
```

امضای multipart روی **بدنهٔ خالی** (`sha256("")`) است، دقیقاً همان‌طور که API می‌خواهد؛ SDK این کار را
خودش انجام می‌دهد.

### وضعیت، فهرست، تغییر کارت، لغو

```go
inv, err := bot.GetInvoice(ctx, id)
state, inv, err := bot.GetState(ctx, id)

list, err := bot.ListInvoices(ctx, v2.ListParams{
    UserTelegramID: &tgID, // یا ExternalRef، یا CustomerRef برای کلید وب‌سایت
    Open:           true,
    Limit:          10,
})

if inv.CanChangeCard && inv.CardChangeRetryAfter == 0 {
    inv, err = bot.ChangeCard(ctx, inv.ID)
}

res, err := bot.CancelInvoice(ctx, inv.ID) // بعد از رسید: INVOICE_NOT_CANCELLABLE
_ = res.AlreadyCancelled
```

### امضای درخواست v2 چگونه است

```
canonical = timestamp + "\n" + nonce + "\n" + METHOD + "\n" + path_with_query + "\n" + sha256hex(body)
headers   = X-Starbot-Timestamp، X-Starbot-Nonce، X-Starbot-Request-Signature: v1=<hex HMAC-SHA256(secret, canonical)>
```

`path_with_query` شامل `/api/v2` و query دقیقاً همان‌طور که فرستاده شده است. برای GET، POST بدون بدنه
و آپلود **multipart**، هش بدنه همان هش رشتهٔ خالی است. timestamp تنها ±۳۰۰ ثانیه معتبر است و nonce
هرگز نباید تکرار شود.

تأیید امضای یک درخواست دریافتی (برای تست یا پروکسی):

```go
err := v2.VerifyRequestSignature(secret, r.Method, r.URL.RequestURI(), signedBody, r.Header, time.Now())
// signedBody = بایت‌های بدنه؛ برای multipart مقدار nil
```

همان Secret وب‌هوک برای وب‌هوک و برای امضای v2 استفاده می‌شود.

---

## مبلغ: تومان دقیق

نوآپی تومان را در create به‌صورت عدد JSON و در GET/وب‌هوک به‌صورت رشتهٔ اعشاری برمی‌گرداند.
`noapay.Toman` هر دو را به یک مقدار دقیق با نقطهٔ ثابت (میلیونیم تومان) تبدیل می‌کند؛ نه خطای
گرد کردن اعشاری و نه مقایسهٔ رشته‌ای:

```go
stored, err := noapay.ParseToman(order.TotalToman) // "150007.00"
if err != nil || !evt.TotalToman.Equal(stored) {
    return nil // هرگز تکمیل نکن
}

inv.TotalToman.Whole()     // 150007
inv.TotalToman.String()    // "150007"
inv.TotalToman.Rial()      // 1500070 (۱ تومان = ۱۰ ریال)
inv.TotalToman.Float64()   // فقط برای نمایش
```

مبلغی که **می‌فرستید** همچنان عدد صحیح است: `v1.CreateRequest.Amount`،
`v2.CreateRequest.AmountToman` و `Amount`/`TotalRial` همگی عدد صحیح تومان/ریال‌اند.

---

## خطاها، محدودیت نرخ و تلاش مجدد

```go
inv, err := client.CreateWebsiteInvoice(ctx, amount, "order-1", returnURL)
if err != nil {
    var apiErr *noapay.APIError
    if errors.As(err, &apiErr) {
        switch apiErr.Code {
        case noapay.CodeReturnHostNotAllowed:
            // دامنهٔ return_url با دامنهٔ بازگشت کلید یکی نیست
        case noapay.CodeNoOwnerCards, noapay.CodeOwnerCardsPending:
            // حالت کارت شخصی: کارت را در داشبورد اضافه/تأیید کنید
        case noapay.CodeRateLimitExceeded:
            // بعد از apiErr.RetryAfter دوباره تلاش کنید
        case noapay.CodeOpenInvoiceExists:
            // apiErr.Data شامل data.open_invoice است
        }
        log.Printf("NoaPay %d %s: %s (request %s)", apiErr.StatusCode, apiErr.Code, apiErr.Message, apiErr.RequestID)
    }
}
```

همچنین `errors.Is(err, noapay.CodeError(noapay.CodeInvoiceNotFound))`، `noapay.IsCode(err, …)`،
`noapay.ErrorCode(err)`، `noapay.AsAPIError(err)`، `apiErr.IsNotFound()` و `noapay.IsRetryable(err)`
در دسترس‌اند. همیشه بر اساس `Code` تصمیم بگیرید، نه `Message`.

| `error_code` | HTTP | اقدام |
|---|---|---|
| `INVALID_API_KEY`، `API_KEY_DISABLED` | 401 | کلید را درست/جایگزین کنید |
| `API_KEY_PENDING_APPROVAL`، `API_KEY_REJECTED`، `API_BLOCKED` | 403 | انتظار / کلید جدید / پشتیبانی |
| `VALIDATION_ERROR` | 400 | ورودی نام‌برده در `error` را اصلاح کنید |
| `INVALID_AMOUNT`، `INVALID_QUANTITY` | 400 | خارج از بازه یا مضرب واحد نیست |
| `INVALID_PAYMENT_CHANNEL`، `INVALID_ON_OPEN_INVOICE` | 400 | مقدار enum نامعتبر |
| `RETURN_HOST_NOT_ALLOWED` | 400 | دامنهٔ بازگشت را تنظیم یا `return_url` را اصلاح کنید |
| `WEBHOOK_HTTPS_REQUIRED`، `INVALID_CALLBACK` | 400 | آدرس وب‌هوک عمومی `https://` |
| `INVALID_JSON` | 400 | بدنه JSON نیست |
| `FEE_WALLET_INSUFFICIENT` | 402 | کیف پول کارمزد را شارژ کنید |
| `WEB_CLOSED` | 403 | سایت موقتاً بسته است |
| `INVOICE_NOT_FOUND`، `ORDER_NOT_FOUND` | 404 | توکن اشتباه یا کلید دیگر |
| `OPEN_INVOICE_EXISTS` | 409 | خریدار فاکتور باز دارد |
| `DAILY_LIMIT_EXCEEDED`، `USER_PURCHASE_LIMIT_EXCEEDED`، `BOT_DAILY_LIMIT_EXCEEDED` | 429 | به خریدار بگویید فردا تلاش کند |
| `RATE_LIMIT_EXCEEDED` | 429 | به اندازهٔ `RetryAfter` صبر کنید |
| `NO_CARDS_AVAILABLE` | 503 | کارت دریافت موجود نیست |
| `NO_OWNER_CARDS`، `OWNER_CARDS_PENDING` | 503 | حالت کارت شخصی: کارت اضافه/تأیید کنید |
| `NO_OWNER` | 503 | تلگرام خود را در داشبورد وصل کنید |
| `BOT_OFFLINE` | 503 | خارج از ساعات کاری |
| `AMOUNT_BUSY`، `CANCEL_PREVIOUS_FAILED` | 503 | چند ثانیه بعد دوباره تلاش کنید |
| `SERVER_ERROR` | 500 | با backoff دوباره تلاش کنید |

کدهای اضافهٔ v2: `PLATFORM_CARD_NOT_ALLOWED`، `CUSTOM_GATEWAY_DISABLED`، `INVALID_CARD_SOURCE`،
`OWN_CARD_NOT_ALLOWED`، `INVALID_IDEMPOTENCY_KEY`، `IDEMPOTENCY_CONFLICT`، `INVALID_INVOICE_ID`،
`INVOICE_EXPIRED` (410)، `INVOICE_ALREADY_PROCESSED`، `INVOICE_NOT_CANCELLABLE`،
`NOT_PARTIAL_PAYMENT`، `NO_FILE`، `INVALID_FILE`، `FILE_TOO_LARGE` (413)، `CARD_CHANGE_DISABLED`،
`CARD_CHANGE_LIMIT`، `CARD_CHANGE_COOLDOWN`، `NO_ALTERNATE_CARD`، `REVIEW_UNAVAILABLE`،
`SIGNING_SECRET_MISSING`، `SIGNATURE_REQUIRED`، `TIMESTAMP_OUT_OF_RANGE`، `INVALID_NONCE`،
`INVALID_SIGNATURE`، `NONCE_REPLAYED`، `NOT_FOUND`. همهٔ کدها به‌صورت ثابت در پکیج `noapay` هستند.

**محدودیت نرخ** (برای هر کلید در دقیقه): همهٔ مسیرها ۱۰۰ · ساخت فاکتور ۲۰ ·
`/api/v1/orders` ۳۰ · رسید v2 ۱۰ · تغییر کارت/لغو v2 ۳۰. هدرهای `RateLimit-*` در
`Response.RateLimit` در دسترس‌اند.

**تلاش مجدد.** کلاینت همیشه `429` و برای GET/HEAD (یا POST دارای `Idempotency-Key` /
`RetryServerErrors`) خطاهای `5xx` را تکرار می‌کند. Backoff نمایی است و `retry_after` را رعایت می‌کند
(حداکثر ۱۰ ثانیه). خطای شبکه فقط برای متدهای ایمن تکرار می‌شود تا ساخت فاکتور تکراری نشود.
برای خاموش کردن: `cfg.MaxRetries = -1`.

---

## چک‌لیست امنیتی

- [ ] `NOAPAY_API_KEY` و `NOAPAY_WEBHOOK_SECRET` فقط در محیط سمت سرور / Secret Manager
- [ ] آدرس وب‌هوک عمومی `https://` و دامنهٔ بازگشت در داشبورد تنظیم شده
- [ ] امضا روی بدنهٔ **خام**، مقایسهٔ constant-time، پنجرهٔ ۳۰۰ ثانیه
- [ ] حذف تحویل تکراری با `X-Starbot-Delivery` (کلید یکتا در دیتابیس)
- [ ] پرداخت فقط با `confirmed`/`completed` (یا وضعیت `GET /api/v1/invoice/{token}`)، نه با ریدایرکت
- [ ] مبلغ رویداد با مبلغ ذخیره‌شده مقایسه می‌شود
- [ ] تکمیل سفارش idempotent است (قید یکتا یا نشانهٔ پرداخت)
- [ ] پاسخ وب‌هوک زیر ۴ ثانیه `2xx` است؛ کار سنگین در صف
- [ ] کار Reconcile هر ۱۰ دقیقه
- [ ] کلید و Secret در کد فرانت‌اند، لاگ یا پیام خطا نیست
- [ ] v2: Secret امضا تنظیم شده و Idempotency-Key از سفارش ساخته می‌شود

---

## نمونه‌های اجرایی

در پوشهٔ `examples/`:

| نمونه | چه چیزی نشان می‌دهد |
|---|---|
| `examples/website` | ساخت v1 + ریدایرکت ۳۰۳، وب‌هوک امضاشده با حذف تکراری، صفحهٔ بازگشت، Reconcile ده‌دقیقه‌ای |
| `examples/bot` | قابلیت‌های v2، ساخت idempotent، متن کارت، وضعیت، رسید، تغییر کارت، لغو |

```bash
export NOAPAY_API_KEY=… NOAPAY_WEBHOOK_SECRET=… PUBLIC_URL=https://your-host
go run ./examples/website

go run ./examples/bot create 123456789 150000 order-1001
go run ./examples/bot receipt 3f9c… receipt.jpg
```

---

## تست

```bash
go test ./...        # بردار امضای مشخصات، دست‌کاری، کهنگی، تکراری، مبلغ، تلاش مجدد، کلاینت v1 و v2
go vet ./...
```

SDK در برابر یک NoaPay شبیه‌سازی‌شدهٔ درون‌فرآیندی تست می‌شود، از جمله سروری که هر درخواست v2 با
امضای نادرست را رد می‌کند. NoaPay محیط Sandbox ندارد: با فاکتور واقعی و مبلغ کم تست کنید.

برای تست واحد تأییدکنندهٔ خودتان می‌توانید از بردار رسمی مشخصات استفاده کنید:

```
secret = noapay_test_secret_do_not_use
t      = 1767225600
body   = {"event":"invoice.confirmed",…,"total_toman":"100007.00",…}
header = t=1767225600,v1=486e7c661484f3cc0fda57067cf52684114e62fdafc10bcdcc4612da445ceb35
```

`time.Unix(1767225600, 0)` را به‌عنوان `now` بدهید تا بررسی پنجرهٔ زمانی رد نشود.

---

## رفع اشکال

| نشانه | علت / راه‌حل |
|---|---|
| `400 WEBHOOK_HTTPS_REQUIRED` | آدرس وب‌هوک داشبورد `http://` است |
| `400 RETURN_HOST_NOT_ALLOWED` | دامنهٔ بازگشت تنظیم نشده یا `return_url` دامنهٔ دیگری دارد |
| `403 CUSTOM_GATEWAY_DISABLED` | v2 برای این کلید فعال نیست |
| `401 SIGNING_SECRET_MISSING` / `SIGNING_SECRET_MISSING` | Secret وب‌هوک برای امضای v2 تنظیم نشده |
| وب‌هوک همیشه `401` | امضا روی JSON بازکدگذاری‌شده، Secret اشتباه، یا اختلاف ساعت بیش از ۳۰۰ ثانیه |
| سفارش پرداخت شد ولی وب‌هوک اجرا نشد | هندلر کندتر از ۴ ثانیه، پاسخ غیر 2xx یا ریدایرکت؛ Reconcile را بررسی کنید |
| خریدار به تلگرام می‌رود | `payment_channel` برابر `web` نبوده |
| خریدار مبلغ اشتباه واریز می‌کند | `amount` نمایش داده شده به‌جای `total_toman` |
| صفحهٔ بازگشت `502` می‌دهد | بازگشت را دلیل پرداخت فرض کرده‌اید؛ از DB/API بخوانید |

---

## ساختار پکیج‌ها

```
noapay/
├── config.go        تنظیمات، FromEnv، اعتبارسنجی
├── client.go        کلاینت HTTP مشترک، تلاش مجدد، خواندن پاسخ، قلاب امضا
├── errors.go        APIError، همهٔ کدهای خطا، کمکی‌های errors.Is
├── money.go         تومان دقیق
├── state.go         حالت سفارش مستقل از نسخه API
├── webhook.go       تأیید امضا، Event، ذخیرهٔ تحویل، هندلر HTTP
├── v1/              پرداخت میزبانی‌شده: ساخت، وضعیت، سفارش‌ها، me، reconcile
├── v2/              گیت‌وی سفارشی امضاشده: قابلیت‌ها، فاکتور، رسید، کارت
├── gin/             آداپتور وب‌هوک Gin
└── examples/        برنامه‌های وب‌سایت و ربات
```

## نسخه

**۲.۰.۰** — بازنویسی کامل SDK حول هستهٔ مشترک: سفارش‌ها/me/reconcile در v1، پیاده‌سازی کامل v2
(درخواست امضاشده، idempotency، رسید، تغییر کارت، لغو)، تومان دقیق، تلاش مجدد، خطاهای نوع‌دار،
هندلر وب‌هوک برای `net/http` و Gin، نمونه‌ها و تست‌ها. تغییرات در `CHANGELOG.md` آمده است.

## پشتیبانی

- تلگرام: [@Dev_Parsi](https://t.me/Dev_Parsi) · کانال نوآپی: [@noapay](https://t.me/noapay)
- مستندات نوآپی (فارسی): <https://noapay.org/docs>
- سورس: <https://github.com/DevParsi/bundle-kit/tree/main/noapay>
