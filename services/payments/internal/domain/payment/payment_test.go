// Unit tests for the payments state machine: construction invariants and
// the lifecycle pending → charged/declined → refunded.
package payment

import (
	"errors"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/money"
)

func TestNewValidation(t *testing.T) {
	if _, err := New("", money.Money{MinorUnits: 100, Currency: "RUB"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty order id: want ErrInvalid, got %v", err)
	}
	if _, err := New("o-1", money.Money{MinorUnits: -1, Currency: "RUB"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("negative amount: want ErrInvalid, got %v", err)
	}
	if _, err := New("o-1", money.Money{MinorUnits: 100, Currency: "rub"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad currency: want ErrInvalid, got %v", err)
	}
	p, err := New("o-1", money.Money{MinorUnits: 100, Currency: "RUB"})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if p.Status != StatusPending {
		t.Fatalf("new payment must be pending, got %s", p.Status)
	}
}

func chargedPayment(t *testing.T) Payment {
	t.Helper()
	p, err := New("o-1", money.Money{MinorUnits: 9900, Currency: "RUB"})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	p.CountAttempt()
	if err := p.MarkCharged("tx-1"); err != nil {
		t.Fatalf("charged: %v", err)
	}
	return p
}

func TestLifecycleCharge(t *testing.T) {
	p := chargedPayment(t)
	if p.Status != StatusCharged || p.TxID != "tx-1" || p.Attempts != 1 {
		t.Fatalf("charged payment mismatch: %+v", p)
	}
}

func TestLifecycleDecline(t *testing.T) {
	p, _ := New("o-1", money.Money{MinorUnits: 100, Currency: "RUB"})
	p.CountAttempt()
	p.CountAttempt()
	if err := p.MarkDeclined(); err != nil {
		t.Fatalf("declined: %v", err)
	}
	if p.Status != StatusDeclined || p.Attempts != 2 {
		t.Fatalf("declined payment mismatch: %+v", p)
	}
}

func TestRefundOnlyFromCharged(t *testing.T) {
	p, _ := New("o-1", money.Money{MinorUnits: 100, Currency: "RUB"})
	if err := p.MarkRefunded("buyer request"); !errors.Is(err, ErrTransition) {
		t.Fatalf("refund from pending: want ErrTransition, got %v", err)
	}

	p = chargedPayment(t)
	if err := p.MarkRefunded("buyer request"); err != nil {
		t.Fatalf("refund: %v", err)
	}
	if p.Status != StatusRefunded {
		t.Fatalf("want refunded, got %s", p.Status)
	}
	if p.TxID != "tx-1/refund:buyer request" {
		t.Fatalf("refund tx id mismatch: %s", p.TxID)
	}
}

func TestTerminalStatesAreClosed(t *testing.T) {
	p := chargedPayment(t)
	if err := p.MarkCharged("tx-2"); !errors.Is(err, ErrTransition) {
		t.Fatalf("recharge: want ErrTransition, got %v", err)
	}
	if err := p.MarkDeclined(); !errors.Is(err, ErrTransition) {
		t.Fatalf("decline after charge: want ErrTransition, got %v", err)
	}

	p, _ = New("o-1", money.Money{MinorUnits: 100, Currency: "RUB"})
	if err := p.MarkDeclined(); err != nil {
		t.Fatalf("declined: %v", err)
	}
	if err := p.MarkCharged("tx"); !errors.Is(err, ErrTransition) {
		t.Fatalf("charge after decline: want ErrTransition, got %v", err)
	}
	if err := p.MarkRefunded("r"); !errors.Is(err, ErrTransition) {
		t.Fatalf("refund from declined: want ErrTransition, got %v", err)
	}
}
