// Package noapay is a complete, server-side Go SDK for the NoaPay
// card-to-card (کارت‌به‌کارت) payment gateway.
//
// # Packages
//
//   - [github.com/DevParsi/bundle-kit/noapay/v2] — configuration, the shared HTTP
//     client, typed errors, exact money handling and webhook verification.
//   - [github.com/DevParsi/bundle-kit/noapay/v2/v1] — the hosted-checkout API used
//     by websites and shops (create invoice, redirect the buyer, query state,
//     list orders).
//   - [github.com/DevParsi/bundle-kit/noapay/v2/v2] — the "custom gateway" API for
//     Telegram bots and apps that render the card and upload receipts
//     themselves (signed requests, idempotency, receipts, change card, cancel).
//   - [github.com/DevParsi/bundle-kit/noapay/v2/gin] — a ready-to-use Gin webhook
//     handler built on [Webhook].
//
// # The two rules that break most integrations
//
// A v1 invoice is paid only when a verified webhook reports
// "invoice.confirmed" or "invoice.completed", or when
// GET /api/v1/invoice/{token} returns "confirmed" or "completed". The v1
// status "paid" means "receipt uploaded, under review" — it is NOT paid.
//
// Every Toman value must be compared exactly. NoaPay returns Toman as a JSON
// number on create (150000) and as a decimal string on GET and in webhooks
// ("150000.00"). [Toman] parses both shapes into one exact value.
//
// # Security
//
// The API key and the webhook secret are server-side secrets. Read them from
// the environment ([FromEnv]) and never ship them to a browser or a mobile app.
// Verify every webhook with [VerifySignature] over the raw request bytes and
// deduplicate deliveries with a [DeliveryStore].
package noapay
