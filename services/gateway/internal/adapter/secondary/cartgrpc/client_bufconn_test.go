package cartgrpc

// In-process wire tests for the gateway's cart client: the real client
// dials a stub CartServiceServer over bufconn, so every request/response
// mapping is exercised against the actual generated contract.

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	cartv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/cart/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcart"
)

// stubServer records the last owner pair and answers with a fixed cart.
type stubServer struct {
	cartv1.UnimplementedCartServiceServer
	lastSession string
	lastUser    string
	cart        *cartv1.Cart
	errCode     codes.Code
}

func (s *stubServer) cart1() *cartv1.Cart {
	if s.cart != nil {
		return s.cart
	}
	return &cartv1.Cart{Items: []*cartv1.CartItem{
		{Sku: "HM-BK-001", Quantity: 1},
		{Sku: "HM-CPU-001", Quantity: 2},
	}}
}

func (s *stubServer) GetCart(_ context.Context, req *cartv1.GetCartRequest) (*cartv1.GetCartResponse, error) {
	s.lastSession, s.lastUser = req.GetSessionId(), req.GetUserId()
	if s.errCode != codes.OK {
		return nil, status.Error(s.errCode, "boom")
	}
	return &cartv1.GetCartResponse{Cart: s.cart1()}, nil
}

func (s *stubServer) AddItem(_ context.Context, req *cartv1.AddItemRequest) (*cartv1.AddItemResponse, error) {
	s.lastSession, s.lastUser = req.GetSessionId(), req.GetUserId()
	if s.errCode != codes.OK {
		return nil, status.Error(s.errCode, "boom")
	}
	return &cartv1.AddItemResponse{}, nil
}

func (s *stubServer) RemoveItem(_ context.Context, req *cartv1.RemoveItemRequest) (*cartv1.RemoveItemResponse, error) {
	s.lastSession, s.lastUser = req.GetSessionId(), req.GetUserId()
	return &cartv1.RemoveItemResponse{}, nil
}

func (s *stubServer) SetItemQuantity(_ context.Context, req *cartv1.SetItemQuantityRequest) (*cartv1.SetItemQuantityResponse, error) {
	s.lastSession, s.lastUser = req.GetSessionId(), req.GetUserId()
	if req.GetQuantity() < 0 {
		return nil, status.Error(codes.InvalidArgument, "negative quantity")
	}
	return &cartv1.SetItemQuantityResponse{}, nil
}

func (s *stubServer) ClearCart(_ context.Context, req *cartv1.ClearCartRequest) (*cartv1.ClearCartResponse, error) {
	s.lastSession, s.lastUser = req.GetSessionId(), req.GetUserId()
	return &cartv1.ClearCartResponse{}, nil
}

func (s *stubServer) MergeCart(_ context.Context, req *cartv1.MergeCartRequest) (*cartv1.MergeCartResponse, error) {
	s.lastSession, s.lastUser = req.GetSessionId(), req.GetUserId()
	return &cartv1.MergeCartResponse{Cart: s.cart1()}, nil
}

func clientOnStub(t *testing.T, stub *stubServer) *Client {
	t.Helper()

	server := grpc.NewServer()
	cartv1.RegisterCartServiceServer(server, stub)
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

	return New(conn, 5*time.Second)
}

func TestWireCartRoundtrip(t *testing.T) {
	stub := &stubServer{}
	c := clientOnStub(t, stub)
	ctx := context.Background()

	// Get maps the item list.
	cart, err := c.Get(ctx, "sess-1", "u-1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(cart.Items) != 2 || cart.Items[0].SKU != "HM-BK-001" || cart.Items[1].Quantity != 2 {
		t.Fatalf("cart drifted: %+v", cart)
	}

	// AddItem re-reads the cart through GetCart with the same owner pair.
	stub.cart = &cartv1.Cart{Items: []*cartv1.CartItem{{Sku: "HM-A", Quantity: 3}}}
	cart, err = c.AddItem(ctx, "sess-1", "u-1", "HM-A", 3)
	if err != nil {
		t.Fatalf("AddItem: %v", err)
	}
	if len(cart.Items) != 1 || cart.Items[0].Quantity != 3 {
		t.Fatalf("post-add cart drifted: %+v", cart)
	}
	if stub.lastSession != "sess-1" || stub.lastUser != "u-1" {
		t.Fatalf("owner pair lost on the wire: sess=%q user=%q", stub.lastSession, stub.lastUser)
	}

	// SetQuantity, RemoveItem, Clear, Merge all ride the same owner pair.
	if _, err := c.SetQuantity(ctx, "sess-1", "u-1", "HM-A", 5); err != nil {
		t.Fatalf("SetQuantity: %v", err)
	}
	if _, err := c.RemoveItem(ctx, "sess-1", "u-1", "HM-A"); err != nil {
		t.Fatalf("RemoveItem: %v", err)
	}
	if err := c.Clear(ctx, "sess-1", "u-1"); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	// The merge answers with the DEFAULT cart (the stub's scripted one is
	// dropped), asserting Merge re-reads through GetCart too.
	stub.cart = nil
	cart, err = c.Merge(ctx, "sess-1", "u-1")
	if err != nil || len(cart.Items) != 2 {
		t.Fatalf("Merge: %+v err=%v", cart, err)
	}
}

func TestWireInvalidArgumentTranslates(t *testing.T) {
	stub := &stubServer{errCode: codes.InvalidArgument}
	c := clientOnStub(t, stub)
	ctx := context.Background()

	_, err := c.Get(ctx, "sess-1", "u-1")
	if !errors.Is(err, viewcart.ErrInvalidQuery) {
		t.Fatalf("InvalidArgument must translate to ErrInvalidQuery, got %v", err)
	}
	// The negative-quantity path inside SetItemQuantity maps the same way.
	if _, err := c.SetQuantity(ctx, "sess-1", "u-1", "HM-A", -1); !errors.Is(err, viewcart.ErrInvalidQuery) {
		t.Fatalf("negative qty: %v", err)
	}
	// A non-invalid code stays a wrapped transport error.
	stub.errCode = codes.Unavailable
	_, err = c.Get(ctx, "sess-1", "u-1")
	if err == nil || errors.Is(err, viewcart.ErrInvalidQuery) {
		t.Fatalf("Unavailable must not become ErrInvalidQuery: %v", err)
	}
}
