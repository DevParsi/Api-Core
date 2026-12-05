// Command website is a complete NoaPay website example (API v1): create an
// invoice, redirect the buyer, receive signed webhooks, show the return page
// and reconcile pending orders.
//
// Run it with:
//
//	export NOAPAY_API_KEY=…
//	export NOAPAY_WEBHOOK_SECRET=…
//	export PUBLIC_URL=https://your-public-https-host
//	go run ./examples/website
//
// In the NoaPay dashboard set the key's return host to the PUBLIC_URL host and
// its webhook URL to PUBLIC_URL/noapay/webhook. The demo store is in memory;
// use a database in production.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/DevParsi/bundle-kit/noapay/v2"
	"github.com/DevParsi/bundle-kit/noapay/v2/v1"
)

type order struct {
	ID        string
	Amount    int64
	Token     string
	Total     noapay.Toman
	State     noapay.State
	Fulfilled bool
}

type store struct {
	mu     sync.Mutex
	orders map[string]*order
}

func newStore() *store { return &store{orders: map[string]*order{}} }

func (s *store) save(o *order) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orders[o.ID] = o
}

func (s *store) byID(id string) *order {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.orders[id]
	if o == nil {
		return nil
	}
	cp := *o
	return &cp
}

func (s *store) byToken(token string) *order {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.orders {
		if o.Token == token {
			cp := *o
			return &cp
		}
	}
	return nil
}

// applyState is the single place that changes an order. It fulfils exactly
// once and never moves a paid order back to pending.
func (s *store) applyState(id string, state noapay.State) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.orders[id]
	if o == nil || o.State.IsFinal() {
		return
	}
	o.State = state
	if state == noapay.StatePaid && !o.Fulfilled {
		o.Fulfilled = true
		log.Printf("fulfil order %s (%s Toman)", o.ID, o.Total)
	}
}

func (s *store) pending() []v1.PendingOrder {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]v1.PendingOrder, 0, len(s.orders))
	for _, o := range s.orders {
		if o.State.IsFinal() {
			continue
		}
		out = append(out, v1.PendingOrder{
			OrderID:      o.ID,
			InvoiceToken: o.Token,
			TotalToman:   o.Total,
			State:        o.State,
		})
	}
	return out
}

func main() {
	cfg, err := noapay.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	publicURL := mustEnv("PUBLIC_URL")
	client, err := v1.New(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if me, err := client.Me(context.Background()); err != nil {
		log.Fatalf("NoaPay key check failed: %v", err)
	} else {
		log.Printf("NoaPay key %q active=%v channel=%s", me.Label, me.IsActive, me.PaymentChannel)
	}

	webhook, err := noapay.NewWebhook(noapay.WebhookOptions{
		Secret:        cfg.WebhookSecret,
		DeliveryStore: noapay.NewMemoryDeliveryStore(24 * time.Hour),
		OnEvent: func(ctx context.Context, evt *noapay.Event) error {
			o := orders.byToken(evt.InvoiceTokenString())
			if o == nil {
				return fmt.Errorf("unknown invoice %q", evt.InvoiceTokenString())
			}
			if !evt.TotalToman.Equal(o.Total) {
				return fmt.Errorf("order %s amount mismatch: expected %s, event %s", o.ID, o.Total, evt.TotalToman)
			}
			orders.applyState(o.ID, evt.State())
			return nil
		},
		OnError: func(_ context.Context, evt *noapay.Event, err error) {
			log.Printf("webhook %s failed: %v", evt.Event, err)
		},
	})
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("/noapay/webhook", webhook)

	// Start a checkout for the demo product (order id from the query string).
	mux.HandleFunc("/buy", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("order")
		if id == "" {
			id = strconv.FormatInt(time.Now().UnixNano(), 10)
		}
		inv, err := client.CreateWebsiteInvoice(r.Context(), 150000, id, publicURL+"/orders/"+id)
		if err != nil {
			http.Error(w, friendlyError(err), http.StatusBadGateway)
			return
		}
		orders.save(&order{ID: id, Amount: 150000, Token: inv.InvoiceToken, Total: inv.TotalToman, State: noapay.StatePending})
		http.Redirect(w, r, inv.PaymentURL, http.StatusSeeOther) // always the returned URL
	})

	// The return page reads the local state; the buyer coming back proves
	// nothing, so refresh from the API while still pending.
	mux.HandleFunc("/orders/", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Path[len("/orders/"):]
		o := orders.byID(id)
		if o == nil {
			http.NotFound(w, r)
			return
		}
		if !o.State.IsFinal() {
			if state, _, err := client.GetState(r.Context(), o.Token); err == nil {
				orders.applyState(id, state)
				o = orders.byID(id)
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, "<h1>Order %s</h1><p>State: <b>%s</b></p><p>Amount: %s Toman</p>", o.ID, o.State, o.Total)
	})

	// Reconcile every 10 minutes in case a webhook was missed.
	go func() {
		for range time.Tick(10 * time.Minute) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			for _, update := range client.Reconcile(ctx, orders.pending()) {
				if update.Err != nil {
					log.Printf("reconcile %s: %v", update.OrderID, update.Err)
					continue
				}
				if update.Changed {
					orders.applyState(update.OrderID, update.State)
				}
			}
			cancel()
		}
	}()

	addr := ":8080"
	log.Printf("listening on %s, public URL %s", addr, publicURL)
	log.Fatal(http.ListenAndServe(addr, mux))
}

var orders = newStore()

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("%s is required", key)
	}
	return v
}

// friendlyError turns the stable error codes into a message for the buyer.
func friendlyError(err error) string {
	var apiErr *noapay.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case noapay.CodeNoOwnerCards, noapay.CodeOwnerCardsPending:
			return "پرداخت موقتاً در دسترس نیست. لطفاً بعداً تلاش کنید."
		case noapay.CodeRateLimitExceeded:
			return "تعداد درخواست‌ها زیاد است. کمی بعد دوباره تلاش کنید."
		case noapay.CodeReturnHostNotAllowed:
			return "آدرس بازگشت در پنل NoaPay تنظیم نشده است."
		}
	}
	return "ایجاد پرداخت ناموفق بود."
}
