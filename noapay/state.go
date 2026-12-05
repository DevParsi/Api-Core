package noapay

// State is the SDK's version-independent order state.
//
// It deliberately collapses the two API dialects: API v1 reports "paid" for a
// receipt that is still under review, while API v2 reports "paid" only after
// the payment is verified. Both map to the states below.
type State string

const (
	// StatePending means the invoice exists and the buyer has not paid yet.
	StatePending State = "pending"
	// StateUnderReview means a receipt was uploaded and is awaiting review.
	StateUnderReview State = "under_review"
	// StatePaid means the payment was verified. Fulfil the order exactly once.
	StatePaid State = "paid"
	// StateFailed means the receipt was rejected or the invoice expired.
	StateFailed State = "failed"
	// StateCancelled means the invoice was cancelled before payment.
	StateCancelled State = "cancelled"
)

// IsFinal reports whether the state will not change again without a new
// invoice (paid, failed and cancelled are final; pending and under_review are
// not).
func (s State) IsFinal() bool {
	return s == StatePaid || s == StateFailed || s == StateCancelled
}

// IsPaid reports whether the order may be fulfilled.
func (s State) IsPaid() bool { return s == StatePaid }

// String implements fmt.Stringer.
func (s State) String() string { return string(s) }
