// Command bot is a NoaPay API v2 example for a Telegram bot: create an invoice
// and render the card and exact amount yourself, then upload the buyer's
// receipt.
//
// Run it with:
//
//	export NOAPAY_API_KEY=…          # a key with the custom gateway enabled
//	export NOAPAY_WEBHOOK_SECRET=…   # also used to sign every v2 request
//	go run ./examples/bot create 123456789 150000 order-1001
//	go run ./examples/bot status 3f9c…
//	go run ./examples/bot receipt 3f9c… receipt.jpg
//	go run ./examples/bot card 3f9c…
//	go run ./examples/bot cancel 3f9c…
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/DevParsi/bundle-kit/noapay/v2"
	"github.com/DevParsi/bundle-kit/noapay/v2/v2"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: bot create <telegram_id> <amount_toman> <external_ref> | status <id> | receipt <id> <file> | card <id> | cancel <id>")
	}
	cfg, err := noapay.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	client, err := v2.New(cfg)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	caps, err := client.Capabilities(ctx)
	if err != nil {
		log.Fatal(err)
	}
	if !caps.Enabled {
		log.Fatal("the custom gateway (API v2) is not enabled for this key")
	}

	switch os.Args[1] {
	case "create":
		if len(os.Args) != 5 {
			log.Fatal("usage: bot create <telegram_id> <amount_toman> <external_ref>")
		}
		tgID, err := strconv.ParseInt(os.Args[2], 10, 64)
		if err != nil {
			log.Fatal(err)
		}
		amount, err := strconv.ParseInt(os.Args[3], 10, 64)
		if err != nil {
			log.Fatal(err)
		}
		ref := os.Args[4]
		created, err := client.CreateInvoice(ctx, v2.CreateRequest{
			UserTelegramID: &tgID,
			AmountToman:    &amount,
			ExternalRef:    ref,
			OnOpenInvoice:  v2.OnOpenInvoiceReject,
		}, ref)
		if err != nil {
			log.Fatal(err)
		}
		inv := created.Invoice
		// In a bot, send this text to the buyer and attach the same invoice to
		// their conversation state.
		fmt.Printf("شناسه پرداخت: %s\nکارت: %s\nبه نام: %s\nبانک: %s\nمبلغ: %s تومان (%d ریال)\nمهلت: %d ثانیه\n",
			inv.ID, inv.Card.Number, inv.Card.Holder, inv.Card.Bank,
			inv.Amount.TotalToman, inv.Amount.TotalRial, inv.Validity.ExpiresInSeconds)
		fmt.Printf("hosted checkout: %s\n", inv.HostedURL)
	case "status":
		inv, err := client.GetInvoice(ctx, arg(2))
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s: %s (%s)\n", inv.ID, inv.Status, inv.State())
	case "receipt":
		result, err := client.UploadReceiptBytes(ctx, arg(2), mustRead(arg(3)), "receipt.jpg")
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("receipt %s; invoice is %s\n", result.Receipt, result.Invoice.Status)
	case "card":
		inv, err := client.GetInvoice(ctx, arg(2))
		if err != nil {
			log.Fatal(err)
		}
		if !inv.CanChangeCard {
			log.Fatalf("card change not available for %s", inv.ID)
		}
		changed, err := client.ChangeCard(ctx, inv.ID)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("new card: %s\n", changed.Card.Number)
	case "cancel":
		result, err := client.CancelInvoice(ctx, arg(2))
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("cancelled: %v (already: %v)\n", result.Invoice.Status, result.AlreadyCancelled)
	default:
		log.Fatalf("unknown command %q", os.Args[1])
	}
}

func arg(i int) string {
	if len(os.Args) <= i {
		log.Fatalf("missing argument %d", i)
	}
	return os.Args[i]
}

func mustRead(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	return data
}
