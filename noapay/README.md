# NoaPay Go SDK — v2.0.0

A complete, server-side Go SDK for the **NoaPay** card-to-card (کارت‌به‌کارت) payment gateway:
both API versions, signed webhook verification, exact money handling, request signing,
idempotency, retries and a ready-made HTTP/Gin webhook handler.

| Package | Use it for |
|---|---|
| `github.com/DevParsi/bundle-kit/noapay/v2` | Config, HTTP client, errors, exact Toman amounts, webhook verification and handler |
| `github.com/DevParsi/bundle-kit/noapay/v2/v1` | Websites & shops: hosted checkout, orders, reconcile |
| `github.com/DevParsi/bundle-kit/noapay/v2/v2` | Telegram bots/apps: signed requests, your own card UI, receipts, change card, cancel |
| `github.com/DevParsi/bundle-kit/noapay/v2/gin` | Gin webhook handler |

> 🧩 **Module path.** This is a nested Go module whose path ends in `/v2` (Go semantic import
> versioning), so the release tag is `noapay/v2.0.0` and the install command below resolves correctly.
> In the bot import path the final `/v2` is the **custom-gateway API** package, not the module major
> version; alias it if you prefer: `noapayv2 "github.com/DevParsi/bundle-kit/noapay/v2/v2"`.

> 🔐 **Server side only.** The API key and the webhook secret must never reach a browser, a mobile app,
> a public repository or a frontend bundle. Read them from the environment.

Requires Go 1.22+. No third-party dependencies except the optional Gin adapter.

---

## Contents

