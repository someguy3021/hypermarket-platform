package notification

// Domain tests: event → notification shaping (the user-visible text),
// the payload-carrying paid message, the cancel fallback reason and the
// unknown-event/empty-order rejections.

import (
	"errors"
	"strings"
	"testing"
)

func TestFromEventShapesKnownEvents(t *testing.T) {
	// created: the id, no total.
	n, err := FromEvent("id-1", "o-c17f2", EventOrderCreated, SnapshotPayload{})
	if err != nil {
		t.Fatalf("created: %v", err)
	}
	if n.EventType != EventOrderCreated || n.OrderID != "o-c17f2" {
		t.Fatalf("meta drifted: %+v", n)
	}
	if !strings.Contains(n.Text, "принят") || !strings.Contains(n.Text, short("o-c17f2")) {
		t.Fatalf("created text drifted: %q", n.Text)
	}

	// paid: the total amount renders in the message.
	paid, err := FromEvent("id-2", "o-c17f2", EventOrderPaid, SnapshotPayload{
		Total: SnapshotTotal{MinorUnits: 149990},
	})
	if err != nil {
		t.Fatalf("paid: %v", err)
	}
	// The message states the exact amount: 1499.90 ₽, not a rounded 1500.
	if !strings.Contains(paid.Text, "оплачен") || !strings.Contains(paid.Text, "1499.90 ₽") {
		t.Fatalf("paid text drifted: %q", paid.Text)
	}
	whole, err := FromEvent("id-2b", "o-c17f2", EventOrderPaid, SnapshotPayload{
		Total: SnapshotTotal{MinorUnits: 149900},
	})
	if err != nil {
		t.Fatalf("whole-ruble paid: %v", err)
	}
	if !strings.Contains(whole.Text, "1499 ₽") {
		t.Fatalf("whole-ruble text drifted: %q", whole.Text)
	}

	// cancelled: the failure reason falls back when absent.
	cancelled, err := FromEvent("id-3", "o-c17f2", EventOrderCancelled, SnapshotPayload{})
	if err != nil {
		t.Fatalf("cancelled: %v", err)
	}
	if !strings.Contains(cancelled.Text, "без указания причины") {
		t.Fatalf("cancel fallback drifted: %q", cancelled.Text)
	}
	cancelled2, err := FromEvent("id-3", "o-c17f2", EventOrderCancelled, SnapshotPayload{
		FailureReason: "insufficient_stock",
	})
	if err != nil {
		t.Fatalf("cancelled2: %v", err)
	}
	if !strings.Contains(cancelled2.Text, "insufficient_stock") {
		t.Fatalf("cancel reason drifted: %q", cancelled2.Text)
	}
}

func TestFromEventRejections(t *testing.T) {
	// Unknown event type.
	if _, err := FromEvent("id-1", "o-1", "order.beamed", SnapshotPayload{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown event: %v", err)
	}
	// Empty order id.
	if _, err := FromEvent("id-1", "", EventOrderPaid, SnapshotPayload{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty order id: %v", err)
	}
}
