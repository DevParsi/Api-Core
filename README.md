# Bundle-Kit

Go packages for third-party services. Currently: **NoaPay** (کارت‌به‌کارت).

## NoaPay Go SDK — v2.0.0

A complete, server-side SDK for both NoaPay APIs: hosted checkout for websites (API v1) and the
custom gateway for Telegram bots (API v2), with raw-body webhook verification, deduplication, exact
Toman amounts, request signing, idempotency, retries and net/http + Gin handlers.

| Package | Use it for |
|---|---|
| [`noapay`](noapay) | config, HTTP client, errors, exact money, webhook verification/handler |
| [`noapay/v1`](noapay/v1) | websites: create invoice, redirect, status, orders, reconcile |
| [`noapay/v2`](noapay/v2) | Telegram bots/apps: signed requests, own card UI, receipts, change card, cancel |
| [`noapay/gin`](noapay/gin) | Gin webhook adapter |

```bash
# v2.0.0 (release tag: noapay/v2.0.0 — the module path ends in /v2)
go get github.com/DevParsi/bundle-kit/noapay/v2@v2.0.0
```

Module path: `github.com/DevParsi/bundle-kit/noapay/v2`. The packages live in the `noapay/` folder:
core `…/noapay/v2`, hosted checkout `…/noapay/v2/v1`, custom gateway `…/noapay/v2/v2`, Gin `…/noapay/v2/gin`.

```go
cfg, err := noapay.FromEnv()
client, err := v1.New(cfg)
inv, err := client.CreateWebsiteInvoice(ctx, 150000, "order-1001", "https://shop.example.com/orders/1001")
http.Redirect(w, r, inv.PaymentURL, http.StatusSeeOther)
```

- 📘 **English guide:** [noapay/README.md](noapay/README.md)
- 📙 **راهنمای فارسی:** [noapay/README.fa.md](noapay/README.fa.md)
- 📝 **Changelog:** [noapay/CHANGELOG.md](noapay/CHANGELOG.md)
- 🧪 **Examples:** [noapay/examples/website](noapay/examples/website), [noapay/examples/bot](noapay/examples/bot)

> 🔐 Server-side only. Keep the API key and webhook secret out of browsers, mobile apps and public repos.

## Support

- Telegram: [@Dev_Parsi](https://t.me/Dev_Parsi) · NoaPay channel: [@noapay](https://t.me/noapay)
- NoaPay docs (Persian): <https://noapay.org/docs>
- License: [GNU AGPL-3.0](LICENSE)
