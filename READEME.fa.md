# Bundle-Kit

پکیج‌های Go برای سرویس‌های بیرونی. فعلاً: **نوآپی (NoaPay)** — درگاه کارت‌به‌کارت.

## SDK گو برای NoaPay — نسخه ۲.۰.۰

یک SDK کامل و سمت‌سرور برای هر دو API نوآپی: پرداخت میزبانی‌شده برای وب‌سایت (API v1) و گیت‌وی
سفارشی برای ربات تلگرام (API v2)، همراه با تأیید امضای وب‌هوک روی بدنهٔ خام، حذف تحویل تکراری،
مبلغ تومان دقیق، امضای درخواست، Idempotency، تلاش مجدد خودکار و هندلر آمادهٔ `net/http` و Gin.

| پکیج | کاربرد |
|---|---|
| [`noapay`](noapay) | تنظیمات، کلاینت HTTP، خطاها، مبلغ دقیق، تأیید و پردازش وب‌هوک |
| [`noapay/v1`](noapay/v1) | وب‌سایت: ساخت فاکتور، ریدایرکت، وضعیت، سفارش‌ها، همگام‌سازی |
| [`noapay/v2`](noapay/v2) | ربات تلگرام/اپ: درخواست امضاشده، UI کارت خودتان، رسید، تغییر کارت، لغو |
| [`noapay/gin`](noapay/gin) | آداپتور وب‌هوک برای Gin |

```bash
# نسخهٔ ۲.۰.۰ (تگ انتشار: noapay/v2.0.0 — مسیر ماژول با /v2 تمام می‌شود)
go get github.com/DevParsi/bundle-kit/noapay/v2@v2.0.0
```

مسیر ماژول: `github.com/DevParsi/bundle-kit/noapay/v2`. پکیج‌ها در پوشهٔ `noapay/` هستند:
هسته `…/noapay/v2`، پرداخت میزبانی‌شده `…/noapay/v2/v1`، گیت‌وی سفارشی `…/noapay/v2/v2`، Gin `…/noapay/v2/gin`.

```go
cfg, err := noapay.FromEnv()
client, err := v1.New(cfg)
inv, err := client.CreateWebsiteInvoice(ctx, 150000, "order-1001", "https://shop.example.com/orders/1001")
http.Redirect(w, r, inv.PaymentURL, http.StatusSeeOther)
```

- 📙 **راهنمای کامل فارسی:** [noapay/README.fa.md](noapay/README.fa.md)
- 📘 **English guide:** [noapay/README.md](noapay/README.md)
- 📝 **تغییرات:** [noapay/CHANGELOG.md](noapay/CHANGELOG.md)
- 🧪 **نمونه‌ها:** [noapay/examples/website](noapay/examples/website)، [noapay/examples/bot](noapay/examples/bot)

> 🔐 فقط سمت سرور. کلید API و Secret وب‌هوک را از مرورگر، اپ موبایل و ریپوی عمومی دور نگه دارید.

## پشتیبانی

- تلگرام: [@Dev_Parsi](https://t.me/Dev_Parsi) · کانال نوآپی: [@noapay](https://t.me/noapay)
- مستندات نوآپی (فارسی): <https://noapay.org/docs>
- مجوز: [GNU AGPL-3.0](LICENSE)
