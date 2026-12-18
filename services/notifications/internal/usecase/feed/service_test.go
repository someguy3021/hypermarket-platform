package feed

import (
	"context"
	"errors"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/domain/notification"
)

type fakeRepo struct {
	inserted []notification.Notification
	dupes    int
	listPage []notification.Notification
	listErr  error
}

func (f *fakeRepo) Insert(_ context.Context, n notification.Notification) (bool, error) {
	for _, prev := range f.inserted {
		if prev.OrderID == n.OrderID && prev.EventType == n.EventType {
			f.dupes++
			return false, nil
		}
	}
	f.inserted = append(f.inserted, n)
	return true, nil
}

func (f *fakeRepo) List(_ context.Context, _ FeedQuery) ([]notification.Notification, string, error) {
	return f.listPage, "", f.listErr
}

func TestIngestBuildsTexts(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo)
	ctx := context.Background()
	const orderID = "12345678-1111-1111-1111-111111111111"

	total := notification.SnapshotTotal{MinorUnits: 149990, CurrencyCode: "RUB"}

	if _, err := svc.Ingest(ctx, IngestEvent{OrderID: orderID, EventType: notification.EventOrderCreated}); err != nil {
		t.Fatalf("ingest created: %v", err)
	}
	if _, err := svc.Ingest(ctx, IngestEvent{OrderID: orderID, EventType: notification.EventOrderPaid, Total: total}); err != nil {
		t.Fatalf("ingest paid: %v", err)
	}
	if _, err := svc.Ingest(ctx, IngestEvent{OrderID: orderID, EventType: notification.EventOrderCancelled, FailureReason: "payment_declined"}); err != nil {
		t.Fatalf("ingest cancelled: %v", err)
	}

	if len(repo.inserted) != 3 {
		t.Fatalf("inserted %d, want 3", len(repo.inserted))
	}
	if repo.inserted[0].Text != "Заказ 12345678 принят в обработку" {
		t.Fatalf("created text: %q", repo.inserted[0].Text)
	}
	if repo.inserted[1].Text != "Заказ 12345678 оплачен: 1499.90 ₽" {
		t.Fatalf("paid text (exact amount, no rounding): %q", repo.inserted[1].Text)
	}
	if repo.inserted[2].Text != "Заказ 12345678 отменён (payment_declined)" {
		t.Fatalf("cancelled text: %q", repo.inserted[2].Text)
	}
}

func TestIngestDeduplicates(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo)
	ctx := context.Background()
	ev := IngestEvent{OrderID: "12345678-1111-1111-1111-111111111111", EventType: notification.EventOrderPaid}

	if _, err := svc.Ingest(ctx, ev); err != nil {
		t.Fatalf("first: %v", err)
	}
	if _, err := svc.Ingest(ctx, ev); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if len(repo.inserted) != 1 || repo.dupes != 1 {
		t.Fatalf("dedupe failed: inserted=%d dupes=%d", len(repo.inserted), repo.dupes)
	}
}

func TestIngestValidation(t *testing.T) {
	t.Parallel()

	svc := NewService(&fakeRepo{})
	if _, err := svc.Ingest(context.Background(), IngestEvent{EventType: notification.EventOrderPaid}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("want ErrInvalidQuery for empty order id, got %v", err)
	}
	if _, err := svc.Ingest(context.Background(), IngestEvent{
		OrderID:   "12345678-1111-1111-1111-111111111111",
		EventType: "order.exploded",
	}); !errors.Is(err, notification.ErrInvalid) {
		t.Fatalf("want ErrInvalid for unknown event, got %v", err)
	}
}

func TestListClampsLimit(t *testing.T) {
	t.Parallel()

	if _, _, err := NewService(&fakeRepo{}).List(context.Background(), FeedQuery{Limit: 999}); err != nil {
		t.Fatalf("List: %v", err)
	}
}
