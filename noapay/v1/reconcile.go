package v1

import (
	"context"
	"errors"
	"fmt"

	"github.com/DevParsi/bundle-kit/noapay/v2"
)

// ErrAmountMismatch is reported when a fetched invoice's total does not match
// the amount stored with the order. Never mark such an order paid.
var ErrAmountMismatch = errors.New("noapay/v1: invoice total does not match the stored total")

// PendingOrder is the minimum an order needs for reconciliation.
type PendingOrder struct {
	// OrderID is your order identifier (used only in the result).
	OrderID string
	// InvoiceToken is the token saved when the invoice was created.
	InvoiceToken string
	// TotalToman is the exact total saved at creation. It is compared with the
	// fetched total, so a revived or reused invoice can never be mistaken for
	// this order.
	TotalToman noapay.Toman
	// State is your current order state. Final states are skipped.
	State noapay.State
}

// ReconcileUpdate reports what reconciliation found for one order.
type ReconcileUpdate struct {
	OrderID        string
	Previous       noapay.State
	State          noapay.State
	Invoice        *Invoice
	Paid           bool
	Changed        bool
	AmountMismatch bool
	Err            error
}

// Reconcile fetches the current state of pending orders whose webhook may have
// been missed and reports what changed. Paid, failed and cancelled orders are
// skipped because their state is final.
//
// Run it from a ticker, for example every 10 minutes:
//
//	ticker := time.NewTicker(10 * time.Minute)
//	for range ticker.C {
//	    for _, update := range client.Reconcile(ctx, pendingOrders()) {
//	        if update.Err != nil { log.Println(update.OrderID, update.Err); continue }
//	        if update.Changed { saveState(update.OrderID, update.State) }
//	        if update.Paid { fulfilOnce(update.OrderID) }
//	    }
//	}
//
// Reconcile is sequential to keep within the 100 requests/minute key limit.
func (c *Client) Reconcile(ctx context.Context, orders []PendingOrder) []ReconcileUpdate {
	updates := make([]ReconcileUpdate, 0, len(orders))
	for _, order := range orders {
		if order.State.IsFinal() {
			continue
		}
		update := ReconcileUpdate{OrderID: order.OrderID, Previous: order.State, State: order.State}
		if order.InvoiceToken == "" {
			update.Err = fmt.Errorf("noapay/v1: order %q has no invoice token", order.OrderID)
			updates = append(updates, update)
			continue
		}
		invoice, err := c.GetInvoice(ctx, order.InvoiceToken)
		if err != nil {
			update.Err = err
			updates = append(updates, update)
			continue
		}
		update.Invoice = invoice
		if !order.TotalToman.IsZero() && !invoice.TotalToman.Equal(order.TotalToman) {
			update.AmountMismatch = true
			update.Err = fmt.Errorf("%w: order %s stored %s, invoice %s reported %s",
				ErrAmountMismatch, order.OrderID, order.TotalToman, invoice.InvoiceToken, invoice.TotalToman)
			updates = append(updates, update)
			continue
		}
		update.State = invoice.State()
		update.Changed = update.State != order.State
		update.Paid = update.State == noapay.StatePaid && order.State != noapay.StatePaid
		updates = append(updates, update)
	}
	return updates
}
