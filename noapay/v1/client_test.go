package v1

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DevParsi/bundle-kit/noapay/v2"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	cfg := noapay.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.APIKey = "test-key"
	cfg.WebhookSecret = "test-webhook-secret-0123456789"
	client, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return client, srv
}

func TestCreateWebsiteInvoice(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/invoice/create" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-API-Key") != "test-key" {
			t.Error("missing API key header")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["payment_channel"] != "web" {
			t.Errorf("payment_channel = %v", body["payment_channel"])
		}
		if body["reuse"] != false {
			t.Errorf("reuse = %v, want false", body["reuse"])
		}
		if body["metadata"] != "order-1001" {
			t.Errorf("metadata = %v", body["metadata"])
		}
		if body["amount"] != float64(150000) {
			t.Errorf("amount = %v", body["amount"])
		}
		_, _ = io.WriteString(w, `{"success":true,"data":{
			"invoice_token":"3f9c","status":"pending",
			"amount_toman":150000,"unique_offset_toman":7,"total_toman":150007,"total_rial":1500070,
			"card_number":"XXXX-1234","card_holder":"HOLDER",
			"payment_url":"https://noapay.org/checkout/3f9c","web_url":"https://noapay.org/checkout/3f9c",
			"payment_channel":"web","expires_at":"2026-01-01T12:00:00.000Z"
		},"error":null,"error_code":null}`)
	})

	inv, err := client.CreateWebsiteInvoice(context.Background(), 150000, "order-1001", "https://shop.example.com/orders/1001")
	if err != nil {
		t.Fatal(err)
	}
	if inv.InvoiceToken != "3f9c" || inv.PaymentURL == "" {
		t.Fatalf("invoice = %+v", inv)
	}
	if inv.TotalToman != noapay.TomanOf(150007) {
		t.Fatalf("total_toman = %s", inv.TotalToman)
	}
	if !inv.IsPending() || inv.IsPaid() {
		t.Fatalf("new invoice state = %s", inv.State())
	}
}

func TestGetInvoiceDecodesDecimalStrings(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/invoice/3f9c" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"success":true,"data":{
			"invoice_token":"3f9c","status":"confirmed","metadata":"order-1001","order_code":"ORD-1",
			"amount_toman":"150000.00","total_toman":"150007.00","total_rial":1500070,
			"total_trx":"5.084746","trx_rate":"29500.0000",
			"payment_url":"https://noapay.org/checkout/3f9c","expires_at":"…"
		},"error":null,"error_code":null}`)
	})
	inv, err := client.GetInvoice(context.Background(), "3f9c")
	if err != nil {
		t.Fatal(err)
	}
	if !inv.IsPaid() || inv.State() != noapay.StatePaid {
		t.Fatalf("state = %s", inv.State())
	}
	if !inv.TotalToman.Equal(noapay.TomanOf(150007)) {
		t.Fatalf("total_toman = %s", inv.TotalToman)
	}
	if inv.OrderCode == nil || *inv.OrderCode != "ORD-1" {
		t.Fatalf("order_code = %v", inv.OrderCode)
	}
}

func TestStatusMapping(t *testing.T) {
	cases := map[string]noapay.State{
		StatusPending:   noapay.StatePending,
		StatusOpened:    noapay.StatePending,
		StatusPaid:      noapay.StateUnderReview,
		StatusConfirmed: noapay.StatePaid,
		StatusCompleted: noapay.StatePaid,
		StatusRejected:  noapay.StateFailed,
		StatusExpired:   noapay.StateFailed,
		"unknown":       noapay.StatePending,
	}
	for status, want := range cases {
		if got := StateFromStatus(status); got != want {
			t.Errorf("StateFromStatus(%q) = %s, want %s", status, got, want)
		}
		if got := (&Invoice{Status: status}).State(); got != want {
			t.Errorf("Invoice.State(%q) = %s, want %s", status, got, want)
		}
	}
	if !(&Invoice{Status: StatusPaid}).IsUnderReview() {
		t.Fatal(`v1 "paid" must be under review, never paid`)
	}
}

func TestOrdersAndMe(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/orders":
			if r.URL.Query().Get("status") != "confirmed" || r.URL.Query().Get("limit") != "50" {
				t.Errorf("query = %s", r.URL.RawQuery)
			}
			_, _ = io.WriteString(w, `{"success":true,"data":{"orders":[
				{"order_code":"ORD-1","status":"confirmed","total_amount":"150007.00","total_amount_rial":1500070,"invoice_token":"3f9c","metadata":"order-1001"}
			],"pagination":{"page":1,"limit":50,"total":1,"pages":1}},"error":null,"error_code":null}`)
		case "/api/v1/orders/ORD-1":
			_, _ = io.WriteString(w, `{"success":true,"data":{"order_code":"ORD-1","status":"receipt_sent","total_amount":"150007.00","callback_url":"https://shop.example.com/noapay/webhook"},"error":null,"error_code":null}`)
		case "/api/v1/me":
			_, _ = io.WriteString(w, `{"success":true,"data":{"label":"shop","is_active":true,"approval_status":"approved","payment_channel":"web","wallet_balance_toman":"0.00","stats":{"total_invoices":3,"confirmed_count":2}},"error":null,"error_code":null}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})

	list, err := client.ListOrders(context.Background(), OrdersParams{Status: OrderStatusConfirmed, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Orders) != 1 || !list.Orders[0].IsPaid() || list.Pagination.Total != 1 {
		t.Fatalf("orders = %+v", list)
	}
	order, err := client.GetOrder(context.Background(), "ORD-1")
	if err != nil {
		t.Fatal(err)
	}
	if order.State() != noapay.StateUnderReview || order.CallbackURL == "" {
		t.Fatalf("order = %+v", order)
	}
	me, err := client.Me(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if me.Label != "shop" || !me.IsActive || me.Stats.ConfirmedCount != 2 {
		t.Fatalf("me = %+v", me)
	}
}

func TestCreateInvoiceAPIError(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"success":false,"data":null,"error":"no card","error_code":"NO_OWNER_CARDS"}`)
	})
	_, err := client.CreateWebsiteInvoice(context.Background(), 10000, "o-1", "https://shop.example.com/return")
	if !noapay.IsCode(err, noapay.CodeNoOwnerCards) {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateRequestValidation(t *testing.T) {
	bad := CreateRequest{PaymentChannel: "telegram"}
	if err := bad.Validate(); err == nil {
		t.Fatal("invalid channel accepted")
	}
	zero := int64(0)
	if err := (CreateRequest{Amount: &zero}).Validate(); err == nil {
		t.Fatal("zero amount accepted")
	}
	if err := WebsiteInvoiceRequest(1000, "o-1", "https://shop.example.com/r").Validate(); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
}

func TestGetInvoiceError(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"success":false,"data":null,"error":"not found","error_code":"INVOICE_NOT_FOUND"}`)
	})
	_, err := client.GetInvoice(context.Background(), "missing")
	apiErr := noapay.AsAPIError(err)
	if apiErr == nil || !apiErr.IsNotFound() {
		t.Fatalf("err = %v", err)
	}
	if strings.TrimSpace(apiErr.Error()) == "" {
		t.Fatal("Error() must not be empty")
	}
}
