// Unit tests for the checkout saga state machine: order construction
// invariants (total, currency, per-item shape) and legal transitions.
package order

import (
	"errors"
	"testing"
)

func line(sku string, qty int32, minor int64) Item {
	return Item{SKU: sku, Title: "Товар " + sku, Quantity: qty, UnitPrice: Money{MinorUnits: minor, Currency: "RUB"}}
}

func TestNewComputesTotalFromItems(t *testing.T) {
	o, err := New("o-1", "user-1", []Item{
		line("SKU-A", 2, 1000),
		{SKU: "SKU-B", Title: "Мышь", Quantity: 1, UnitPrice: Money{MinorUnits: 500, Currency: "RUB"}, DiscountPercent: 10},
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if o.Status != StatusPending {
		t.Fatalf("new order must be pending, got %s", o.Status)
	}
	if o.Total.MinorUnits != 2500 || o.Total.Currency != "RUB" {
		t.Fatalf("total mismatch: %+v", o.Total)
	}
}

func TestNewValidation(t *testing.T) {
	cases := []struct {
		name  string
		id    string
		items []Item
	}{
		{"empty id", "", []Item{line("SKU-A", 1, 100)}},
		{"no items", "o-1", nil},
		{"empty sku", "o-1", []Item{{SKU: "", Title: "Т", Quantity: 1, UnitPrice: Money{MinorUnits: 1, Currency: "RUB"}}}},
		{"empty title", "o-1", []Item{{SKU: "S", Title: "", Quantity: 1, UnitPrice: Money{MinorUnits: 1, Currency: "RUB"}}}},
		{"zero quantity", "o-1", []Item{line("SKU-A", 0, 100)}},
		{"negative quantity", "o-1", []Item{line("SKU-A", -1, 100)}},
		{"negative price", "o-1", []Item{{SKU: "S", Title: "Т", Quantity: 1, UnitPrice: Money{MinorUnits: -1, Currency: "RUB"}}}},
		{"bad currency", "o-1", []Item{{SKU: "S", Title: "Т", Quantity: 1, UnitPrice: Money{MinorUnits: 1, Currency: "rub"}}}},
		{"mixed currencies", "o-1", []Item{line("SKU-A", 1, 100), {SKU: "S2", Title: "Т2", Quantity: 1, UnitPrice: Money{MinorUnits: 1, Currency: "USD"}}}},
	}
	for _, tc := range cases {
		_, err := New(tc.id, "user-1", tc.items)
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: want ErrInvalid, got %v", tc.name, err)
		}
	}
}

func sagaOrder(t *testing.T) Order {
	t.Helper()
	o, err := New("o-1", "user-1", []Item{line("SKU-A", 1, 100)})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	return o
}

func TestSagaHappyPath(t *testing.T) {
	o := sagaOrder(t)
	if err := o.ToReserved(); err != nil {
		t.Fatalf("reserved: %v", err)
	}
	if o.Status != StatusReserved {
		t.Fatalf("want reserved, got %s", o.Status)
	}
	if err := o.ToPaid("tx-1"); err != nil {
		t.Fatalf("paid: %v", err)
	}
	if o.Status != StatusPaid || o.PaymentTxID != "tx-1" {
		t.Fatalf("want paid/tx-1, got %s/%s", o.Status, o.PaymentTxID)
	}
}

func TestSagaPaidDirectlyFromPending(t *testing.T) {
	o := sagaOrder(t)
	// The payments path may succeed before the reservation callback arrives.
	if err := o.ToPaid("tx-2"); err != nil {
		t.Fatalf("paid from pending: %v", err)
	}
}

func TestSagaCancelRecordsFailurePayload(t *testing.T) {
	o := sagaOrder(t)
	ins := []Insufficient{{SKU: "SKU-A", Requested: 2, Available: 1}}
	if err := o.ToReserved(); err != nil {
		t.Fatalf("reserved: %v", err)
	}
	if err := o.ToCancelled(FailureInsufficientStock, ins); err != nil {
		t.Fatalf("cancelled: %v", err)
	}
	if o.Status != StatusCancelled || o.FailureReason != FailureInsufficientStock || len(o.Insufficient) != 1 {
		t.Fatalf("cancel payload mismatch: %+v", o)
	}
}

func TestSagaFailedOnlyFromPending(t *testing.T) {
	o := sagaOrder(t)
	if err := o.ToFailed(FailurePaymentDeclined); err != nil {
		t.Fatalf("failed from pending: %v", err)
	}
}

func TestSagaTerminalStatesAreClosed(t *testing.T) {
	cases := []struct {
		name   string
		target func(o *Order) error
		from   func(o *Order)
	}{
		{"reserved from paid", func(o *Order) error { return o.ToReserved() }, func(o *Order) { _ = o.ToPaid("tx") }},
		{"paid from cancelled", func(o *Order) error { return o.ToPaid("tx") }, func(o *Order) { _ = o.ToCancelled(FailurePaymentDeclined, nil) }},
		{"cancelled from failed", func(o *Order) error { return o.ToCancelled(FailurePaymentDeclined, nil) }, func(o *Order) { _ = o.ToFailed(FailurePaymentDeclined) }},
		{"failed from reserved", func(o *Order) error { return o.ToFailed(FailurePaymentDeclined) }, func(o *Order) { _ = o.ToReserved() }},
		{"reserved from cancelled", func(o *Order) error { return o.ToReserved() }, func(o *Order) { _ = o.ToCancelled(FailurePaymentDeclined, nil) }},
	}
	for _, tc := range cases {
		o := sagaOrder(t)
		tc.from(&o)
		if err := tc.target(&o); !errors.Is(err, ErrTransition) {
			t.Fatalf("%s: want ErrTransition, got %v", tc.name, err)
		}
	}
}
