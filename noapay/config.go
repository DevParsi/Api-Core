package noapay

import (
	"errors"
	"os"
)

const DefaultBaseURL = "https://noapay.org"

type Config struct {
	BaseURL       string
	APIKey        string
	WebhookSecret string
	HTTPTimeout   int
}

func FromEnv() (*Config, error) {
	key := os.Getenv("NOAPAY_API_KEY")
	secret := os.Getenv("NOAPAY_WEBHOOK_SECRET")
	if key == "" {
		return nil, errors.New("noapay: NOAPAY_API_KEY is required")
	}
	if secret == "" {
		return nil, errors.New("noapay: NOAPAY_WEBHOOK_SECRET is required")
	}
	base := os.Getenv("NOAPAY_BASE_URL")
	if base == "" {
		base = DefaultBaseURL
	}
	return &Config{BaseURL: base, APIKey: key, WebhookSecret: secret}, nil
}

func (c *Config) TimeoutSeconds() int {
	if c.HTTPTimeout > 0 {
		return c.HTTPTimeout
	}
	return 20
}
