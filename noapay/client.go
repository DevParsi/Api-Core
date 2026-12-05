package noapay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// maxResponseBytes bounds how much of a response body is buffered.
	maxResponseBytes = 4 << 20
	// maxRetryDelay caps server-requested and exponential backoff delays.
	maxRetryDelay = 10 * time.Second
)

// Signer adds the authentication headers of an API version. The v2 package
// implements it; API v1 needs none beyond X-API-Key.
//
// signedBody is the exact byte sequence the signature must cover. For
// multipart uploads the API expects the hash of the empty string, so the SDK
// passes nil in that case.
type Signer interface {
	SignHeaders(method, pathWithQuery string, signedBody []byte) (map[string]string, error)
}

// Request describes one call to the NoaPay API.
type Request struct {
	// Method is the HTTP method. Default: GET.
	Method string
	// Path is the API path, for example "/api/v1/invoice/create".
	Path string
	// Query holds the query parameters.
	Query url.Values
	// JSON is marshalled as the request body with Content-Type application/json.
	JSON any
	// Body is a raw request body, used instead of JSON (for example multipart).
	Body []byte
	// ContentType is the body's media type when Body is used.
	ContentType string
	// Headers are additional request headers.
	Headers map[string]string
	// IdempotencyKey sets the Idempotency-Key header (API v2 create).
	IdempotencyKey string
	// Signer adds request-signing headers (API v2). Optional.
	Signer Signer
	// Out receives the decoded `data` object when the call succeeds.
	Out any
	// RetryServerErrors also retries 5xx responses for non-GET methods. Only
	// enable it when a duplicate is safe (for example with an Idempotency-Key).
	RetryServerErrors bool
}

// Response is the HTTP envelope of a successful call.
type Response struct {
	StatusCode int
	Header     http.Header
	RequestID  string
	Data       json.RawMessage
	RateLimit  RateLimit
}

// Client is the transport shared by the v1 and v2 packages. It is safe for
// concurrent use.
type Client struct {
	cfg  *Config
	http *http.Client
	log  *slog.Logger
}

// New validates cfg and returns a client.
func New(cfg *Config) (*Client, error) {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	c := cfg.normalized()
	hc := c.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: c.HTTPTimeout}
	} else if hc.Timeout == 0 {
		cp := *hc
		cp.Timeout = c.HTTPTimeout
		hc = &cp
	}
	return &Client{cfg: c, http: hc, log: c.Logger}, nil
}

// Config returns a copy of the client configuration (secrets included; do not
// log it).
func (c *Client) Config() *Config {
	cp := *c.cfg
	return &cp
}

