// Integration tests for the oversell-prevention core. They need a real
// Postgres: set TEST_PG_DSN to enable (skipped otherwise).
//
//	TEST_PG_DSN=postgres://hm:hm-dev-password@localhost:5432/inventory?sslmode=disable \
//	    go test -race ./internal/adapter/secondary/postgres/ -run TestIntegration
package postgres

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/someguy3021/hypermarket-platform/services/inventory/internal/domain/stock"
	"github.com/someguy3021/hypermarket-platform/services/inventory/internal/usecase/reservation"
)

const testHotSKU = "HM-TEST-HOT"

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN is not set; integration test skipped")
	}
	return dsn
}

func newTestRepo(t *testing.T) *Repository {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testDSN(t))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return NewRepository(pool)
}

// oversellSeededRepo resets reservation/stock tables and seeds the hot SKU.
func oversellSeededRepo(t *testing.T, units int32) *Repository {
	t.Helper()
	repo := newTestRepo(t)
	ctx := context.Background()
	// Wipe only the test SKU and its reservations: the same database serves
	// the live stack, so seeded product stock must survive test runs.
	for _, q := range []string{
		`DELETE FROM reservation_items WHERE sku = 'HM-TEST-HOT'`,
		`DELETE FROM reservations`,
		`DELETE FROM stock WHERE sku = 'HM-TEST-HOT'`,
	} {
		if _, err := repo.pool.Exec(ctx, q); err != nil {
			t.Fatalf("reset: %v: %v", q, err)
		}
	}
	if err := repo.Upsert(ctx, testHotSKU, units); err != nil {
		t.Fatalf("seed hot sku: %v", err)
	}
	return repo
}

func items(sku string, qty int32) []stock.ItemQuantity {
	return []stock.ItemQuantity{{SKU: sku, Quantity: qty}}
}

func TestIntegrationOversellSingleUnit(t *testing.T) {
	repo := oversellSeededRepo(t, 1)
	svc := reservation.NewService(repo)
	ctx := context.Background()

	const contenders = 40
	var wg sync.WaitGroup
	var successes, insufficient atomic.Int32
	var winner atomic.Value
	start := time.Now()

	for i := range contenders {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			orderID := fmt.Sprintf("11111111-1111-1111-1111-%012d", i)
			res, err := svc.Reserve(ctx, reservation.ReserveCmd{
				OrderID: orderID,
				Items:   items(testHotSKU, 1),
			})
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if res.ReservationID != "" {
				successes.Add(1)
				winner.Store(orderID) // Release takes the order id, not the reservation id
			} else {
				insufficient.Add(1)
			}
		}(i)
	}
	wg.Wait()
	t.Logf("40 contenders on 1 unit resolved in %v", time.Since(start))

	if got := successes.Load(); got != 1 {
		t.Fatalf("oversell: want exactly 1 success, got %d", got)
	}
	if got := insufficient.Load(); got != contenders-1 {
		t.Fatalf("want %d insufficient outcomes, got %d", contenders-1, got)
	}

	// Compensation flow: release the winner first (the unit it holds is what
	// the next reservations need), then reserve -> release -> reserve again
	// must all succeed on the freed unit.
	winnerID, _ := winner.Load().(string)
	if winnerID == "" {
		t.Fatal("race winner id missing")
	}
	if released, err := svc.Release(ctx, winnerID); err != nil || !released {
		t.Fatalf("release race winner: released=%v err=%v", released, err)
	}
	const orderB = "22222222-2222-2222-2222-222222222222"
	res, err := svc.Reserve(ctx, reservation.ReserveCmd{OrderID: orderB, Items: items(testHotSKU, 1)})
	if err != nil || res.ReservationID == "" {
		t.Fatalf("re-reserve setup: res=%+v err=%v", res, err)
	}
	released, err := svc.Release(ctx, orderB)
	if err != nil || !released {
		t.Fatalf("release: released=%v err=%v", released, err)
	}
	// Second release is an idempotent no-op.
	if released, err := svc.Release(ctx, orderB); err != nil || released {
		t.Fatalf("double release must be a no-op: released=%v err=%v", released, err)
	}
	const orderC = "33333333-3333-3333-3333-333333333333"
	res, err = svc.Reserve(ctx, reservation.ReserveCmd{OrderID: orderC, Items: items(testHotSKU, 1)})
	if err != nil || res.ReservationID == "" {
		t.Fatalf("stock must be reservable again after release: res=%+v err=%v", res, err)
	}
}

func TestIntegrationReserveIdempotentUnderConcurrency(t *testing.T) {
	repo := oversellSeededRepo(t, 100)
	svc := reservation.NewService(repo)
	ctx := context.Background()

	const sameOrder = 10
	orderID := "44444444-4444-4444-4444-444444444444"
	ids := make(chan string, sameOrder)
	var wg sync.WaitGroup
	for range sameOrder {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := svc.Reserve(ctx, reservation.ReserveCmd{
				OrderID: orderID,
				Items:   items(testHotSKU, 2),
			})
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			ids <- res.ReservationID
		}()
	}
	wg.Wait()
	close(ids)

	seen := map[string]int{}
	for id := range ids {
		if id == "" {
			t.Fatal("empty reservation id")
		}
		seen[id]++
	}
	if len(seen) != 1 {
		t.Fatalf("concurrent same-order reserve produced %d distinct reservations: %v", len(seen), seen)
	}

	view, known, err := repo.Get(ctx, testHotSKU)
	if err != nil || !known {
		t.Fatalf("get stock: known=%v err=%v", known, err)
	}
	if view.Available != 98 || view.Reserved != 2 {
		t.Fatalf("stock drifted: %+v (want 98/2)", view)
	}
}
