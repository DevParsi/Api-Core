package v1

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/DevParsi/bundle-kit/noapay/v2"
)

// Client calls the NoaPay API v1. It is safe for concurrent use.
type Client struct {
	core *noapay.Client
}

// New creates a v1 client from a validated configuration.
func New(cfg *noapay.Config) (*Client, error) {
	core, err := noapay.New(cfg)
	if err != nil {
		return nil, err
	}
	return &Client{core: core}, nil
}

// NewWith shares an existing core client (and its transport) with the v1 API.
func NewWith(core *noapay.Client) (*Client, error) {
	if core == nil {
		return nil, errors.New("noapay/v1: nil core client")
	}
	return &Client{core: core}, nil
}

// CreateInvoice calls POST /api/v1/invoice/create.
//
// Persist InvoiceToken, TotalToman and ExpiresAt with your order, then redirect
// the buyer (HTTP 303) to PaymentURL exactly as returned.
func (c *Client) CreateInvoice(ctx context.Context, req CreateRequest) (*Invoice, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	var inv Invoice
	_, err := c.core.Do(ctx, &noapay.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/invoice/create",
		JSON:   req,
		Out:    &inv,
	})
	if err != nil {
		return nil, err
	}
	return &inv, nil
}

// CreateWebsiteInvoice is the common website flow: an amount in Toman, your
// order id as metadata, a return URL, payment_channel "web" and reuse false.
func (c *Client) CreateWebsiteInvoice(ctx context.Context, amountToman int64, orderID, returnURL string) (*Invoice, error) {
	return c.CreateInvoice(ctx, WebsiteInvoiceRequest(amountToman, orderID, returnURL))
}

// GetInvoice calls GET /api/v1/invoice/{token}. The token must belong to the
// same API key.
//
// Anything except "confirmed"/"completed" is not paid: treat "paid" as under
// review.
func (c *Client) GetInvoice(ctx context.Context, invoiceToken string) (*Invoice, error) {
	if invoiceToken == "" {
		return nil, &noapay.APIError{Code: noapay.CodeValidationError, Message: "invoice token is required"}
	}
	var inv Invoice
	_, err := c.core.Do(ctx, &noapay.Request{
		Method: http.MethodGet,
		Path:   "/api/v1/invoice/" + url.PathEscape(invoiceToken),
		Out:    &inv,
	})
	if err != nil {
		return nil, err
	}
	return &inv, nil
}

// GetState fetches the invoice and maps its status to [noapay.State]. Use it
// on the return page and in the reconcile job.
func (c *Client) GetState(ctx context.Context, invoiceToken string) (noapay.State, *Invoice, error) {
	inv, err := c.GetInvoice(ctx, invoiceToken)
	if err != nil {
		return noapay.StatePending, nil, err
	}
	return inv.State(), inv, nil
}

// ListOrders calls GET /api/v1/orders (invoices with an uploaded receipt).
func (c *Client) ListOrders(ctx context.Context, params OrdersParams) (*OrderList, error) {
	var list OrderList
	_, err := c.core.Do(ctx, &noapay.Request{
		Method: http.MethodGet,
		Path:   "/api/v1/orders",
		Query:  params.Values(),
		Out:    &list,
	})
	if err != nil {
		return nil, err
	}
	return &list, nil
}

// GetOrder calls GET /api/v1/orders/{order_code}.
func (c *Client) GetOrder(ctx context.Context, orderCode string) (*Order, error) {
	if orderCode == "" {
		return nil, &noapay.APIError{Code: noapay.CodeValidationError, Message: "order code is required"}
	}
	var order Order
	_, err := c.core.Do(ctx, &noapay.Request{
		Method: http.MethodGet,
		Path:   "/api/v1/orders/" + url.PathEscape(orderCode),
		Out:    &order,
	})
	if err != nil {
		return nil, err
	}
	return &order, nil
}

// Me calls GET /api/v1/me. Use it as a health check after configuring a key.
func (c *Client) Me(ctx context.Context) (*Me, error) {
	var me Me
	_, err := c.core.Do(ctx, &noapay.Request{
		Method: http.MethodGet,
		Path:   "/api/v1/me",
		Out:    &me,
	})
	if err != nil {
		return nil, err
	}
	return &me, nil
}
