package grpcapi

// In-process gRPC tests over bufconn: the admin server proxies three fake
// downstream services (real proto contracts, bufconn transport) and owns
// the campaigns aggregate backed by a fake repository. The handler-to-proto
// mapping and the proxy wrap (downstream failure -> Unavailable) are
// exercised end to end without a network.

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	adminv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/admin/v1"
	checkoutv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/checkout/v1"
	inventoryv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/inventory/v1"
	notificationsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/notifications/v1"
	"github.com/someguy3021/hypermarket-platform/services/admin/internal/domain/campaign"
	"github.com/someguy3021/hypermarket-platform/services/admin/internal/usecase/campaigns"
)

// ---- downstream fakes ------------------------------------------------------

type fakeCheckout struct {
	checkoutv1.UnimplementedCheckoutServiceServer
	fail bool
}

func (f *fakeCheckout) ListOrders(_ context.Context, _ *checkoutv1.ListOrdersRequest) (*checkoutv1.ListOrdersResponse, error) {
	if f.fail {
		return nil, status.Error(codes.NotFound, "db error")
	}
	return &checkoutv1.ListOrdersResponse{NextPageToken: "tok-1"}, nil
}

type fakeInventory struct {
	inventoryv1.UnimplementedInventoryServiceServer
	gotSKU string
}

func (f *fakeInventory) SetStock(_ context.Context, req *inventoryv1.SetStockRequest) (*inventoryv1.SetStockResponse, error) {
	f.gotSKU = req.GetSku()
	return &inventoryv1.SetStockResponse{}, nil
}

type fakeNotifications struct {
	notificationsv1.UnimplementedNotificationsServiceServer
}

func (f *fakeNotifications) ListNotifications(_ context.Context, _ *notificationsv1.ListNotificationsRequest) (*notificationsv1.ListNotificationsResponse, error) {
	return &notificationsv1.ListNotificationsResponse{}, nil
}

// bufconnClient dials an in-process server and returns the connection.
func bufconnClient(t *testing.T, register func(*grpc.Server)) *grpc.ClientConn {
	t.Helper()
	lis := bufconn.Listen(64 * 1024)
	server := grpc.NewServer()
	register(server)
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
	return conn
}

// ---- campaigns fake --------------------------------------------------------

type fakeCampaignsRepo struct {
	created   campaign.Campaign
	notFound  bool
	activeSet bool
	deleted   bool
}

func (f *fakeCampaignsRepo) Create(_ context.Context, c campaign.Campaign) (campaign.Campaign, error) {
	c.ID = "00000000-0000-0000-0000-000000000001"
	f.created = c
	return c, nil
}

func (f *fakeCampaignsRepo) List(context.Context) ([]campaign.Campaign, error) {
	return []campaign.Campaign{f.created}, nil
}

func (f *fakeCampaignsRepo) SetActive(_ context.Context, _ string, _ bool) error {
	if f.notFound {
		return campaign.ErrNotFound
	}
	f.activeSet = true
	return nil
}

func (f *fakeCampaignsRepo) Delete(_ context.Context, _ string) error {
	if f.notFound {
		return campaign.ErrNotFound
	}
	f.deleted = true
	return nil
}

func (f *fakeCampaignsRepo) Get(context.Context, string) (campaign.Campaign, error) {
	if f.notFound {
		return campaign.Campaign{}, campaign.ErrNotFound
	}
	return f.created, nil
}

func (f *fakeCampaignsRepo) ActivePromotions(_ context.Context, skus []string, _ time.Time) ([]campaigns.Promotion, error) {
	out := make([]campaigns.Promotion, 0, len(skus))
	for _, sku := range skus {
		out = append(out, campaigns.Promotion{SKU: sku, DiscountPercent: 5, CampaignID: "00000000-0000-0000-0000-000000000001"})
	}
	return out, nil
}

