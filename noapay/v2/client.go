package v2

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/DevParsi/Api-Core/noapay"
)

type Client struct {
	cfg  *noapay.Config
	http *http.Client
}

func New(cfg *noapay.Config) *Client {
	t := cfg.HTTPTimeout
	if t == 0 {
		t = 20
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: time.Duration(t) * time.Second}}
}

func (c *Client) signedDo(ctx context.Context, method, pathWithQuery string, jsonBody any, bodyReader io.Reader, contentType string, extraHeaders map[string]string, out any) error {
	var raw []byte
	if jsonBody != nil {
		var err error
		raw, err = json.Marshal(jsonBody)
		if err != nil {
			return err
		}
	}
	fullPath := "/api/v2" + pathWithQuery
	ts := nowTS()
	nonce := newNonce()
	var signBody []byte
	if jsonBody != nil {
		signBody = raw
	}
	sig := buildSignature(c.cfg.WebhookSecret, ts, nonce, method, fullPath, signBody)

	var body io.Reader
	if jsonBody != nil {
		body = bytes.NewReader(raw)
	} else if bodyReader != nil {
		body = bodyReader
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+fullPath, body)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Key", c.cfg.APIKey)
	req.Header.Set("X-Starbot-Timestamp", ts)
	req.Header.Set("X-Starbot-Nonce", nonce)
	req.Header.Set("X-Starbot-Request-Signature", sig)
	if jsonBody != nil {
		req.Header.Set("Content-Type", "application/json")
	} else if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBytes, _ := io.ReadAll(resp.Body)

	var env noapay.Envelope
	if err := json.Unmarshal(respBytes, &env); err != nil {
		return &noapay.APIError{StatusCode: resp.StatusCode, Code: "INVALID_RESPONSE", Message: string(respBytes)}
	}
	if !env.Success || resp.StatusCode >= 400 {
		msg, code := "", ""
		if env.Error != nil {
			msg = *env.Error
		}
		if env.ErrorCode != nil {
			code = *env.ErrorCode
		}
		return &noapay.APIError{StatusCode: resp.StatusCode, Code: code, Message: msg, Data: env.Data, RequestID: env.RequestID}
	}
	if out != nil && len(env.Data) > 0 {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}

func (c *Client) Capabilities(ctx context.Context) (*Capabilities, error) {
	var caps Capabilities
	if err := c.signedDo(ctx, "GET", "", nil, nil, "", nil, &caps); err != nil {
		return nil, err
	}
	return &caps, nil
}

type createResponse struct {
	Invoice           Invoice `json:"invoice"`
	ReusedOpenInvoice bool    `json:"reused_open_invoice"`
}

func (c *Client) CreateInvoice(ctx context.Context, req CreateRequest, idempotencyKey string) (*Invoice, bool, error) {
	hdrs := map[string]string{}
	if idempotencyKey != "" {
		hdrs["Idempotency-Key"] = idempotencyKey
	}
	var resp createResponse
	if err := c.signedDo(ctx, "POST", "/invoices", req, nil, "", hdrs, &resp); err != nil {
		return nil, false, err
	}
	return &resp.Invoice, resp.ReusedOpenInvoice, nil
}

func (c *Client) GetInvoice(ctx context.Context, id string) (*Invoice, error) {
	var resp struct {
		Invoice Invoice `json:"invoice"`
	}
	if err := c.signedDo(ctx, "GET", "/invoices/"+id, nil, nil, "", nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Invoice, nil
}

func (c *Client) UploadReceipt(ctx context.Context, id string, file io.Reader, filename string) (*Invoice, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("receipt", filename)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(part, file); err != nil {
		return nil, err
	}
	ct := mw.FormDataContentType()
	if err := mw.Close(); err != nil {
		return nil, err
	}
	var resp struct {
		Invoice Invoice `json:"invoice"`
		Receipt string  `json:"receipt"`
	}
	if err := c.signedDo(ctx, "POST", "/invoices/"+id+"/receipt", nil, bytes.NewReader(buf.Bytes()), ct, nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Invoice, nil
}

func (c *Client) CancelInvoice(ctx context.Context, id string) (*Invoice, bool, error) {
	var resp struct {
		Invoice          Invoice `json:"invoice"`
		AlreadyCancelled bool    `json:"already_cancelled"`
	}
	if err := c.signedDo(ctx, "POST", "/invoices/"+id+"/cancel", nil, nil, "", nil, &resp); err != nil {
		return nil, false, err
	}
	return &resp.Invoice, resp.AlreadyCancelled, nil
}
