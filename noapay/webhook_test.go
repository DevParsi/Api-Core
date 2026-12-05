package noapay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testSecret       = "noapay_test_secret_do_not_use"
	testVectorTS     = int64(1767225600)
	testVectorBody   = `{"event":"invoice.confirmed","invoice_token":"abc123","order_code":"ORD1","status":"confirmed","quantity":1,"stars_count":1,"total_toman":"100007.00","metadata":"order-1001","timestamp":"2026-01-01T00:00:00.000Z"}`
	testVectorHeader = "t=1767225600,v1=486e7c661484f3cc0fda57067cf52684114e62fdafc10bcdcc4612da445ceb35"
)

func sign(raw []byte, secret string, ts int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(ts, 10)))
	mac.Write([]byte("."))
	mac.Write(raw)
	return "t=" + strconv.FormatInt(ts, 10) + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerifySignatureSpecVector(t *testing.T) {
	raw := []byte(testVectorBody)
	if err := VerifySignature(raw, testVectorHeader, testSecret, time.Unix(testVectorTS, 0)); err != nil {
		t.Fatalf("spec vector rejected: %v", err)
	}
}

func TestVerifySignatureRejections(t *testing.T) {
	raw := []byte(testVectorBody)
	now := time.Unix(testVectorTS, 0)

	if err := VerifySignature(append(append([]byte(nil), raw...), ' '), testVectorHeader, testSecret, now); !errors.Is(err, ErrSignatureMismatch) {
		t.Fatalf("tampered body: got %v, want ErrSignatureMismatch", err)
	}
	if err := VerifySignature(raw, testVectorHeader, testSecret, now.Add(301*time.Second)); !errors.Is(err, ErrStaleTimestamp) {
		t.Fatalf("stale timestamp: got %v, want ErrStaleTimestamp", err)
	}
	if err := VerifySignature(raw, testVectorHeader, testSecret, now.Add(-301*time.Second)); !errors.Is(err, ErrStaleTimestamp) {
		t.Fatalf("future timestamp: got %v, want ErrStaleTimestamp", err)
	}
	if err := VerifySignature(raw, testVectorHeader, testSecret, now.Add(300*time.Second)); err != nil {
		t.Fatalf("boundary timestamp rejected: %v", err)
	}
	if err := VerifySignature(raw, testVectorHeader, "another-secret", now); !errors.Is(err, ErrSignatureMismatch) {
		t.Fatalf("wrong secret: got %v", err)
	}
	for _, bad := range []string{"", "t=1,v1=abc", "v1=" + testVectorHeader[len(testVectorHeader)-64:], "t=1767225600,v1=zz"} {
		if err := VerifySignature(raw, bad, testSecret, now); !errors.Is(err, ErrMalformedSignature) {
			t.Errorf("header %q: got %v, want ErrMalformedSignature", bad, err)
		}
	}
	if err := VerifySignature(raw, testVectorHeader, "", now); !errors.Is(err, ErrMissingSecret) {
		t.Fatalf("empty secret: got %v", err)
	}
}

func TestVerifyLegacySignature(t *testing.T) {
	raw := []byte(testVectorBody)
	mac := hmac.New(sha256.New, []byte(testSecret))
	mac.Write(raw)
	legacy := hex.EncodeToString(mac.Sum(nil))
	if err := VerifyLegacySignature(raw, legacy, testSecret); err != nil {
		t.Fatalf("legacy signature rejected: %v", err)
	}
	if err := VerifyLegacySignature(append(raw, ' '), legacy, testSecret); err == nil {
		t.Fatal("legacy signature accepted a tampered body")
	}
}

