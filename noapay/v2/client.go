package v2

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"

	"github.com/DevParsi/bundle-kit/noapay/v2"
)

// Client calls the NoaPay API v2. Requests are signed with the key's webhook
// secret. It is safe for concurrent use.
type Client struct {
	core   *noapay.Client
	signer *Signer
}

// New creates a v2 client. The webhook secret from cfg is used for request
// signing; without it, signing fails with SIGNING_SECRET_MISSING.
func New(cfg *noapay.Config) (*Client, error) {
	core, err := noapay.New(cfg)
	if err != nil {
		return nil, err
	}
	return NewWith(core)
}

// NewWith shares an existing core client, reusing its transport and settings.
func NewWith(core *noapay.Client) (*Client, error) {
	if core == nil {
		return nil, errors.New("noapay/v2: nil core client")
	}
	return &Client{core: core, signer: NewSigner(core.Config().WebhookSecret)}, nil
}

// do signs and sends one request under /api/v2.
func (c *Client) do(ctx context.Context, req *noapay.Request) error {
	req.Path = "/api/v2" + req.Path
	req.Signer = c.signer
	_, err := c.core.Do(ctx, req)
	return err
}

func invalid(code, message string) error {
	return &noapay.APIError{Code: code, Message: message}
}

// Capabilities calls GET /api/v2. It works even when the custom gateway is
// disabled for the key.
func (c *Client) Capabilities(ctx context.Context) (*Capabilities, error) {
	var caps Capabilities
	if err := c.do(ctx, &noapay.Request{Method: http.MethodGet, Out: &caps}); err != nil {
		return nil, err
	}
	return &caps, nil
}

// CreateInvoice calls POST /api/v2/invoices.
//
// idempotencyKey makes retries safe: the same key with the same body returns
// the original response. Use your order id, for example "order-1001".
func (c *Client) CreateInvoice(ctx context.Context, req CreateRequest, idempotencyKey string) (*Created, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if err := ValidateIdempotencyKey(idempotencyKey); err != nil {
		return nil, err
	}
	var created Created
	err := c.do(ctx, &noapay.Request{
		Method:         http.MethodPost,
		Path:           "/invoices",
		JSON:           req,
		IdempotencyKey: idempotencyKey,
		Out:            &created,
	})
	if err != nil {
		return nil, err
	}
	return &created, nil
}

// GetInvoice calls GET /api/v2/invoices/{id}.
func (c *Client) GetInvoice(ctx context.Context, id string) (*Invoice, error) {
	if id == "" {
		return nil, invalid(noapay.CodeValidationError, "invoice id is required")
	}
	var out struct {
		Invoice Invoice `json:"invoice"`
	}
	if err := c.do(ctx, &noapay.Request{Method: http.MethodGet, Path: "/invoices/" + url.PathEscape(id), Out: &out}); err != nil {
		return nil, err
	}
	return &out.Invoice, nil
}

// ListInvoices calls GET /api/v2/invoices, newest first.
func (c *Client) ListInvoices(ctx context.Context, params ListParams) ([]Invoice, error) {
	path := "/invoices"
	if q := params.Values().Encode(); q != "" {
		path += "?" + q
	}
	var out struct {
		Invoices []Invoice `json:"invoices"`
	}
	if err := c.do(ctx, &noapay.Request{Method: http.MethodGet, Path: path, Out: &out}); err != nil {
		return nil, err
	}
	return out.Invoices, nil
}

// UploadReceipt uploads a receipt image (JPEG, PNG or WebP, at most 10 MB) as
// multipart/form-data. The signature covers the empty body, as the API
// requires for multipart uploads.
func (c *Client) UploadReceipt(ctx context.Context, id string, file io.Reader, filename string) (*ReceiptResult, error) {
	if file == nil {
		return nil, invalid(noapay.CodeNoFile, "receipt file is nil")
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxReceiptBytes+1))
	if err != nil {
		return nil, fmt.Errorf("noapay/v2: read receipt: %w", err)
	}
	return c.uploadReceipt(ctx, id, data, filename)
}

// UploadReceiptBytes uploads an in-memory receipt image.
func (c *Client) UploadReceiptBytes(ctx context.Context, id string, data []byte, filename string) (*ReceiptResult, error) {
	return c.uploadReceipt(ctx, id, data, filename)
}

