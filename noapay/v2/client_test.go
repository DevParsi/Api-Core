package v2

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DevParsi/bundle-kit/noapay/v2"
)

const testSecret = "test-webhook-secret-0123456789"

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	cfg := noapay.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.APIKey = "test-key"
	cfg.WebhookSecret = testSecret
	cfg.MaxRetries = -1
	client, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// signedServer rejects any request whose signature does not verify, then
// delegates to handler. Multipart bodies are signed as the empty string.
func signedServer(t *testing.T, handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			http.Error(w, "read", 400)
			return
		}
		signedBody := body
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			signedBody = nil
		}
		if err := VerifyRequestSignature(testSecret, r.Method, r.URL.RequestURI(), signedBody, r.Header, time.Now()); err != nil {
			t.Errorf("signature rejected for %s %s: %v", r.Method, r.URL.RequestURI(), err)
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"success":false,"error":"bad signature","error_code":"INVALID_SIGNATURE"}`)
			return
		}
		if r.Header.Get("X-API-Key") != "test-key" {
			t.Error("missing API key")
		}
		r.Body = io.NopCloser(strings.NewReader(string(body)))
		handler(w, r)
	}
}

const invoiceJSON = `{
	"id":"3f9c","external_ref":"order-1001","status":"awaiting_payment","raw_status":"pending","order":null,
	"amount":{"currency":"IRT","base_toman":150000,"unique_offset_toman":7,"total_toman":150007,"total_rial":1500070,"paid_toman":0,"remaining_toman":null,"remaining_rial":null,"exact_amount_required":true},
	"card":{"source":"platform","number":"6037991234561234","number_masked":"XXXX-XXXX-XXXX-1234","holder":"CARD HOLDER","bank":"…"},
	"validity":{"expires_at":"2026-01-01T12:00:00.000Z","expires_in_seconds":3599},
	"can_change_card":true,"card_change_retry_after":0,"customer":{"telegram_id":123456789},"metadata":null,
	"hosted_url":"https://noapay.org/checkout/3f9c","created_at":"…","updated_at":"…"
}`

func TestCapabilities(t *testing.T) {
	client := newTestClient(t, signedServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"success":true,"data":{"version":2,"enabled":true,"key_label":"bot","signing_required":true,"card_sources":["platform","own"],"own_card_allowed":false,"limits":{"requests_per_minute":100,"create_per_minute":20,"receipt_per_minute":10,"max_receipt_mb":10,"idempotency_key_max_chars":128,"signature_window_seconds":300}},"request_id":"r1","error":null,"error_code":null}`)
	}))
	caps, err := client.Capabilities(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !caps.Enabled || !caps.SigningRequired || caps.Limits.MaxReceiptMB != 10 {
		t.Fatalf("caps = %+v", caps)
	}
}

func TestCreateInvoiceSignsAndSendsIdempotency(t *testing.T) {
	amount := int64(150000)
	tgID := int64(123456789)
	client := newTestClient(t, signedServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v2/invoices" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Idempotency-Key"); got != "order-1001" {
			t.Errorf("Idempotency-Key = %q", got)
		}
		if nonce := r.Header.Get("X-Starbot-Nonce"); len(nonce) < 8 {
			t.Errorf("nonce = %q", nonce)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["amount_toman"] != float64(150000) || body["external_ref"] != "order-1001" {
			t.Errorf("body = %+v", body)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"success":true,"data":{"invoice":`+invoiceJSON+`,"reused_open_invoice":false},"error":null,"error_code":null}`)
	}))
	created, err := client.CreateInvoice(context.Background(), CreateRequest{
		UserTelegramID: &tgID,
		AmountToman:    &amount,
		ExternalRef:    "order-1001",
	}, "order-1001")
	if err != nil {
		t.Fatal(err)
	}
	inv := created.Invoice
	if inv.ID != "3f9c" || inv.Amount.TotalToman != noapay.TomanOf(150007) {
		t.Fatalf("invoice = %+v", inv)
	}
	if inv.Amount.TotalRial != 1500070 || inv.Card == nil || inv.Card.Number == "" {
		t.Fatal("amount or card missing")
	}
	if inv.State() != noapay.StatePending || !inv.IsOpen() {
		t.Fatalf("state = %s", inv.State())
	}
}

func TestGetListChangeCardCancel(t *testing.T) {
	client := newTestClient(t, signedServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/invoices/3f9c":
			_, _ = io.WriteString(w, `{"success":true,"data":{"invoice":`+invoiceJSON+`},"error":null,"error_code":null}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/invoices":
			if r.URL.Query().Get("external_ref") != "order-1001" || r.URL.Query().Get("open") != "1" || r.URL.Query().Get("limit") != "10" {
				t.Errorf("query = %s", r.URL.RawQuery)
			}
			_, _ = io.WriteString(w, `{"success":true,"data":{"invoices":[`+invoiceJSON+`]},"error":null,"error_code":null}`)
		case strings.HasSuffix(r.URL.Path, "/change-card"):
			_, _ = io.WriteString(w, `{"success":true,"data":{"invoice":`+invoiceJSON+`},"error":null,"error_code":null}`)
		case strings.HasSuffix(r.URL.Path, "/cancel"):
			_, _ = io.WriteString(w, `{"success":true,"data":{"invoice":`+invoiceJSON+`,"already_cancelled":false},"error":null,"error_code":null}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))

	inv, err := client.GetInvoice(context.Background(), "3f9c")
	if err != nil || inv.ID != "3f9c" {
		t.Fatalf("get: %v", err)
	}
	list, err := client.ListInvoices(context.Background(), ListParams{ExternalRef: "order-1001", Open: true, Limit: 10})
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v (%d)", err, len(list))
	}
	changed, err := client.ChangeCard(context.Background(), "3f9c")
	if err != nil || changed.ID != "3f9c" {
		t.Fatalf("change card: %v", err)
	}
	cancelled, err := client.CancelInvoice(context.Background(), "3f9c")
	if err != nil || cancelled.AlreadyCancelled {
		t.Fatalf("cancel: %v", err)
	}
}

func TestUploadReceiptMultipart(t *testing.T) {
	image := []byte("\xff\xd8\xff\xe0fake-jpeg-data")
	client := newTestClient(t, signedServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/invoices/3f9c/receipt" {
			t.Errorf("path = %s", r.URL.Path)
		}
		mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "multipart/form-data" {
			t.Fatalf("content type = %q", r.Header.Get("Content-Type"))
		}
		mr := multipart.NewReader(r.Body, params["boundary"])
		part, err := mr.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		if part.FormName() != "receipt" || part.FileName() != "receipt.jpg" {
			t.Errorf("part = %q %q", part.FormName(), part.FileName())
		}
		data, _ := io.ReadAll(part)
		if string(data) != string(image) {
			t.Errorf("uploaded data mismatch")
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"success":true,"data":{"invoice":`+invoiceJSON+`,"receipt":"submitted"},"error":null,"error_code":null}`)
	}))

	result, err := client.UploadReceipt(context.Background(), "3f9c", strings.NewReader(string(image)), "receipt.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if result.Receipt != "submitted" || result.Invoice.ID != "3f9c" {
		t.Fatalf("result = %+v", result)
	}
}

