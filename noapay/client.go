package noapay

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

type Client struct {
	cfg  *Config
	http *http.Client
}

func NewClient(cfg *Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: time.Duration(cfg.TimeoutSeconds()) * time.Second},
	}
}

func (c *Client) Do(ctx context.Context, method, path string, body any, extraHeaders map[string]string, out any) error {
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Key", c.cfg.APIKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	var env Envelope
	if err := json.Unmarshal(respBytes, &env); err != nil {
		return &APIError{StatusCode: resp.StatusCode, Code: "INVALID_RESPONSE", Message: string(respBytes)}
	}
	if !env.Success || resp.StatusCode >= 400 {
		msg, code := "", ""
		if env.Error != nil {
			msg = *env.Error
		}
		if env.ErrorCode != nil {
			code = *env.ErrorCode
		}
		return &APIError{StatusCode: resp.StatusCode, Code: code, Message: msg, Data: env.Data, RequestID: env.RequestID}
	}
	if out != nil && len(env.Data) > 0 {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}