func (c *Client) uploadReceipt(ctx context.Context, id string, data []byte, filename string) (*ReceiptResult, error) {
	if id == "" {
		return nil, invalid(noapay.CodeValidationError, "invoice id is required")
	}
	if len(data) == 0 {
		return nil, invalid(noapay.CodeNoFile, "receipt file is empty")
	}
	if len(data) > MaxReceiptBytes {
		return nil, invalid(noapay.CodeFileTooLarge, "receipt exceeds the 10 MB limit")
	}
	if filename == "" {
		filename = "receipt.jpg"
	}
	header, err := receiptHeader(filename)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreatePart(header)
	if err != nil {
		return nil, fmt.Errorf("noapay/v2: build multipart: %w", err)
	}
	if _, err := part.Write(data); err != nil {
		return nil, fmt.Errorf("noapay/v2: build multipart: %w", err)
	}
	contentType := writer.FormDataContentType()
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("noapay/v2: build multipart: %w", err)
	}
	var out ReceiptResult
	err = c.do(ctx, &noapay.Request{
		Method:      http.MethodPost,
		Path:        "/invoices/" + url.PathEscape(id) + "/receipt",
		Body:        buf.Bytes(),
		ContentType: contentType,
		Out:         &out,
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// UploadReceiptBase64 uploads a receipt as JSON {"receipt_base64": "…"}.
// The JSON body must stay within 1 MB.
func (c *Client) UploadReceiptBase64(ctx context.Context, id string, data []byte) (*ReceiptResult, error) {
	if id == "" {
		return nil, invalid(noapay.CodeValidationError, "invoice id is required")
	}
	if len(data) == 0 {
		return nil, invalid(noapay.CodeNoFile, "receipt file is empty")
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	if len(encoded)+len(`{"receipt_base64":""}`) > MaxBase64ReceiptBytes {
		return nil, invalid(noapay.CodeFileTooLarge, "base64 receipt body exceeds the 1 MB limit; use the multipart upload")
	}
	var out ReceiptResult
	err := c.do(ctx, &noapay.Request{
		Method: http.MethodPost,
		Path:   "/invoices/" + url.PathEscape(id) + "/receipt",
		JSON:   map[string]string{"receipt_base64": encoded},
		Out:    &out,
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ChangeCard requests a new card for an open invoice. Check
// Invoice.CanChangeCard and CardChangeRetryAfter first.
func (c *Client) ChangeCard(ctx context.Context, id string) (*Invoice, error) {
	if id == "" {
		return nil, invalid(noapay.CodeValidationError, "invoice id is required")
	}
	var out struct {
		Invoice Invoice `json:"invoice"`
	}
	if err := c.do(ctx, &noapay.Request{Method: http.MethodPost, Path: "/invoices/" + url.PathEscape(id) + "/change-card", Out: &out}); err != nil {
		return nil, err
	}
	return &out.Invoice, nil
}

// CancelInvoice cancels an open invoice. After a receipt has been uploaded the
// API answers INVOICE_NOT_CANCELLABLE.
func (c *Client) CancelInvoice(ctx context.Context, id string) (*CancelResult, error) {
	if id == "" {
		return nil, invalid(noapay.CodeValidationError, "invoice id is required")
	}
	var out CancelResult
	if err := c.do(ctx, &noapay.Request{Method: http.MethodPost, Path: "/invoices/" + url.PathEscape(id) + "/cancel", Out: &out}); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetState fetches the invoice and maps it to [noapay.State].
func (c *Client) GetState(ctx context.Context, id string) (noapay.State, *Invoice, error) {
	inv, err := c.GetInvoice(ctx, id)
	if err != nil {
		return noapay.StatePending, nil, err
	}
	return inv.State(), inv, nil
}

// receiptHeader builds the multipart headers without hand-rolled escaping:
// mime.FormatMediaType quotes filenames safely.
func receiptHeader(filename string) (textproto.MIMEHeader, error) {
	disposition := mime.FormatMediaType("form-data", map[string]string{
		"name":     "receipt",
		"filename": filename,
	})
	if disposition == "" {
		return nil, fmt.Errorf("noapay/v2: invalid receipt filename %q", filename)
	}
	return textproto.MIMEHeader{
		"Content-Disposition": {disposition},
		"Content-Type":        {ReceiptContentType(filename)},
	}, nil
}