func TestUploadReceiptBase64(t *testing.T) {
	image := []byte("png-bytes")
	client := newTestClient(t, signedServer(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		decoded, err := base64.StdEncoding.DecodeString(body["receipt_base64"])
		if err != nil || string(decoded) != string(image) {
			t.Errorf("base64 receipt mismatch: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"success":true,"data":{"invoice":`+invoiceJSON+`,"receipt":"remaining"},"error":null,"error_code":null}`)
	}))
	result, err := client.UploadReceiptBase64(context.Background(), "3f9c", image)
	if err != nil {
		t.Fatal(err)
	}
	if result.Receipt != "remaining" {
		t.Fatalf("receipt = %q", result.Receipt)
	}
}

func TestSigningRejectedByServer(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"success":false,"data":null,"error":"bad signature","error_code":"INVALID_SIGNATURE"}`)
	})
	_, err := client.GetInvoice(context.Background(), "3f9c")
	if !noapay.IsCode(err, noapay.CodeInvalidSignature) {
		t.Fatalf("err = %v", err)
	}
}

func TestMissingSecret(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("request should not reach the server without a secret")
	}))
	defer srv.Close()
	cfg := noapay.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.APIKey = "test-key"
	client, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Capabilities(context.Background())
	if !noapay.IsCode(err, noapay.CodeSigningSecretMissing) {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateValidation(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("invalid request reached the server")
	})
	_, err := client.CreateInvoice(context.Background(), CreateRequest{}, "k-1")
	if !noapay.IsCode(err, noapay.CodeInvalidAmount) {
		t.Fatalf("err = %v", err)
	}
	amount := int64(1000)
	_, err = client.CreateInvoice(context.Background(), CreateRequest{AmountToman: &amount, ExternalRef: "bad ref!"}, "k-1")
	if !noapay.IsCode(err, noapay.CodeValidationError) {
		t.Fatalf("err = %v", err)
	}
	_, err = client.CreateInvoice(context.Background(), CreateRequest{AmountToman: &amount}, "bad key!")
	if !noapay.IsCode(err, noapay.CodeInvalidIdempotencyKey) {
		t.Fatalf("err = %v", err)
	}
}

func TestCanonicalString(t *testing.T) {
	got := CanonicalString("1767225600", "nonce1234", "post", "/api/v2/invoices?open=1", SHA256Hex([]byte("{}")))
	want := "1767225600\nnonce1234\nPOST\n/api/v2/invoices?open=1\n" + SHA256Hex([]byte("{}"))
	if got != want {
		t.Fatalf("canonical = %q", got)
	}
	if SHA256Hex(nil) != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Fatal("empty body hash mismatch")
	}
}

func TestVerifyRequestSignatureRejections(t *testing.T) {
	method := http.MethodGet
	path := "/api/v2/invoices"
	hdr := http.Header{}
	signHeaders, err := NewSigner(testSecret).SignHeaders(method, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range signHeaders {
		hdr.Set(k, v)
	}
	if err := VerifyRequestSignature(testSecret, method, path, nil, hdr, time.Now()); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	if err := VerifyRequestSignature(testSecret, method, "/api/v2/invoices?x=1", nil, hdr, time.Now()); err == nil {
		t.Fatal("signature accepted for a different path")
	}
	if err := VerifyRequestSignature(testSecret, method, path, nil, hdr, time.Now().Add(6*time.Minute)); err == nil {
		t.Fatal("stale signature accepted")
	}
	hdr.Set(HeaderNonce, "bad")
	if err := VerifyRequestSignature(testSecret, method, path, nil, hdr, time.Now()); err == nil {
		t.Fatal("bad nonce accepted")
	}
}
