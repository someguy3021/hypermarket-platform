// Package notification is the notifications domain: an append-only feed of
// human-readable order events. Stdlib-only.
package notification

import (
	"errors"
	"fmt"
)

// Notification is one feed entry.
type Notification struct {
	ID        string
	OrderID   string
	EventType string
	Text      string
	CreatedAt string // RFC 3339
}

// Order event types this service understands.
const (
	EventOrderCreated   = "order.created"
	EventOrderPaid      = "order.paid"
	EventOrderCancelled = "order.cancelled"
)

var (
	// ErrNotFound means no notification matches the identifier.
	ErrNotFound = errors.New("notification: not found")
	// ErrInvalid signals malformed input.
	ErrInvalid = errors.New("notification: invalid")
)

// FromEvent builds the human-readable feed entry for one order event.
// Unknown event types are rejected: the consumer dead-letters them instead
// of inventing text.
func FromEvent(id, orderID, eventType string, payload SnapshotPayload) (Notification, error) {
	if orderID == "" {
		return Notification{}, fmt.Errorf("%w: order_id is required", ErrInvalid)
	}
	var text string
	switch eventType {
	case EventOrderCreated:
		text = fmt.Sprintf("Заказ %s принят в обработку", short(orderID))
	case EventOrderPaid:
		text = fmt.Sprintf("Заказ %s оплачен: %s", short(orderID), formatMinor(payload.Total))
	case EventOrderCancelled:
		reason := payload.FailureReason
		if reason == "" {
			reason = "без указания причины"
		}
		text = fmt.Sprintf("Заказ %s отменён (%s)", short(orderID), reason)
	default:
		return Notification{}, fmt.Errorf("%w: unknown event type %q", ErrInvalid, eventType)
	}
	return Notification{
		ID:        id,
		OrderID:   orderID,
		EventType: eventType,
		Text:      text,
	}, nil
}

// SnapshotPayload is the subset of the order event payload this domain needs.
type SnapshotPayload struct {
	Total         SnapshotTotal `json:"total"`
	FailureReason string        `json:"failure_reason"`
}

func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func formatMinor(total SnapshotTotal) string {
	return fmt.Sprintf("%.0f ₽", float64(total.MinorUnits)/100)
}
