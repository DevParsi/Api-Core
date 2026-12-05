# Changelog

All notable changes to the NoaPay Go SDK. The SDK follows semantic versioning.

## 2.0.0

A complete rewrite of the SDK around one shared core. **Breaking:** the module path is now
`github.com/DevParsi/bundle-kit/noapay/v2` (a nested module with Go's major-version suffix, released
with the tag `noapay/v2.0.0`; it previously pointed at a non-existent module), `v1.New` and `v2.New`
return `(*Client, error)`, `WebhookOptions`/`HandlerOptions` gained fields, and
`Config.HTTPTimeout` is a `time.Duration`.

### Added

- **Exact money:** `noapay.Toman` parses Toman from JSON numbers (`150000`) and decimal strings
  (`"150000.00"`) into one exact value with `Equal`, `Whole`, `Rial`, `String`, `StringFixed`.
- **API v1 completeness:** `GetInvoice`, `GetState`, `ListOrders`, `GetOrder`, `Me`, `Ping`,
  `CreateWebsiteInvoice`, `WebsiteInvoiceRequest`, typed orders, pagination and key stats.
- **Reconcile:** `v1.Client.Reconcile` for missed webhooks, with amount verification against the stored
  total (`ErrAmountMismatch`).
- **API v2 (custom gateway):** capabilities, idempotent invoice creation, get, list, multipart,
  in-memory and base64 receipt uploads, change card, cancel, all requests signed.
- **Signing toolkit:** `v2.NewSigner`, `CanonicalString`, `SHA256Hex` and
  `VerifyRequestSignature` (exported for tests and proxies).
- **Webhooks:** `VerifySignature` with sentinel errors, `VerifyLegacySignature`, `ParseEvent`,
  `Event` helpers (`IsPaid`, `IsReceiptSent`, `IsFailed`, `IsCancelled`, `IsPartialPayment`, `IsPing`,
  `State`, `MetadataString`, `MetadataObject`), `DeliveryStore`, an atomic `MemoryDeliveryStore`, and a
  net/http `Webhook` handler with ack-first delivery, body limits and configurable timeouts.
- **Errors:** every documented `error_code` as a constant, `APIError` with `RetryAfter`, `IsCode`,
  `IsNotFound`, `CodeError` for `errors.Is`, `TransportError`, `ErrorCode`, `AsAPIError`.
- **Transport:** automatic retries for 429/retryable 5xx with `Retry-After` support, per-method retry
  policy, `Idempotency-Key`, `RateLimit-*` parsing, response size limits and injectable clock.
- **Gin:** `ginnoapay.NewHandler` / `WebhookHandler` built on the core webhook processor.
- **Docs & examples:** complete English and Persian guides, `examples/website`, `examples/bot`,
  `.env.example`.
- **Tests:** specification signature vector, tampered body, stale timestamp, duplicate delivery,
  failed-handler release, money precision, retry policy, v1 and v2 clients against verified mock servers.

### Changed

- `v1` status `"paid"` now maps to `StateUnderReview` everywhere (`Invoice.State`,
  `StateFromStatus`) so it can never be treated as paid.
- Webhook handling answers `200` before running `OnEvent` by default (`SyncEvents: false`), keeping
  inside NoaPay's 4 second deadline.

### Fixed

- HMAC is computed over the raw body, never a re-encoded JSON string.
- Money is no longer compared as `float64` or raw strings.
- POST requests no longer retry ambiguous transport failures or 5xx without an idempotency guarantee.