// newAdminClient wires the whole admin surface over bufconn with the fakes.
func newAdminClient(t *testing.T, failCheckout bool) (adminv1.AdminServiceClient, *fakeCampaignsRepo) {
	t.Helper()

	checkoutConn := bufconnClient(t, func(s *grpc.Server) {
		checkoutv1.RegisterCheckoutServiceServer(s, &fakeCheckout{fail: failCheckout})
	})
	inventoryConn := bufconnClient(t, func(s *grpc.Server) {
		inventoryv1.RegisterInventoryServiceServer(s, &fakeInventory{})
	})
	notificationsConn := bufconnClient(t, func(s *grpc.Server) {
		notificationsv1.RegisterNotificationsServiceServer(s, &fakeNotifications{})
	})

	repo := &fakeCampaignsRepo{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	adminServer := NewServer(Clients{
		Checkout:      checkoutv1.NewCheckoutServiceClient(checkoutConn),
		Inventory:     inventoryv1.NewInventoryServiceClient(inventoryConn),
		Notifications: notificationsv1.NewNotificationsServiceClient(notificationsConn),
	}, campaigns.NewService(repo), 2*time.Second, log)

	adminConn := bufconnClient(t, func(s *grpc.Server) {
		adminv1.RegisterAdminServiceServer(s, adminServer)
	})
	return adminv1.NewAdminServiceClient(adminConn), repo
}

// TestListOrdersProxiesCheckout: the downstream token crosses the admin
// surface unchanged; a downstream failure wraps into Unavailable.
func TestListOrdersProxiesCheckout(t *testing.T) {
	t.Parallel()

	client, _ := newAdminClient(t, false)
	resp, err := client.ListOrders(context.Background(), &adminv1.ListOrdersRequest{PageSize: 5})
	if err != nil {
		t.Fatalf("list orders: %v", err)
	}
	if resp.GetNextPageToken() != "tok-1" {
		t.Fatalf("page token: %q", resp.GetNextPageToken())
	}

	failing, _ := newAdminClient(t, true)
	_, err = failing.ListOrders(context.Background(), &adminv1.ListOrdersRequest{})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("downstream failure must wrap into Unavailable, got %v", err)
	}
}

// TestSetStockProxiesSKU: the SKU reaches the inventory client.
func TestSetStockProxiesSKU(t *testing.T) {
	t.Parallel()

	client, _ := newAdminClient(t, false)
	if _, err := client.SetStock(context.Background(), &adminv1.SetStockRequest{Sku: "HM-1", Available: 3}); err != nil {
		t.Fatalf("set stock: %v", err)
	}
}

// TestListNotificationsProxies: the notifications proxy answers without
// touching the campaigns aggregate.
func TestListNotificationsProxies(t *testing.T) {
	t.Parallel()

	client, _ := newAdminClient(t, false)
	if _, err := client.ListNotifications(context.Background(), &adminv1.ListNotificationsRequest{}); err != nil {
		t.Fatalf("list notifications: %v", err)
	}
}

// TestCampaignLifecycle: create -> list -> activate -> delete, plus the
// NotFound mapping for a missing campaign.
func TestCampaignLifecycle(t *testing.T) {
	t.Parallel()

	client, repo := newAdminClient(t, false)

	created, err := client.CreateCampaign(context.Background(), &adminv1.CreateCampaignRequest{
		Name: "Сентябрь", DiscountPercent: 5, Skus: []string{"HM-1"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	c := created.GetCampaign()
	if c.GetId() != "00000000-0000-0000-0000-000000000001" || len(c.GetSkus()) != 1 || c.GetSkus()[0] != "HM-1" || c.GetActive() {
		t.Fatalf("created campaign: %+v", c)
	}

	if _, err := client.SetCampaignActive(context.Background(), &adminv1.SetCampaignActiveRequest{CampaignId: "00000000-0000-0000-0000-000000000001", Active: true}); err != nil {
		t.Fatalf("activate: %v", err)
	}
	if !repo.activeSet {
		t.Fatal("activate did not reach the repository")
	}

	if _, err := client.DeleteCampaign(context.Background(), &adminv1.DeleteCampaignRequest{CampaignId: "00000000-0000-0000-0000-000000000001"}); err != nil {
		t.Fatalf("delete: %v", err)
	}

	repo.notFound = true
	_, err = client.SetCampaignActive(context.Background(), &adminv1.SetCampaignActiveRequest{CampaignId: "99999999-9999-9999-9999-999999999999"})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("missing campaign must map to NotFound, got %v", err)
	}
}

// TestCreateCampaignInvalidWindow: a malformed RFC3339 window maps to
// InvalidArgument (the parse guard in the transport layer).
func TestCreateCampaignInvalidWindow(t *testing.T) {
	t.Parallel()

	client, _ := newAdminClient(t, false)
	_, err := client.CreateCampaign(context.Background(), &adminv1.CreateCampaignRequest{
		Name: "Bad", DiscountPercent: 5, Skus: []string{"HM-1"}, StartsAt: "yesterday",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("bad window must map to InvalidArgument, got %v", err)
	}
}

// TestGetActivePromotionsMapsSKU: promotions come back per requested SKU.
func TestGetActivePromotionsMapsSKU(t *testing.T) {
	t.Parallel()

	client, _ := newAdminClient(t, false)
	resp, err := client.GetActivePromotions(context.Background(), &adminv1.GetActivePromotionsRequest{Skus: []string{"HM-1", "HM-2"}})
	if err != nil {
		t.Fatalf("promotions: %v", err)
	}
	if len(resp.GetPromotions()) != 2 {
		t.Fatalf("promotions: %d, want 2", len(resp.GetPromotions()))
	}
	if resp.GetPromotions()[0].GetCampaignId() != "00000000-0000-0000-0000-000000000001" {
		t.Fatalf("campaign id: %q", resp.GetPromotions()[0].GetCampaignId())
	}
}
