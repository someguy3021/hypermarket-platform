package grpcapi

// In-process gRPC test for the notifications primary adapter: the real
// feed service over an in-memory repo serves the admin/user listing wire.

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	notificationsv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/notifications/v1"
	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/domain/notification"
	"github.com/someguy3021/hypermarket-platform/services/notifications/internal/usecase/feed"
)

type memFeedRepo struct {
	items []notification.Notification
}

func (r *memFeedRepo) Insert(_ context.Context, n notification.Notification) (bool, error) {
	for _, it := range r.items {
		if it.OrderID == n.OrderID && it.EventType == n.EventType {
			return false, nil
		}
	}
	r.items = append(r.items, n)
	return true, nil
}

func (r *memFeedRepo) List(_ context.Context, _ feed.FeedQuery) ([]notification.Notification, string, error) {
	return r.items, "", nil
}

func bufconnFeedClient(t *testing.T) notificationsv1.NotificationsServiceClient {
	t.Helper()

	svc := feed.NewService(&memFeedRepo{})
	server := grpc.NewServer()
	notificationsv1.RegisterNotificationsServiceServer(server, NewServer(svc, slog.New(slog.NewTextHandler(io.Discard, nil))))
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
	return notificationsv1.NewNotificationsServiceClient(conn)
}

func TestBufconnFeedList(t *testing.T) {
	client := bufconnFeedClient(t)

	resp, err := client.ListNotifications(context.Background(), &notificationsv1.ListNotificationsRequest{
		PageSize: 10,
	})
	if err != nil {
		t.Fatalf("ListNotifications: %v", err)
	}
	// The empty feed answers a valid empty page.
	if resp.GetNotifications() != nil && len(resp.GetNotifications()) != 0 {
		t.Fatalf("fresh feed drifted: %v", resp.GetNotifications())
	}
}
