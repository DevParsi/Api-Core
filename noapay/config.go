package noapay

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Version is the SDK version.
const Version = "2.0.0"

// Defaults used when a Config field is left at its zero value.
const (
	DefaultBaseURL    = "https://noapay.org"
	DefaultTimeout    = 20 * time.Second
	DefaultMaxRetries = 2
	DefaultUserAgent  = "noapay-go/" + Version
)

// Environment variables read by [FromEnv].
const (
	EnvAPIKey        = "NOAPAY_API_KEY"
	EnvWebhookSecret = "NOAPAY_WEBHOOK_SECRET"
	EnvBaseURL       = "NOAPAY_BASE_URL"
)

// Config holds the settings shared by both API versions.
//
// Only APIKey is required to call the API. WebhookSecret is required to verify
// webhooks and to sign API v2 requests: it is the key's webhook secret, used
// exactly as NoaPay shows it (a 64-character string — never hex-decoded).
type Config struct {
	// BaseURL is the API origin. Default: https://noapay.org
	BaseURL string
	// APIKey is the 64-character hex key from the NoaPay dashboard.
	APIKey string
	// WebhookSecret is the key's webhook secret, used as-is.
	WebhookSecret string
	// HTTPTimeout bounds each HTTP attempt. Default: 20s.
	HTTPTimeout time.Duration
	// MaxRetries is the number of automatic retries for 429 and retryable 5xx
	// responses. Default: 2. Set -1 to disable retries.
	MaxRetries int
	// UserAgent overrides the User-Agent header.
	UserAgent string
	// HTTPClient replaces the default client. Its Timeout is left untouched if
	// it is already set; HTTPTimeout is used otherwise.
	HTTPClient *http.Client
	// Logger receives retry and background-webhook diagnostics. Optional.
	Logger *slog.Logger
}

// DefaultConfig returns a Config with the documented defaults filled in.
func DefaultConfig() *Config {
	return &Config{
		BaseURL:     DefaultBaseURL,
		HTTPTimeout: DefaultTimeout,
		MaxRetries:  DefaultMaxRetries,
		UserAgent:   DefaultUserAgent,
	}
}

// FromEnv builds a Config from NOAPAY_API_KEY, NOAPAY_WEBHOOK_SECRET and the
// optional NOAPAY_BASE_URL. The API key is required; the webhook secret may be
// empty when the process only creates invoices, but webhook verification and
// v2 signing return a clear error without it.
func FromEnv() (*Config, error) {
	cfg := DefaultConfig()
	cfg.APIKey = strings.TrimSpace(os.Getenv(EnvAPIKey))
	cfg.WebhookSecret = strings.TrimSpace(os.Getenv(EnvWebhookSecret))
	if base := strings.TrimSpace(os.Getenv(EnvBaseURL)); base != "" {
		cfg.BaseURL = base
	}
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("noapay: %s is required", EnvAPIKey)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Validate checks the configuration before any request is made.
func (c *Config) Validate() error {
	if c == nil {
		return errors.New("noapay: nil config")
	}
	if strings.TrimSpace(c.APIKey) == "" {
		return fmt.Errorf("noapay: %s is empty", EnvAPIKey)
	}
	u, err := url.Parse(strings.TrimSpace(c.BaseURL))
	if err != nil {
		return fmt.Errorf("noapay: invalid base URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("noapay: base URL scheme must be http or https, got %q", u.Scheme)
	}
	if u.Host == "" {
		return errors.New("noapay: base URL has no host")
	}
	if c.WebhookSecret != "" && len(c.WebhookSecret) < 16 {
		return errors.New("noapay: webhook secret looks too short; use the value shown in the dashboard as-is")
	}
	return nil
}

func (c *Config) agent() string {
	if c != nil && c.UserAgent != "" {
		return c.UserAgent
	}
	return DefaultUserAgent
}

// normalized returns a defensive copy with defaults applied.
func (c *Config) normalized() *Config {
	cp := *c
	if strings.TrimSpace(cp.BaseURL) == "" {
		cp.BaseURL = DefaultBaseURL
	}
	cp.BaseURL = strings.TrimRight(strings.TrimSpace(cp.BaseURL), "/")
	cp.APIKey = strings.TrimSpace(cp.APIKey)
	if cp.HTTPTimeout <= 0 {
		cp.HTTPTimeout = DefaultTimeout
	}
	switch {
	case cp.MaxRetries < 0:
		cp.MaxRetries = 0
	case cp.MaxRetries == 0:
		cp.MaxRetries = DefaultMaxRetries
	}
	return &cp
}
