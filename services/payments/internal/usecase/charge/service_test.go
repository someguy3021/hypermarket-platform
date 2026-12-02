package charge

import (
	"context"
	"errors"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/money"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/payment"
)

type fakeGateway struct {
	attempt func(ctx context.Context, orderID string) (GatewayResult, error)
	calls   int
}

func (f *fakeGateway) Attempt(ctx context.Context, orderID string, _ money.Money) (GatewayResult, error) {
	f.calls++
	return f.attempt(ctx, orderID)
}

type fakeRepo struct {
	store map[string]payment.Payment
	saves int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{store: map[string]payment.Payment{}}
}

func (f *fakeRepo) UpsertPending(_ context.Context, p payment.Payment) (payment.Payment, error) {
	if existing, ok := f.store[p.OrderID]; ok {
		return existing, nil
	}
	f.store[p.OrderID] = p
	return p, nil
}

func (f *fakeRepo) Save(_ context.Context, p payment.Payment) error {
	f.saves++
	f.store[p.OrderID] = p
	return nil
}

func (f *fakeRepo) Get(_ context.Context, orderID string) (payment.Payment, error) {
	p, ok := f.store[orderID]
	if !ok {
		return payment.Payment{}, payment.ErrNotFound
	}
	return p, nil
}

type fakeWebhook struct {
	delivered map[string]bool
	dupes     int
}

func (f *fakeWebhook) InsertDelivery(_ context.Context, deliveryID, _, _, _ string) (bool, error) {
	if f.delivered[deliveryID] {
		f.dupes++
		return false, nil
	}
	f.delivered[deliveryID] = true
	return true, nil
}

var rub100 = money.Money{MinorUnits: 10000, Currency: "RUB"}

func okGateway() *fakeGateway {
	return &fakeGateway{attempt: func(context.Context, string) (GatewayResult, error) {
		return GatewayResult{TxID: "gwtx-ok"}, nil
	}}
}

func TestChargeChargesExactlyOnce(t *testing.T) {
	t.Parallel()

	gw := okGateway()
	repo := newFakeRepo()
	svc := NewService(gw, repo, &fakeWebhook{delivered: map[string]bool{}})
	ctx := context.Background()

	first, err := svc.Charge(ctx, "11111111-1111-1111-1111-111111111111", rub100)
	if err != nil || first.Status != payment.StatusCharged {
		t.Fatalf("first charge: %+v err=%v", first, err)
	}
	calls := gw.calls

	second, err := svc.Charge(ctx, "11111111-1111-1111-1111-111111111111", rub100)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if second.TxID != first.TxID || second.Status != payment.StatusCharged {
		t.Fatalf("replay mismatch: %+v vs %+v", second, first)
	}
	if gw.calls != calls {
		t.Fatalf("replay hit the gateway (%d -> %d): double charge!", calls, gw.calls)
	}
}

func TestChargeRetriesTransportErrors(t *testing.T) {
	t.Parallel()

	failTwice := 0
	gw := &fakeGateway{attempt: func(context.Context, string) (GatewayResult, error) {
		if failTwice < 2 {
			failTwice++
			return GatewayResult{}, errors.New("timeout")
		}
		return GatewayResult{TxID: "gwtx-after-retry"}, nil
	}}
	svc := NewService(gw, newFakeRepo(), &fakeWebhook{delivered: map[string]bool{}})

	p, err := svc.Charge(context.Background(), "22222222-2222-2222-2222-222222222222", rub100)
	if err != nil {
		t.Fatalf("charge after retries: %v", err)
	}
	if p.Status != payment.StatusCharged || gw.calls != 3 {
		t.Fatalf("want charged on attempt 3, got %+v attempts=%d", p.Status, gw.calls)
	}
}

func TestChargeDeclineIsFinal(t *testing.T) {
	t.Parallel()

	gw := &fakeGateway{attempt: func(context.Context, string) (GatewayResult, error) {
		return GatewayResult{Declined: true}, nil
	}}
	svc := NewService(gw, newFakeRepo(), &fakeWebhook{delivered: map[string]bool{}})

	p, err := svc.Charge(context.Background(), "33333333-3333-3333-3333-333333333333", rub100)
	if err != nil {
		t.Fatalf("charge: %v", err)
	}
	if p.Status != payment.StatusDeclined || gw.calls != 1 {
		t.Fatalf("decline must not retry: %+v calls=%d", p, gw.calls)
	}
}

func TestChargeTransportExhaustedStaysPending(t *testing.T) {
	t.Parallel()

	gw := &fakeGateway{attempt: func(context.Context, string) (GatewayResult, error) {
		return GatewayResult{}, errors.New("gateway down")
	}}
	repo := newFakeRepo()
	svc := NewService(gw, repo, &fakeWebhook{delivered: map[string]bool{}})

	if _, err := svc.Charge(context.Background(), "44444444-4444-4444-4444-444444444444", rub100); !errors.Is(err, ErrGatewayDown) {
		t.Fatalf("want ErrGatewayDown, got %v", err)
	}
	// The payment stays pending: a later charge retries, never double-charges.
	p, err := repo.Get(context.Background(), "44444444-4444-4444-4444-444444444444")
	if err != nil || p.Status != payment.StatusPending {
		t.Fatalf("pending expected: %+v err=%v", p, err)
	}
}

func TestRefundOnlyCharged(t *testing.T) {
	t.Parallel()

	gw := okGateway()
	repo := newFakeRepo()
	svc := NewService(gw, repo, &fakeWebhook{delivered: map[string]bool{}})
	ctx := context.Background()
	orderID := "55555555-5555-5555-5555-555555555555"

	if _, err := svc.Charge(ctx, orderID, rub100); err != nil {
		t.Fatalf("charge: %v", err)
	}
	p, err := svc.Refund(ctx, orderID, "cancellation")
	if err != nil || p.Status != payment.StatusRefunded {
		t.Fatalf("refund: %+v err=%v", p, err)
	}
	if _, err := svc.Refund(ctx, orderID, "again"); !errors.Is(err, ErrAlreadyRefunded) {
		t.Fatalf("double refund: %v", err)
	}
}

func TestWebhookDeduplicatesAndMovesStatus(t *testing.T) {
	t.Parallel()

	gw := &fakeGateway{attempt: func(context.Context, string) (GatewayResult, error) {
		return GatewayResult{}, errors.New("gateway down") // charge never completes
	}}
	repo := newFakeRepo()
	hooks := &fakeWebhook{delivered: map[string]bool{}}
	svc := NewService(gw, repo, hooks)
	ctx := context.Background()
	orderID := "66666666-6666-6666-6666-666666666666"

	// The charge leaves the payment pending (gateway down), the async
	// webhook then completes it.
	if _, err := svc.Charge(ctx, orderID, rub100); err == nil {
		t.Fatal("expected gateway-down error")
	}
	inserted, err := svc.ApplyWebhook(ctx, "d-1", orderID, "charged", "gwtx-web")
	if err != nil || !inserted {
		t.Fatalf("webhook: inserted=%v err=%v", inserted, err)
	}
	inserted, err = svc.ApplyWebhook(ctx, "d-1", orderID, "charged", "gwtx-web")
	if err != nil || inserted {
		t.Fatalf("webhook replay must dedupe: inserted=%v err=%v", inserted, err)
	}
	p, _ := repo.Get(ctx, orderID)
	if p.Status != payment.StatusCharged || p.TxID != "gwtx-web" {
		t.Fatalf("webhook result: %+v", p)
	}
}
