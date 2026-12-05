package noapay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func testConfig(baseURL string) *Config {
	cfg := DefaultConfig()
	cfg.BaseURL = baseURL
	cfg.APIKey = "test-api-key"
	cfg.WebhookSecret = "test-webhook-secret-0123456789"
	cfg.HTTPTimeout = 2 * time.Second
	cfg.MaxRetries = -1 // tests opt in explicitly
	return cfg
}

func TestClientSuccessAndHeaders(t *testing.T) {
	var gotKey, gotPath, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-API-Key")
		gotUA = r.Header.Get("User-Agent")
		gotPath = r.URL.RequestURI()
		w.Header().Set("RateLimit-Limit", "100")
		w.Header().Set("RateLimit-Remaining", "99")
		w.Header().Set("X-Request-Id", "req-1")
		_, _ = io.WriteString(w, `{"success":true,"data":{"invoice_token":"abc"},"error":null,"error_code":null}`)
	}))
	defer srv.Close()

	client, err := New(testConfig(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Token string `json:"invoice_token"`
	}
	resp, err := client.Do(context.Background(), &Request{
		Method: http.MethodGet,
		Path:   "/api/v1/invoice/abc",
		Query:  map[string][]string{"x": {"1"}},
		Out:    &out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Token != "abc" || resp.RequestID != "req-1" {
		t.Fatalf("decoded = %+v, response = %+v", out, resp)
	}
	if gotKey != "test-api-key" {
		t.Fatalf("X-API-Key = %q", gotKey)
	}
	if gotUA == "" || gotPath != "/api/v1/invoice/abc?x=1" {
		t.Fatalf("UA = %q, path = %q", gotUA, gotPath)
	}
	if resp.RateLimit.Limit != 100 || resp.RateLimit.Remaining != 99 {
		t.Fatalf("rate limit = %+v", resp.RateLimit)
	}
}

func TestClientErrorMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"success":false,"data":null,"error":"invalid key","error_code":"INVALID_API_KEY"}`)
	}))
	defer srv.Close()
	client, _ := New(testConfig(srv.URL))
	_, err := client.Do(context.Background(), &Request{Path: "/api/v1/me"})
	apiErr := AsAPIError(err)
	if apiErr == nil {
		t.Fatalf("err = %v", err)
	}
	if apiErr.StatusCode != 401 || apiErr.Code != CodeInvalidAPIKey || apiErr.Message != "invalid key" {
		t.Fatalf("apiErr = %+v", apiErr)
	}
	if !errors.Is(err, CodeError(CodeInvalidAPIKey)) {
		t.Fatal("errors.Is with CodeError should match")
	}
	if !IsCode(err, CodeInvalidAPIKey) || ErrorCode(err) != CodeInvalidAPIKey {
		t.Fatal("error code helpers failed")
	}
	if apiErr.IsRetryable() {
		t.Fatal("401 must not be retryable")
	}
}

func TestClientRetries429AndHonoursRetryAfter(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"success":false,"data":null,"error":"slow down","error_code":"RATE_LIMIT_EXCEEDED","retry_after":0.01}`)
			return
		}
		_, _ = io.WriteString(w, `{"success":true,"data":{"ok":true},"error":null,"error_code":null}`)
	}))
	defer srv.Close()

	cfg := testConfig(srv.URL)
	cfg.MaxRetries = 2
	client, _ := New(cfg)
	start := time.Now()
	var out struct {
		OK bool `json:"ok"`
	}
	if _, err := client.Do(context.Background(), &Request{Method: http.MethodPost, Path: "/api/v1/invoice/create", JSON: map[string]int{"amount": 1}, Out: &out}); err != nil {
		t.Fatal(err)
	}
	if attempts.Load() != 2 || !out.OK {
		t.Fatalf("attempts = %d, out = %+v", attempts.Load(), out)
	}
	if elapsed := time.Since(start); elapsed < 5*time.Millisecond {
		t.Fatalf("retry_after was ignored (elapsed %v)", elapsed)
	}
}

func TestClientRetryPolicyByMethod(t *testing.T) {
	t.Run("GET retries 5xx", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"success":false,"error":"boom","error_code":"SERVER_ERROR"}`)
		}))
		defer srv.Close()
		cfg := testConfig(srv.URL)
		cfg.MaxRetries = 1
		client, _ := New(cfg)
		if _, err := client.Do(context.Background(), &Request{Path: "/api/v1/me"}); err == nil {
			t.Fatal("expected an error")
		}
		if attempts.Load() != 2 {
			t.Fatalf("GET attempts = %d, want 2", attempts.Load())
		}
	})

	t.Run("POST does not retry 5xx without idempotency", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, `{"success":false,"error":"boom","error_code":"SERVER_ERROR"}`)
		}))
		defer srv.Close()
		cfg := testConfig(srv.URL)
		cfg.MaxRetries = 2
		client, _ := New(cfg)
		if _, err := client.Do(context.Background(), &Request{Method: http.MethodPost, Path: "/api/v1/invoice/create", JSON: map[string]int{"amount": 1}}); err == nil {
			t.Fatal("expected an error")
		}
		if attempts.Load() != 1 {
			t.Fatalf("POST attempts = %d, want 1", attempts.Load())
		}
	})

	t.Run("POST retries 5xx with retry flag", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, `{"success":false,"error":"boom","error_code":"SERVER_ERROR"}`)
		}))
		defer srv.Close()
		cfg := testConfig(srv.URL)
		cfg.MaxRetries = 1
		client, _ := New(cfg)
		_, _ = client.Do(context.Background(), &Request{Method: http.MethodPost, Path: "/x", JSON: map[string]int{"a": 1}, RetryServerErrors: true})
		if attempts.Load() != 2 {
			t.Fatalf("attempts = %d, want 2", attempts.Load())
		}
	})
}

func TestClientInvalidResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "<html>gateway</html>")
	}))
	defer srv.Close()
	client, _ := New(testConfig(srv.URL))
	_, err := client.Do(context.Background(), &Request{Path: "/api/v1/me"})
	if !IsCode(err, CodeInvalidResponse) {
		t.Fatalf("err = %v", err)
	}
}

func TestClientContextCancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = io.WriteString(w, `{"success":true,"data":{},"error":null,"error_code":null}`)
	}))
	defer srv.Close()
	client, _ := New(testConfig(srv.URL))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := client.Do(ctx, &Request{Path: "/api/v1/me"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigValidation(t *testing.T) {
	if _, err := New(&Config{APIKey: ""}); err == nil {
		t.Fatal("empty API key accepted")
	}
	if _, err := New(&Config{APIKey: "k", BaseURL: "ftp://noapay.org"}); err == nil {
		t.Fatal("ftp scheme accepted")
	}
	if _, err := New(&Config{APIKey: "k", BaseURL: "https://noapay.org"}); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}
