package v1

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/DevParsi/bundle-kit/noapay/v2"
)

func TestReconcile(t *testing.T) {
	var calls atomic.Int32
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		token := r.URL.Path[len("/api/v1/invoice/"):]
		switch token {
		case "paid-token":
			_, _ = io.WriteString(w, `{"success":true,"data":{"invoice_token":"paid-token","status":"completed","total_toman":"150007.00"},"error":null,"error_code":null}`)
		case "review-token":
			_, _ = io.WriteString(w, `{"success":true,"data":{"invoice_token":"review-token","status":"paid","total_toman":"250000.00"},"error":null,"error_code":null}`)
		case "wrong-total":
			_, _ = io.WriteString(w, `{"success":true,"data":{"invoice_token":"wrong-total","status":"confirmed","total_toman":"1.00"},"error":null,"error_code":null}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"success":false,"error":"not found","error_code":"INVOICE_NOT_FOUND"}`)
		}
	})

	paidTotal, _ := noapay.ParseToman("150007.00")
	reviewTotal, _ := noapay.ParseToman("250000.00")
	wrongTotal, _ := noapay.ParseToman("999.00")

	updates := client.Reconcile(context.Background(), []PendingOrder{
		{OrderID: "a", InvoiceToken: "paid-token", TotalToman: paidTotal, State: noapay.StatePending},
		{OrderID: "b", InvoiceToken: "review-token", TotalToman: reviewTotal, State: noapay.StatePending},
		{OrderID: "c", InvoiceToken: "wrong-total", TotalToman: wrongTotal, State: noapay.StatePending},
		{OrderID: "d", InvoiceToken: "missing", State: noapay.StatePending},
		{OrderID: "e", InvoiceToken: "paid-token", State: noapay.StatePaid}, // final: skipped
	})
	if len(updates) != 4 {
		t.Fatalf("updates = %d, want 4", len(updates))
	}
	if !updates[0].Paid || !updates[0].Changed || updates[0].State != noapay.StatePaid {
		t.Fatalf("paid update = %+v", updates[0])
	}
	if updates[1].Paid || updates[1].State != noapay.StateUnderReview {
		t.Fatalf(`v1 "paid" must reconcile to under review: %+v`, updates[1])
	}
	if !updates[2].AmountMismatch || updates[2].State != noapay.StatePending {
		t.Fatalf("mismatch update = %+v", updates[2])
	}
	if !errors.Is(updates[2].Err, ErrAmountMismatch) {
		t.Fatalf("err = %v", updates[2].Err)
	}
	if updates[3].Err == nil || !noapay.IsCode(updates[3].Err, noapay.CodeInvoiceNotFound) {
		t.Fatalf("missing invoice err = %v", updates[3].Err)
	}
	if calls.Load() != 4 {
		t.Fatalf("requested %d invoices, want 4", calls.Load())
	}
}
