package noapay

import (
	"testing"
	"time"
)

func TestVerifyWebhookSpecVector(t *testing.T) {
	secret := "noapay_test_secret_do_not_use"
	ts := int64(1767225600)
	raw := []byte(`{"event":"invoice.confirmed","invoice_token":"abc123","order_code":"ORD1","status":"confirmed","quantity":1,"stars_count":1,"total_toman":"100007.00","metadata":"order-1001","timestamp":"2026-01-01T00:00:00.000Z"}`)
	hdr := "t=1767225600,v1=486e7c661484f3cc0fda57067cf52684114e62fdafc10bcdcc4612da445ceb35"
	if err := VerifyWebhook(raw, hdr, secret, time.Unix(ts, 0)); err != nil {
		t.Fatalf("vector failed: %v", err)
	}
	tampered := []byte(string(raw) + " ")
	if err := VerifyWebhook(tampered, hdr, secret, time.Unix(ts, 0)); err == nil {
		t.Fatal("tampered body accepted")
	}
	if err := VerifyWebhook(raw, hdr, secret, time.Unix(ts+301, 0)); err == nil {
		t.Fatal("stale timestamp accepted")
	}
}
