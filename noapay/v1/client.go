package v1

import (
	"context"

	"github.com/DevParsi/Api-Core/noapay"
)

type Client struct {
	core *noapay.Client
}

func New(cfg *noapay.Config) *Client {
	return &Client{core: noapay.NewClient(cfg)}
}

func (c *Client) CreateInvoice(ctx context.Context, req CreateRequest) (*Invoice, error) {
	var inv Invoice
	if err := c.core.Do(ctx, "POST", "/api/v1/invoice/create", req, nil, &inv); err != nil {
		return nil, err
	}
	return &inv, nil
}

func (c *Client) GetInvoice(ctx context.Context, token string) (*Invoice, error) {
	var inv Invoice
	if err := c.core.Do(ctx, "GET", "/api/v1/invoice/"+token, nil, nil, &inv); err != nil {
		return nil, err
	}
	return &inv, nil
}

func (c *Client) Me(ctx context.Context) (*MeResponse, error) {
	var me MeResponse
	if err := c.core.Do(ctx, "GET", "/api/v1/me", nil, nil, &me); err != nil {
		return nil, err
	}
	return &me, nil
}
