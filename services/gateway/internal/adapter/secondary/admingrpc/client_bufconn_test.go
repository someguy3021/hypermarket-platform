package admingrpc

// In-process wire tests for the gateway's admin client over bufconn: the
// AdminPort surface (orders, stock, notifications, campaigns, promotions)
// against the actual generated contract.

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	adminv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/admin/v1"
)

type stubServer struct {
	adminv1.UnimplementedAdminServiceServer
	clicksSeen bool
}

func (s *stubServer) ListOrders(_ context.Context, _ *adminv1.ListOrdersRequest) (*adminv1.ListOrdersResponse, error) {
	return &adminv1.ListOrdersResponse{NextPageToken: "tok"}, nil
}

func (s *stubServer) SetStock(_ context.Context, req *adminv1.SetStockRequest) (*adminv1.SetStockResponse, error) {
	if req.GetAvailable() < 0 {
		return nil, statusErrorInvalid()
	}
	return &adminv1.SetStockResponse{}, nil
}

func (s *stubServer) ListNotifications(_ context.Context, _ *adminv1.ListNotificationsRequest) (*adminv1.ListNotificationsResponse, error) {
	return &adminv1.ListNotificationsResponse{NextPageToken: "ntok"}, nil
}

func (s *stubServer) GetActivePromotions(_ context.Context, _ *adminv1.GetActivePromotionsRequest) (*adminv1.GetActivePromotionsResponse, error) {
	return &adminv1.GetActivePromotionsResponse{Promotions: []*adminv1.Promotion{{
		Sku: "HM-A", DiscountPercent: 15, CampaignId: "camp-1",
	}}}, nil
}

func (s *stubServer) CreateCampaign(_ context.Context, req *adminv1.CreateCampaignRequest) (*adminv1.CreateCampaignResponse, error) {
	return &adminv1.CreateCampaignResponse{Campaign: &adminv1.Campaign{
		Id: "camp-1", Name: req.GetName(), DiscountPercent: req.GetDiscountPercent(), Active: true,
	}}, nil
}

func (s *stubServer) ListCampaigns(_ context.Context, _ *adminv1.ListCampaignsRequest) (*adminv1.ListCampaignsResponse, error) {
	return &adminv1.ListCampaignsResponse{Campaigns: []*adminv1.Campaign{{
		Id: "camp-1", Name: "Акция", DiscountPercent: 15, Active: true,
	}}}, nil
}

func (s *stubServer) SetCampaignActive(_ context.Context, _ *adminv1.SetCampaignActiveRequest) (*adminv1.SetCampaignActiveResponse, error) {
	return &adminv1.SetCampaignActiveResponse{}, nil
}

func (s *stubServer) DeleteCampaign(_ context.Context, _ *adminv1.DeleteCampaignRequest) (*adminv1.DeleteCampaignResponse, error) {
	return &adminv1.DeleteCampaignResponse{}, nil
}

func statusErrorInvalid() error { return status.Error(codes.InvalidArgument, "negative stock") }

func clientOnStub(t *testing.T, stub *stubServer) *Client {
	t.Helper()

	server := grpc.NewServer()
	adminv1.RegisterAdminServiceServer(server, stub)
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

	return &Client{admin: adminv1.NewAdminServiceClient(conn), timeout: 5 * time.Second}
}

func TestWireAdminSurface(t *testing.T) {
	stub := &stubServer{}
	c := clientOnStub(t, stub)
	ctx := context.Background()

	if _, err := c.ListOrders(ctx, "", "", 10); err != nil {
		t.Fatalf("ListOrders: %v", err)
	}
	if err := c.SetStock(ctx, "HM-A", 42); err != nil {
		t.Fatalf("SetStock: %v", err)
	}
	if err := c.SetStock(ctx, "HM-A", -1); err == nil {
		t.Fatal("negative stock must error over the wire")
	}
	if _, err := c.ListNotifications(ctx, "", 10); err != nil {
		t.Fatalf("ListNotifications: %v", err)
	}
	promos, err := c.GetActivePromotions(ctx, []string{"HM-A"})
	if err != nil || len(promos) != 1 || promos[0].Sku != "HM-A" || promos[0].DiscountPercent != 15 {
		t.Fatalf("promotions drifted: %+v err=%v", promos, err)
	}
	created, err := c.CreateCampaign(ctx, "Акция", 15, []string{"HM-A"}, "", "")
	if err != nil || created.Id != "camp-1" || !created.Active {
		t.Fatalf("CreateCampaign: %+v err=%v", created, err)
	}
	list, err := c.ListCampaigns(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListCampaigns: %v", err)
	}
	if err := c.SetCampaignActive(ctx, "camp-1", false); err != nil {
		t.Fatalf("SetCampaignActive: %v", err)
	}
	if err := c.DeleteCampaign(ctx, "camp-1"); err != nil {
		t.Fatalf("DeleteCampaign: %v", err)
	}
}
