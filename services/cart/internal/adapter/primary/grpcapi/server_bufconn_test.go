package grpcapi

// In-process gRPC tests for the cart primary adapter: the real service
// (basket usecase over an in-memory repo) serves real client stubs over
// bufconn — add/set/remove/clear/merge ride the actual contract.

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	cartv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/cart/v1"
	"github.com/someguy3021/hypermarket-platform/services/cart/internal/domain/cart"
	"github.com/someguy3021/hypermarket-platform/services/cart/internal/usecase/cartbasket"
)

// memRepo is an in-memory cart store.
type memRepo struct {
	carts map[string]cart.Cart
}

func newMemRepo() *memRepo {
	return &memRepo{carts: map[string]cart.Cart{}}
}

func (r *memRepo) Load(_ context.Context, sessionID string) (cart.Cart, error) {
	// Same contract as redis: a missing cart comes back seeded with the
	// session id (the domain preserves it on every mutation).
	if c, ok := r.carts[sessionID]; ok {
		return c, nil
	}
	return cart.Cart{SessionID: sessionID}, nil
}

func (r *memRepo) Save(_ context.Context, c cart.Cart) error {
	// Кey by the cart's own SessionID — the same contract the redis repo uses.
	r.carts[c.SessionID] = c
	return nil
}

func (r *memRepo) Delete(_ context.Context, sessionID string) error {
	delete(r.carts, sessionID)
	return nil
}

func bufconnCartClient(t *testing.T) cartv1.CartServiceClient {
	t.Helper()

	svc := cartbasket.NewService(newMemRepo())
	server := grpc.NewServer()
	cartv1.RegisterCartServiceServer(server, NewServer(svc, slog.New(slog.NewTextHandler(io.Discard, nil))))
	lis := bufconn.Listen(64 * 1024)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(_ context.Context, _ string) (net.Conn, error) {
			return lis.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc client: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return cartv1.NewCartServiceClient(conn)
}

func TestBufconnCartFlow(t *testing.T) {
	client := bufconnCartClient(t)
	ctx := context.Background()

	// Add merges lines.
	if _, err := client.AddItem(ctx, &cartv1.AddItemRequest{
		SessionId: "s-1", Sku: "HM-A", Quantity: 2,
	}); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := client.AddItem(ctx, &cartv1.AddItemRequest{
		SessionId: "s-1", Sku: "HM-B", Quantity: 1,
	}); err != nil {
		t.Fatalf("add 2: %v", err)
	}

	got, err := client.GetCart(ctx, &cartv1.GetCartRequest{SessionId: "s-1"})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(got.GetCart().GetItems()) != 2 {
		t.Fatalf("cart drifted: %v", got.GetCart().GetItems())
	}

	// SetQuantity: 0 removes the line.
	if _, err := client.SetItemQuantity(ctx, &cartv1.SetItemQuantityRequest{
		SessionId: "s-1", Sku: "HM-B", Quantity: 0,
	}); err != nil {
		t.Fatalf("set qty 0: %v", err)
	}
	got, err = client.GetCart(ctx, &cartv1.GetCartRequest{SessionId: "s-1"})
	if err != nil {
		t.Fatalf("get after qty: %v", err)
	}
	if len(got.GetCart().GetItems()) != 1 {
		t.Fatalf("zero-qty remove drifted: %v", got.GetCart().GetItems())
	}

	// RemoveItem and ClearCart.
	if _, err := client.RemoveItem(ctx, &cartv1.RemoveItemRequest{SessionId: "s-1", Sku: "HM-A"}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := client.ClearCart(ctx, &cartv1.ClearCartRequest{SessionId: "s-1"}); err != nil {
		t.Fatalf("clear: %v", err)
	}

	// MergeCart answers with the merged cart.
	merged, err := client.MergeCart(ctx, &cartv1.MergeCartRequest{SessionId: "s-1", UserId: "u-1"})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	_ = merged.GetCart()
}