// Do performs the request, retrying 429 and retryable 5xx responses with
// backoff that honours Retry-After.
func (c *Client) Do(ctx context.Context, req *Request) (*Response, error) {
	if req == nil {
		return nil, errors.New("noapay: nil request")
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}
	if !strings.HasPrefix(req.Path, "/") {
		return nil, fmt.Errorf("noapay: path %q must start with /", req.Path)
	}

	body := req.Body
	if req.JSON != nil {
		raw, err := json.Marshal(req.JSON)
		if err != nil {
			return nil, fmt.Errorf("noapay: encode request body: %w", err)
		}
		body = raw
	}

	endpoint := c.cfg.BaseURL + req.Path
	if len(req.Query) > 0 {
		q := req.Query.Encode()
		if q != "" {
			if strings.Contains(endpoint, "?") {
				endpoint += "&" + q
			} else {
				endpoint += "?" + q
			}
		}
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("noapay: invalid request URL: %w", err)
	}
	requestURI := parsed.RequestURI()

	contentType := req.ContentType
	if req.JSON != nil && contentType == "" {
		contentType = "application/json"
	}

	attempts := 1 + c.cfg.MaxRetries
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			delay := retryDelay(attempt, lastErr)
			if err := sleepContext(ctx, delay); err != nil {
				return nil, err
			}
			c.logf(ctx, slog.LevelDebug, "retrying request", "method", method, "path", req.Path, "attempt", attempt+1, "delay", delay)
		}

		var reader io.Reader
		if body != nil {
			reader = bytes.NewReader(body)
		}
		httpReq, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
		if err != nil {
			return nil, fmt.Errorf("noapay: build request: %w", err)
		}
		httpReq.Header.Set("X-API-Key", c.cfg.APIKey)
		httpReq.Header.Set("Accept", "application/json")
		httpReq.Header.Set("User-Agent", c.cfg.agent())
		if contentType != "" {
			httpReq.Header.Set("Content-Type", contentType)
		}
		if req.IdempotencyKey != "" {
			httpReq.Header.Set("Idempotency-Key", req.IdempotencyKey)
		}
		for k, v := range req.Headers {
			httpReq.Header.Set(k, v)
		}
		if req.Signer != nil {
			// API v2 signs the empty string for multipart uploads.
			signedBody := body
			if strings.HasPrefix(strings.ToLower(contentType), "multipart/") {
				signedBody = nil
			}
			signHeaders, err := req.Signer.SignHeaders(method, requestURI, signedBody)
			if err != nil {
				return nil, err
			}
			for k, v := range signHeaders {
				httpReq.Header.Set(k, v)
			}
		}

		resp, err := c.http.Do(httpReq)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			lastErr = &TransportError{OP: method + " " + req.Path, Err: err}
			if attempt+1 < attempts && (method == http.MethodGet || method == http.MethodHead || req.RetryServerErrors || req.IdempotencyKey != "") {
				continue
			}
			return nil, lastErr
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
		resp.Body.Close()
		if readErr != nil {
			return nil, &TransportError{OP: method + " " + req.Path, Err: readErr}
		}
		if len(raw) > maxResponseBytes {
			return nil, &APIError{
				StatusCode: resp.StatusCode,
				Code:       CodeInvalidResponse,
				Message:    "response body exceeds the 4 MiB limit",
				Header:     resp.Header,
			}
		}
		if resp.StatusCode == http.StatusNoContent || len(bytes.TrimSpace(raw)) == 0 {
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return &Response{
					StatusCode: resp.StatusCode,
					Header:     resp.Header,
					RequestID:  resp.Header.Get("X-Request-Id"),
					RateLimit:  parseRateLimit(resp.Header),
				}, nil
			}
			lastErr = &APIError{StatusCode: resp.StatusCode, Code: CodeInvalidResponse, Message: "empty response body", Header: resp.Header}
			if attempt+1 < attempts && shouldRetry(resp.StatusCode, method, req) {
				continue
			}
			return nil, lastErr
		}

		var env Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			apiErr := &APIError{
				StatusCode: resp.StatusCode,
				Code:       CodeInvalidResponse,
				Message:    "response is not a NoaPay envelope: " + snippet(raw),
				Header:     resp.Header,
			}
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return nil, apiErr
			}
			lastErr = apiErr
			if attempt+1 < attempts && shouldRetry(resp.StatusCode, method, req) {
				continue
			}
			return nil, lastErr
		}

		requestID := env.RequestID
		if requestID == "" {
			requestID = resp.Header.Get("X-Request-Id")
		}

		if !env.Success || resp.StatusCode >= 400 {
			apiErr := &APIError{
				StatusCode: resp.StatusCode,
				RequestID:  requestID,
				Data:       env.Data,
				Header:     resp.Header,
			}
			if env.ErrorCode != nil {
				apiErr.Code = *env.ErrorCode
			}
			if env.Error != nil {
				apiErr.Message = *env.Error
			}
			if apiErr.Code == "" {
				apiErr.Code = CodeServerError
			}
			apiErr.RetryAfter = retryAfterOf(env, resp.Header)
			lastErr = apiErr
			if attempt+1 < attempts && apiErr.IsRetryable() && shouldRetry(resp.StatusCode, method, req) {
				continue
			}
			return nil, apiErr
		}

		result := &Response{
			StatusCode: resp.StatusCode,
			Header:     resp.Header,
			RequestID:  requestID,
			Data:       env.Data,
			RateLimit:  parseRateLimit(resp.Header),
		}
		if req.Out != nil && len(env.Data) > 0 && !bytes.Equal(env.Data, []byte("null")) {
			if err := json.Unmarshal(env.Data, req.Out); err != nil {
				return nil, fmt.Errorf("noapay: decode response: %w", err)
			}
		}
		return result, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("noapay: request failed")
}

// shouldRetry decides whether a failed attempt may be repeated.
func shouldRetry(status int, method string, req *Request) bool {
	if status == http.StatusTooManyRequests {
		return true
	}
	if status >= 500 {
		return method == http.MethodGet || method == http.MethodHead || req.RetryServerErrors || req.IdempotencyKey != ""
	}
	return false
}

// retryDelay prefers the server's Retry-After, then exponential backoff.
func retryDelay(attempt int, err error) time.Duration {
	if apiErr := AsAPIError(err); apiErr != nil && apiErr.RetryAfter > 0 {
		return min(apiErr.RetryAfter, maxRetryDelay)
	}
	return min(250*time.Millisecond<<(attempt-1), maxRetryDelay)
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// retryAfterOf reads retry_after from the envelope (v1 top level, v2 inside
// data) or the Retry-After header.
func retryAfterOf(env Envelope, header http.Header) time.Duration {
	if secs, err := env.RetryAfter.Float64(); err == nil && secs > 0 {
		return time.Duration(secs * float64(time.Second))
	}
	var data struct {
		RetryAfter json.Number `json:"retry_after"`
	}
	if len(env.Data) > 0 {
		_ = json.Unmarshal(env.Data, &data)
		if secs, err := data.RetryAfter.Float64(); err == nil && secs > 0 {
			return time.Duration(secs * float64(time.Second))
		}
	}
	if ra := strings.TrimSpace(header.Get("Retry-After")); ra != "" {
		if secs, err := strconv.Atoi(ra); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
		if when, err := http.ParseTime(ra); err == nil {
			if d := time.Until(when); d > 0 {
				return d
			}
		}
	}
	return 0
}

func snippet(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	if s == "" {
		return "<empty>"
	}
	return s
}

func (c *Client) logf(ctx context.Context, level slog.Level, msg string, args ...any) {
	if c.log == nil {
		return
	}
	c.log.Log(ctx, level, msg, args...)
}