func TestParseEventHelpers(t *testing.T) {
	evt, err := ParseEvent([]byte(testVectorBody))
	if err != nil {
		t.Fatal(err)
	}
	if !evt.IsPaid() || evt.State() != StatePaid {
		t.Fatalf("confirmed event should be paid: %s / %s", evt.Event, evt.State())
	}
	if evt.MetadataString() != "order-1001" {
		t.Fatalf("metadata = %q", evt.MetadataString())
	}
	if evt.TotalToman != TomanOf(100007) {
		t.Fatalf("total_toman = %s", evt.TotalToman)
	}
	if evt.InvoiceTokenString() != "abc123" {
		t.Fatalf("invoice token = %q", evt.InvoiceTokenString())
	}

	receipt := Event{Event: "order.receipt_sent", Status: "receipt_sent"}
	if !receipt.IsReceiptSent() || receipt.IsPaid() || receipt.State() != StateUnderReview {
		t.Fatalf("receipt_sent mapped to %s", receipt.State())
	}
	completed := Event{Event: "invoice.completed", Status: "completed"}
	if !completed.IsPaid() {
		t.Fatal("invoice.completed must be paid")
	}
	rejected := Event{Event: "invoice.rejected", Status: "rejected"}
	if rejected.State() != StateFailed || !rejected.IsFailed() {
		t.Fatal("rejected should fail")
	}
	cancelled := Event{Event: "invoice.cancelled", Status: "expired"}
	if cancelled.State() != StateCancelled {
		t.Fatalf("cancelled mapped to %s", cancelled.State())
	}
	partial := Event{Event: "order.partial_payment", Status: "partial_payment"}
	if !partial.IsPartialPayment() || partial.State() != StateUnderReview {
		t.Fatal("partial payment should stay under review")
	}

	ping, err := ParseEvent([]byte(`{"event":"ping","invoice_token":null,"status":"test","metadata":{"test":true}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !ping.IsPing() || ping.MetadataString() != "" || ping.MetadataObject()["test"] != true {
		t.Fatal("ping event not recognised")
	}

	unknown, err := ParseEvent([]byte(`{"event":"invoice.confirmed","status":"confirmed","brand_new_field":{"x":1}}`))
	if err != nil {
		t.Fatalf("unknown fields must be ignored: %v", err)
	}
	if !unknown.IsPaid() {
		t.Fatal("event without extra fields should still be paid")
	}
}

func TestWebhookProcessDedupesAndDispatches(t *testing.T) {
	var handled atomic.Int32
	store := NewMemoryDeliveryStore(time.Hour)
	hook, err := NewWebhook(WebhookOptions{
		Secret:        testSecret,
		DeliveryStore: store,
		SyncEvents:    true,
		Now:           func() time.Time { return time.Unix(testVectorTS, 0) },
		OnEvent: func(context.Context, *Event) error {
			handled.Add(1)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(testVectorBody)
	hdr := http.Header{}
	hdr.Set("X-Starbot-Signature-V2", testVectorHeader)
	hdr.Set("X-Starbot-Delivery", "delivery-1")

	first := hook.Process(context.Background(), raw, hdr)
	if first.StatusCode != http.StatusOK || first.Duplicate || !first.Handled {
		t.Fatalf("first delivery: %+v", first)
	}
	second := hook.Process(context.Background(), raw, hdr)
	if second.StatusCode != http.StatusOK || !second.Duplicate {
		t.Fatalf("second delivery should be a duplicate: %+v", second)
	}
	if got := handled.Load(); got != 1 {
		t.Fatalf("handler ran %d times, want 1", got)
	}

	hdr.Set("X-Starbot-Delivery", "delivery-2")
	third := hook.Process(context.Background(), raw, hdr)
	if third.Duplicate || handled.Load() != 2 {
		t.Fatalf("third delivery not handled: %+v", third)
	}
}

func TestWebhookRejectsBadDelivery(t *testing.T) {
	hook, err := NewWebhook(WebhookOptions{Secret: testSecret, SyncEvents: true})
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(testVectorBody)

	bad := http.Header{}
	bad.Set("X-Starbot-Signature-V2", sign(raw, testSecret, time.Now().Unix()-1000))
	if res := hook.Process(context.Background(), raw, bad); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("stale: %d", res.StatusCode)
	}

	good := http.Header{}
	good.Set("X-Starbot-Signature-V2", sign(raw, testSecret, time.Now().Unix()))

	badJSON := []byte(`not json`)
	badJSONHeader := http.Header{}
	badJSONHeader.Set("X-Starbot-Signature-V2", sign(badJSON, testSecret, time.Now().Unix()))
	if res := hook.Process(context.Background(), badJSON, badJSONHeader); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid json: %d", res.StatusCode)
	}

	if res := hook.Process(context.Background(), bytes.Repeat([]byte("a"), 32), good); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("malformed body without signature: %d", res.StatusCode)
	}
}

func TestWebhookAcksPing(t *testing.T) {
	hook, err := NewWebhook(WebhookOptions{Secret: testSecret})
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"event":"ping","invoice_token":null,"metadata":{"test":true}}`)
	hdr := http.Header{}
	hdr.Set("X-Starbot-Signature-V2", sign(raw, testSecret, time.Now().Unix()))
	res := hook.Process(context.Background(), raw, hdr)
	if res.StatusCode != http.StatusOK || res.Event == nil || !res.Event.IsPing() {
		t.Fatalf("ping: %+v", res)
	}
}

func TestWebhookSyncFailureReleasesClaim(t *testing.T) {
	store := NewMemoryDeliveryStore(time.Hour)
	hook, err := NewWebhook(WebhookOptions{
		Secret:        testSecret,
		DeliveryStore: store,
		SyncEvents:    true,
		OnEvent: func(context.Context, *Event) error {
			return errors.New("database down")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(testVectorBody)
	hdr := http.Header{}
	hdr.Set("X-Starbot-Signature-V2", sign(raw, testSecret, time.Now().Unix()))
	hdr.Set("X-Starbot-Delivery", "delivery-3")
	res := hook.Process(context.Background(), raw, hdr)
	if res.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if store.Len() != 0 {
		t.Fatal("failed delivery should be released so a retry can be handled")
	}
}

func TestWebhookServeHTTP(t *testing.T) {
	hook, err := NewWebhook(WebhookOptions{Secret: testSecret, SyncEvents: true})
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(testVectorBody)
	req := httptest.NewRequest(http.MethodPost, "/noapay/webhook", bytes.NewReader(raw))
	req.Header.Set("X-Starbot-Signature-V2", sign(raw, testSecret, time.Now().Unix()))
	rec := httptest.NewRecorder()
	hook.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("handler response = %d %q", rec.Code, rec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "/noapay/webhook", nil)
	getRec := httptest.NewRecorder()
	hook.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d", getRec.Code)
	}
}

func TestWebhookBodyLimit(t *testing.T) {
	hook, err := NewWebhook(WebhookOptions{Secret: testSecret, MaxBodyBytes: 10})
	if err != nil {
		t.Fatal(err)
	}
	res := hook.Process(context.Background(), []byte(testVectorBody), http.Header{})
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d", res.StatusCode)
	}
}

func TestNewWebhookRequiresSecret(t *testing.T) {
	if _, err := NewWebhook(WebhookOptions{}); !errors.Is(err, ErrMissingSecret) {
		t.Fatalf("err = %v", err)
	}
}