1. [Install](#install)
2. [Configuration](#configuration)
3. [Dashboard setup (do this once)](#dashboard-setup-do-this-once)
4. [Website flow — API v1](#website-flow--api-v1)
5. [Webhooks](#webhooks)
6. [Order state machine](#order-state-machine)
7. [Reconcile job](#reconcile-job)
8. [Telegram bot flow — API v2](#telegram-bot-flow--api-v2)
9. [Money: exact Toman](#money-exact-toman)
10. [Errors, rate limits and retries](#errors-rate-limits-and-retries)
11. [Security checklist](#security-checklist)
12. [Examples](#examples)
13. [Testing](#testing)
14. [Troubleshooting](#troubleshooting)
15. [Package layout](#package-layout)

---

## Install

```bash
# Release v2.0.0 — the tag in this repository is noapay/v2.0.0
# (a nested module at noapay/ whose path ends in /v2).
go get github.com/DevParsi/bundle-kit/noapay/v2@v2.0.0

# Latest commit on the default branch, for example before the tag is published
go get github.com/DevParsi/bundle-kit/noapay/v2@latest
```

Maintainers publish the release with the module-prefixed tag:

```bash
git tag -a noapay/v2.0.0 -m "noapay v2.0.0"
git push origin noapay/v2.0.0
```

Import what you need:

```go
import (
    "github.com/DevParsi/bundle-kit/noapay/v2"    // core: config, money, webhooks
    "github.com/DevParsi/bundle-kit/noapay/v2/v1" // hosted checkout (API v1)
    "github.com/DevParsi/bundle-kit/noapay/v2/v2" // custom gateway (API v2)
)
```

---

## Configuration

```bash
export NOAPAY_API_KEY="64-char hex key"
export NOAPAY_WEBHOOK_SECRET="webhook secret exactly as shown — do NOT hex-decode it"
export NOAPAY_BASE_URL="https://noapay.org"   # optional, this is the default
```

```go
cfg, err := noapay.FromEnv()
if err != nil {
    log.Fatal(err) // NOAPAY_API_KEY is missing
}
```

Or build it explicitly:

```go
cfg := noapay.DefaultConfig()
cfg.BaseURL = noapay.DefaultBaseURL
cfg.APIKey = os.Getenv("NOAPAY_API_KEY")
cfg.WebhookSecret = os.Getenv("NOAPAY_WEBHOOK_SECRET")
cfg.HTTPTimeout = 30 * time.Second // default 20s, per attempt
cfg.MaxRetries = 3                 // 429/retryable 5xx; use -1 to disable

if err := cfg.Validate(); err != nil {
    log.Fatal(err)
}
```

The SDK validates the key, the base URL and the secret length before the first request.
A process that only verifies webhooks needs no API key or client: read
`NOAPAY_WEBHOOK_SECRET` and pass it to `noapay.NewWebhook` (see [Webhooks](#webhooks)).

Check the key once after deploying:

```go
client, err := v1.New(cfg)
if err != nil { log.Fatal(err) }

me, err := client.Me(ctx)
if err != nil { log.Fatal(err) }
log.Printf("key %q active=%v approval=%s channel=%s", me.Label, me.IsActive, me.ApprovalStatus, me.PaymentChannel)
```

| `GET /api/v1/me` field | Meaning |
|---|---|
| `IsActive`, `ApprovalStatus` | the key is enabled and approved |
| `PaymentChannel` | the key's default channel (often `bot` — websites must still send `web`) |
| `WalletBalanceToman`, `EffectiveFeeToman` | fee wallet and fee |
| `Stats` | invoices, confirmed/rejected counts, settled volume |

---

## Dashboard setup (do this once)

In [noapay.org](https://noapay.org) → dashboard → **API keys**:

1. **Create a key.** The API key and the **webhook secret** are shown **once**. Store both in your
   server environment. If approval is required, calls return `403 API_KEY_PENDING_APPROVAL` until it is granted.
2. **Return host** (`allowed_return_host`): the exact hostname of your site, for example
   `shop.example.com`. `return_url` must be `https://` and use this host, or you get
   `400 RETURN_HOST_NOT_ALLOWED`.
3. **Webhook URL** (the key's default `callback_url`): a public `https://` URL such as
   `https://shop.example.com/noapay/webhook`. `http://`, localhost and private IPs are refused with
   `400 WEBHOOK_HTTPS_REQUIRED`.
4. **Own-card mode (new website keys):** add a receiving card (needs NoaPay approval) and connect your
   Telegram account, otherwise invoice creation fails with `503 NO_OWNER_CARDS` /
   `503 OWNER_CARDS_PENDING` and receipt uploads fail with `503 NO_OWNER`.
   With **platform-card mode** NoaPay's cards/reviewers are used; your code does not change.
5. **v2 (custom gateway):** ask NoaPay to enable it for the key. Check the result with
   `GET /api/v2` / `client.Capabilities(ctx)`.
6. Press the dashboard's **webhook test** button: it sends a signed `ping` event to your URL.
   The handler answers `200` and does nothing else.

There is **no sandbox**. Every invoice is real; test with small amounts.

---

## Website flow — API v1

```
your server ──POST /api/v1/invoice/create──► NoaPay   (save invoice_token + total_toman)
buyer      ◄──303 to data.payment_url──────────        (card, exact amount, 60-minute timer)
NoaPay     ──order.receipt_sent──────────────►         receipt uploaded, under review
NoaPay     ──invoice.confirmed / completed───►         PAID → fulfil once
NoaPay     ──invoice.rejected / expired / cancelled──►  not paid
buyer      ──► return_url                              not proof of payment: read your DB / GET status
```

### 1. Create the invoice

```go
client, err := v1.New(cfg)
if err != nil { log.Fatal(err) }

inv, err := client.CreateWebsiteInvoice(
    r.Context(),
    150000,                                   // Toman, integer
    "order-1001",                             // metadata: your order id
    "https://shop.example.com/orders/1001",   // return_url on your return host
)
if err != nil {
    // branch on the stable error code (see below)
    return
}

// Persist inv.InvoiceToken, inv.TotalToman, inv.ExpiresAt with the order.
orders.Save(order{
    ID:    "order-1001",
    Token: inv.InvoiceToken,
    Total: inv.TotalToman,          // exact payable total, not the amount you sent
    State: "pending",
})

http.Redirect(w, r, inv.PaymentURL, http.StatusSeeOther) // 303, always the returned URL
```

`CreateWebsiteInvoice` sends `payment_channel: "web"` and `reuse: false` for you.
If you need full control, use `CreateInvoice` with a `v1.CreateRequest`:

```go
reuse := false
inv, err := client.CreateInvoice(ctx, v1.CreateRequest{
    Amount:         ptr(int64(150000)),
    PaymentChannel: v1.ChannelWeb,
    Metadata:       "order-1001",
    ReturnURL:      "https://shop.example.com/orders/1001",
    CustomerRef:    "user-42",     // ≤64 chars, optional
    Reuse:          &reuse,        // never revive an expired token by accident
    CallbackURL:    "",            // optional per-invoice webhook URL
})
```

> **Show `TotalToman`**, never the amount you sent. The buyer pays a total that may include a unique
> matching offset and, if enabled, a buyer fee. The SDK parses it exactly from a JSON number
> (create) or a decimal string (`"150007.00"`, GET/webhooks) into `noapay.Toman`.

### 2. Return page

`return_url` receives **no extra parameters** from NoaPay. It is not proof of payment: look the
order up in your database and, while still pending, ask NoaPay.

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

### 3. Query and reconcile

```go
inv, err := client.GetInvoice(ctx, token)   // raw invoice, all fields
state, inv, err := client.GetState(ctx, token) // noapay.State + invoice

list, err := client.ListOrders(ctx, v1.OrdersParams{
    Status: v1.OrderStatusConfirmed, // "", pending, receipt_sent, confirmed, completed, rejected
    Page:   1,
    Limit:  50, // 1..100
})
order, err := client.GetOrder(ctx, "ORD-20261031-85F3")
```

| v1 invoice status | Meaning | Your order |
|---|---|---|
| `pending` | created, buyer has not paid | pending |
| `opened` | opened in the Telegram bot | pending |
| `paid` | **receipt uploaded, under review — NOT paid** | under review |
| `confirmed` | payment verified | **paid** |
| `completed` | verified and closed | **paid** |
| `rejected` | receipt rejected | failed |
| `expired` | timed out, or cancelled | failed / cancelled |

`noapay.State` collapses both API dialects: `StatePending`, `StateUnderReview`, `StatePaid`,
`StateFailed`, `StateCancelled`. The helpers `Invoice.IsPaid()`, `IsUnderReview()`, `IsPending()`,
`IsFailed()` and `Invoice.State()` encode the rule so `"paid"` can never be mistaken for paid.

---

## Webhooks

NoaPay sends `POST <callback_url>` with a JSON body and these headers:

| Header | Use |
|---|---|
| `X-Starbot-Signature-V2` | `t=<unix>,v1=<hex HMAC-SHA256>`, signed over `"<t>.<raw body>"` — **verify this** |
| `X-Starbot-Delivery` | delivery UUID, identical across retries — dedupe on it |
| `X-Starbot-Timestamp` | the same `<t>` |
| `X-Starbot-Event` | event name |
| `X-Starbot-Signature` | legacy HMAC of the body, no timestamp |

### Events

| Event | Body status | Action |
|---|---|---|
| `order.receipt_sent` | `receipt_sent` | under review (not paid) |
| `invoice.confirmed` | `confirmed` | **mark paid, fulfil once** |
| `invoice.completed` | `completed` | **mark paid if not already** |
| `invoice.rejected` | `rejected` | failed |
| `invoice.expired` | `expired` | expired (may be an admin cancellation) |
| `invoice.cancelled` | `expired` | cancelled |
| `order.partial_payment` | `partial_payment` | v2 only: keep pending, `RemainingToman` due |
| `ping` | `test` | dashboard test: answer 200 |

Delivery rules: answer any `2xx` within **4 seconds**; up to 3 attempts (now, +2s, +6s); a redirect,
non-2xx or timeout counts as a failure. Do slow work after replying, or in a queue. After 3 failures
NoaPay gives up — that is what the reconcile job is for.

### The handler

```go
store := noapay.NewMemoryDeliveryStore(24 * time.Hour) // use a database in production

hook, err := noapay.NewWebhook(noapay.WebhookOptions{
    Secret:        cfg.WebhookSecret,
    DeliveryStore: store,
    // Default: verify, dedupe, answer 200 immediately, then run OnEvent.
    OnEvent: func(ctx context.Context, evt *noapay.Event) error {
        order := orders.ByToken(evt.InvoiceTokenString())
        if order == nil {
            return fmt.Errorf("unknown invoice %s", evt.InvoiceTokenString())
        }
        // The event total must equal the total stored at creation.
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

http.Handle("/noapay/webhook", hook) // ServeHTTP, POST only
```

Options:

| Option | Default | Effect |
|---|---|---|
| `Secret` | required | webhook secret, used as-is |
| `DeliveryStore` | none | dedupe; `Claim(id)` must be atomic |
| `OnEvent` | none | handler for verified events |
| `OnError` | none | handler failures |
| `Logger` | none | diagnostics |
| `MaxBodyBytes` | 1 MiB | larger bodies get `413` |
| `SyncEvents` | `false` | `false`: reply 200 first, handle in the background (keeps the 4s deadline); `true`: handle before replying and return `500` on failure |
| `AllowLegacySignature` | `false` | also accept `X-Starbot-Signature` |
| `HandlerTimeout` | 3s | bound for `OnEvent` |
| `Now` | `time.Now` | injectable clock for tests |

`Process(ctx, raw, headers)` returns a `*noapay.Result` (`StatusCode`, `Event`, `Duplicate`,
`Handled`, `Err`) so you can plug the same logic into another framework.

### Dedupe in SQL (production)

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

// Optional: let a NoaPay retry re-run a failed handler.
func (s *pgDeliveryStore) Release(id string) error {
    _, err := s.db.Exec(`DELETE FROM noapay_deliveries WHERE id = $1`, id)
    return err
}
```

Both `invoice.confirmed` and `invoice.completed` may arrive: make "mark paid" a no-op when the order
is already paid, and fulfil exactly once.

### Manual verification

```go
raw, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20)) // exact received bytes

if err := noapay.VerifySignature(raw, r.Header.Get("X-Starbot-Signature-V2"),
    cfg.WebhookSecret, time.Now()); err != nil {
    http.Error(w, "unauthorized", http.StatusUnauthorized) // 401
    return
}
evt, err := noapay.ParseEvent(raw)
```

Never verify `json.Marshal`/`json_encode` output: frameworks reorder keys and change whitespace, and the
HMAC then fails. Never hex-decode the secret and never use the API key as the HMAC key. The accepted
clock skew is 300 seconds; `ErrStaleTimestamp`, `ErrSignatureMismatch`, `ErrMalformedSignature` and
`ErrMissingSecret` distinguish failures.

### Gin

```go
r.POST("/noapay/webhook", ginnoapay.WebhookHandler(ginnoapay.HandlerOptions{
    Secret:        cfg.WebhookSecret,
    DeliveryStore: store,
    OnEvent:       onEvent,
}))
// or, without the panic-on-invalid-options convenience:
handler, err := ginnoapay.NewHandler(opts)
```

---

## Order state machine

```
pending ──receipt_sent──► under_review ──confirmed/completed──► paid   (fulfil once)
   │                          │
   └────────rejected/expired──┴──────────────────────────────► failed
   └────────cancelled─────────────────────────────────────────► cancelled
```

Rules the SDK can enforce for you:

* Only `confirmed`/`completed` mark an order paid. v1 `"paid"` is under review.
* `return_url` is never proof of payment.
* A verified event total must equal the stored total.
* Marking paid twice is a no-op; fulfilment happens once.
* Only move forward: a paid order is never un-paid by a later duplicate or stale event.

---

## Reconcile job

Run every ~10 minutes for orders that are still pending:

```go
for _, update := range client.Reconcile(ctx, orders.Pending()) {
    if update.Err != nil {
        // ErrAmountMismatch is a red flag: never mark that order paid.
        log.Printf("%s: %v", update.OrderID, update.Err)
        continue
    }
    if update.Changed { orders.SetState(update.OrderID, update.State) }
    if update.Paid    { orders.FulfilOnce(update.OrderID) }
}
```

`Reconcile` skips final states, fetches each invoice with `GET /api/v1/invoice/{token}`, compares the
total (a revived or reused invoice can never pay a different order) and reports `Paid`, `Changed`,
`AmountMismatch` and `Err`. It is sequential to stay inside the 100 requests/minute limit.

---

## Telegram bot flow — API v2

Use v2 when **your bot renders the card and amount itself** and uploads the receipt.
Every call is signed with the key's webhook secret; the SDK always signs because signing is always
accepted.

```go
bot, err := v2.New(cfg)
if err != nil { log.Fatal(err) }

caps, err := bot.Capabilities(ctx)
if err != nil { log.Fatal(err) }
if !caps.Enabled {
    log.Fatal("custom gateway is not enabled for this key")
}
```

### Create an invoice (idempotent)

```go
tgID  := int64(123456789) // buyer's numeric Telegram id
amount := int64(150000)

created, err := bot.CreateInvoice(ctx, v2.CreateRequest{
    UserTelegramID: &tgID,
    AmountToman:    &amount,
    ExternalRef:    "order-1001",          // your order id, 1-64 chars of [A-Za-z0-9_.:/-]
    OnOpenInvoice:  v2.OnOpenInvoiceReject, // v2 default; return_existing / cancel_previous / allow
    Metadata:       "subscription",
}, "order-1001") // Idempotency-Key: retries return the same invoice
if err != nil { return err }

inv := created.Invoice
fmt.Printf("کارت: %s\nبه نام: %s\nمبلغ: %s تومان (%d ریال)\nمهلت: %d ثانیه\n",
    inv.Card.Number, inv.Card.Holder, inv.Amount.TotalToman, inv.Amount.TotalRial,
    inv.Validity.ExpiresInSeconds)
```

The same idempotency key with a different body returns `409 IDEMPOTENCY_CONFLICT`, so derive the key
from the order, not from the current time.

| v2 status | Meaning | State |
|---|---|---|
| `awaiting_payment` | waiting for the buyer | pending |
| `under_review` | receipt uploaded | under review |
| `paid` | **paid** (in v2 this really is paid) | paid |
| `partial_payment` | underpaid, `RemainingToman` due | under review, still open |
| `rejected` | receipt rejected | failed |
| `expired` | timed out | failed |
| `cancelled` | cancelled | cancelled |

### Receipt upload

```go
f, _ := os.Open("receipt.jpg")
defer f.Close()
res, err := bot.UploadReceipt(ctx, inv.ID, f, "receipt.jpg") // multipart, ≤10 MB
// res.Receipt == "submitted" (or "remaining" for a partial-payment top-up)

// In-memory or JSON variants:
res, err = bot.UploadReceiptBytes(ctx, inv.ID, jpegBytes, "receipt.jpg")
res, err = bot.UploadReceiptBase64(ctx, inv.ID, jpegBytes) // JSON body ≤1 MB
```

The multipart signature covers the **empty body** (`sha256("")`), exactly as the API requires; the SDK
handles that for you.

### Status, list, change card, cancel

```go
inv, err := bot.GetInvoice(ctx, id)
state, inv, err := bot.GetState(ctx, id)

list, err := bot.ListInvoices(ctx, v2.ListParams{
    UserTelegramID: &tgID, // or ExternalRef, or CustomerRef for website keys
    Open:           true,
    Limit:          10,
})

if inv.CanChangeCard && inv.CardChangeRetryAfter == 0 {
    inv, err = bot.ChangeCard(ctx, inv.ID)
}

res, err := bot.CancelInvoice(ctx, inv.ID) // INVOICE_NOT_CANCELLABLE after a receipt
_ = res.AlreadyCancelled
```

### How v2 signing works

```
canonical = timestamp + "\n" + nonce + "\n" + METHOD + "\n" + path_with_query + "\n" + sha256hex(body)
headers   = X-Starbot-Timestamp, X-Starbot-Nonce, X-Starbot-Request-Signature: v1=<hex HMAC-SHA256(secret, canonical)>
```

`path_with_query` includes `/api/v2` and the query exactly as sent. For GET, bodiless POST and
**multipart** uploads the body hash is the empty-string hash. Timestamps are valid for ±300 seconds and
a nonce may never be reused.

Verify a signed request yourself (tests, proxies):

```go
err := v2.VerifyRequestSignature(secret, r.Method, r.URL.RequestURI(), signedBody, r.Header, time.Now())
// signedBody = body bytes; nil for multipart
```

The same webhook secret is used for webhooks and for v2 signing.

---

## Money: exact Toman

NoaPay returns Toman as a JSON number on create and a decimal string on GET/webhooks. `noapay.Toman`
parses both into one exact fixed-point value (millionths of a Toman), so no float rounding and no string
comparison:

```go
stored, err := noapay.ParseToman(order.TotalToman) // "150007.00"
if err != nil || !evt.TotalToman.Equal(stored) {
    return nil // never fulfil
}

inv.TotalToman.Whole()     // 150007
inv.TotalToman.String()    // "150007"
inv.TotalToman.Rial()      // 1500070 (1 Toman = 10 Rial)
inv.TotalToman.Float64()   // display only
```

Cents-free integers are still the right choice for amounts you **send**: `v1.CreateRequest.Amount`,
`v2.CreateRequest.AmountToman` and `Amount`/`TotalRial` are all integers in Toman/Rial.

---

## Errors, rate limits and retries

```go
inv, err := client.CreateWebsiteInvoice(ctx, amount, "order-1", returnURL)
if err != nil {
    var apiErr *noapay.APIError
    if errors.As(err, &apiErr) {
        switch apiErr.Code {
        case noapay.CodeReturnHostNotAllowed:
            // return_url host ≠ the key's return host
        case noapay.CodeNoOwnerCards, noapay.CodeOwnerCardsPending:
            // own-card mode: add/approve a card in the dashboard
        case noapay.CodeRateLimitExceeded:
            // retry after apiErr.RetryAfter
        case noapay.CodeOpenInvoiceExists:
            // apiErr.Data contains data.open_invoice
        }
        log.Printf("NoaPay %d %s: %s (request %s)", apiErr.StatusCode, apiErr.Code, apiErr.Message, apiErr.RequestID)
    }
}
```

`errors.Is(err, noapay.CodeError(noapay.CodeInvoiceNotFound))`, `noapay.IsCode(err, …)`,
`noapay.ErrorCode(err)`, `noapay.AsAPIError(err)`, `apiErr.IsNotFound()` and
`noapay.IsRetryable(err)` are available. Branch on `Code`, never on `Message`.

| `error_code` | HTTP | What to do |
|---|---|---|
| `INVALID_API_KEY`, `API_KEY_DISABLED` | 401 | fix/rotate the key |
| `API_KEY_PENDING_APPROVAL`, `API_KEY_REJECTED`, `API_BLOCKED` | 403 | wait / new key / support |
| `VALIDATION_ERROR` | 400 | fix the input named in `error` |
| `INVALID_AMOUNT`, `INVALID_QUANTITY` | 400 | out of range or not a unit multiple |
| `INVALID_PAYMENT_CHANNEL`, `INVALID_ON_OPEN_INVOICE` | 400 | bad enum |
| `RETURN_HOST_NOT_ALLOWED` | 400 | set the return host or fix `return_url` |
| `WEBHOOK_HTTPS_REQUIRED`, `INVALID_CALLBACK` | 400 | public `https://` webhook URL |
| `INVALID_JSON` | 400 | body is not JSON |
| `FEE_WALLET_INSUFFICIENT` | 402 | top up the fee wallet |
| `WEB_CLOSED` | 403 | site temporarily closed |
| `INVOICE_NOT_FOUND`, `ORDER_NOT_FOUND` | 404 | wrong token or another key |
| `OPEN_INVOICE_EXISTS` | 409 | buyer already has an open invoice |
| `DAILY_LIMIT_EXCEEDED`, `USER_PURCHASE_LIMIT_EXCEEDED`, `BOT_DAILY_LIMIT_EXCEEDED` | 429 | tell the buyer to retry tomorrow |
| `RATE_LIMIT_EXCEEDED` | 429 | wait `RetryAfter` (`retry_after`) |
| `NO_CARDS_AVAILABLE` | 503 | no receiving card right now |
| `NO_OWNER_CARDS`, `OWNER_CARDS_PENDING` | 503 | own-card: add/approve a card |
| `NO_OWNER` | 503 | connect your Telegram in the dashboard |
| `BOT_OFFLINE` | 503 | outside working hours |
| `AMOUNT_BUSY`, `CANCEL_PREVIOUS_FAILED` | 503 | retry in a few seconds |
| `SERVER_ERROR` | 500 | retry with backoff |

v2 adds: `PLATFORM_CARD_NOT_ALLOWED`, `CUSTOM_GATEWAY_DISABLED`, `INVALID_CARD_SOURCE`,
`OWN_CARD_NOT_ALLOWED`, `INVALID_IDEMPOTENCY_KEY`, `IDEMPOTENCY_CONFLICT`, `INVALID_INVOICE_ID`,
`INVOICE_EXPIRED` (410), `INVOICE_ALREADY_PROCESSED`, `INVOICE_NOT_CANCELLABLE`,
`NOT_PARTIAL_PAYMENT`, `NO_FILE`, `INVALID_FILE`, `FILE_TOO_LARGE` (413), `CARD_CHANGE_DISABLED`,
`CARD_CHANGE_LIMIT`, `CARD_CHANGE_COOLDOWN`, `NO_ALTERNATE_CARD`, `REVIEW_UNAVAILABLE`,
`SIGNING_SECRET_MISSING`, `SIGNATURE_REQUIRED`, `TIMESTAMP_OUT_OF_RANGE`, `INVALID_NONCE`,
`INVALID_SIGNATURE`, `NONCE_REPLAYED`, `NOT_FOUND`. Every code is a constant in the `noapay` package.

**Rate limits** (per key, per minute): all endpoints 100 · create 20 · `/api/v1/orders` 30 ·
v2 receipt 10 · v2 change-card/cancel 30. `Response.RateLimit` exposes the `RateLimit-*` headers.

**Retries.** The client retries `429` always and `5xx` for GET/HEAD, or for a POST when
`Idempotency-Key`/`RetryServerErrors` makes a duplicate safe. Backoff is exponential and honours
`retry_after` (capped at 10s). Transport errors are only retried for safe methods, so invoice creation
cannot silently duplicate. Set `cfg.MaxRetries = -1` to disable.

---

## Security checklist

- [ ] `NOAPAY_API_KEY` and `NOAPAY_WEBHOOK_SECRET` only in server-side environment/secret storage
- [ ] webhook URL is public `https://`; return host configured in the dashboard
- [ ] signature verified over the **raw** body, constant-time, 300s window
- [ ] deliveries deduplicated (`X-Starbot-Delivery`, unique DB key)
- [ ] order paid only on `confirmed`/`completed` (or `/api/v1/invoice/{token}` state), never on redirect
- [ ] event total compared with the stored total
- [ ] fulfilment idempotent (paid marker or a unique constraint)
- [ ] webhook answers `2xx` within 4s; slow work queued
- [ ] reconcile job every ~10 minutes
- [ ] no API key or secret in frontend code, logs or error messages
- [ ] v2: signing secret configured, idempotency key derived from the order

---

## Examples

Runnable programs in `examples/`:

| Example | Shows |
|---|---|
| `examples/website` | v1 create + 303 redirect, signed webhook with dedupe, return page, 10-minute reconcile |
| `examples/bot` | v2 capabilities, idempotent create, card text, status, receipt, change card, cancel |

```bash
export NOAPAY_API_KEY=… NOAPAY_WEBHOOK_SECRET=… PUBLIC_URL=https://your-host
go run ./examples/website

go run ./examples/bot create 123456789 150000 order-1001
go run ./examples/bot receipt 3f9c… receipt.jpg
```

---

## Testing

```bash
go test ./...        # signature vector, tampering, staleness, dedupe, money, retries, v1 & v2 clients
go vet ./...
```

The SDK is tested against an in-process NoaPay mock, including a server that rejects any incorrectly
signed v2 request. There is no NoaPay sandbox: test against real invoices with small amounts.

A unit test for your own verifier can use the specification's vector:

```
secret = noapay_test_secret_do_not_use
t      = 1767225600
body   = {"event":"invoice.confirmed",…,"total_toman":"100007.00",…}
header = t=1767225600,v1=486e7c661484f3cc0fda57067cf52684114e62fdafc10bcdcc4612da445ceb35
```

Pass `time.Unix(1767225600, 0)` as `now` so the timestamp window check passes.

---

## Troubleshooting

| Symptom | Cause / fix |
|---|---|
| `400 WEBHOOK_HTTPS_REQUIRED` | dashboard webhook URL uses `http://` |
| `400 RETURN_HOST_NOT_ALLOWED` | return host not set, or `return_url` host differs |
| `403 CUSTOM_GATEWAY_DISABLED` | v2 not enabled for the key |
| `401 SIGNING_SECRET_MISSING` / `SIGNING_SECRET_MISSING` | no webhook secret configured for v2 signing |
| webhook always `401` | signature checked over re-encoded JSON, wrong secret, or clock skew > 300s |
| order paid but webhook never ran | handler slower than 4s, non-2xx, or redirect; check reconcile |
| buyer lands in Telegram | `payment_channel` was not `web` |
| buyer transfers the wrong amount | you showed `amount` instead of `total_toman` |
| `502` from your return page | someone treated return as payment; read the DB/API instead |

---

## Package layout

```
noapay/
├── config.go        Config, FromEnv, validation
├── client.go        shared HTTP client, retries, envelope decoding, signing hook
├── errors.go        APIError, every error code, errors.Is helpers
├── money.go         exact Toman
├── state.go         version-independent order state
├── webhook.go       signature verification, Event, dedupe store, HTTP handler
├── v1/              hosted checkout: create, get, orders, me, reconcile
├── v2/              signed custom gateway: capabilities, invoices, receipts, cards
├── gin/             Gin webhook adapter
└── examples/        website and bot programs
```

## Version

**2.0.0** — rewrote the SDK around the shared core: v1 orders/me/reconcile, complete v2 (signed
requests, idempotency, receipts, change card, cancel), exact Toman, retries, typed errors, net/http and
Gin webhook handlers, examples and tests. Unreleased changes are listed in `CHANGELOG.md`.

## Support

- Telegram: [@Dev_Parsi](https://t.me/Dev_Parsi) · NoaPay channel: [@noapay](https://t.me/noapay)
- NoaPay docs (Persian): <https://noapay.org/docs>
- Source: <https://github.com/DevParsi/bundle-kit/tree/main/noapay>
