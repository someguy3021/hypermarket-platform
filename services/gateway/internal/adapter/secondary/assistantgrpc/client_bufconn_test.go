package assistantgrpc

// In-process wire tests for the gateway's assistant client: the streaming
// Chat over bufconn — every event kind maps through the generated contract.

import (
	"context"
	"io"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	assistantv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/assistant/v1"
	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewassistant"
)

// stubServer streams a scripted sequence of every event kind.
type stubServer struct {
	assistantv1.UnimplementedAssistantServiceServer
	failStream bool
}

func statusStreamError() error { return status.Error(codes.Unavailable, "llm upstream down") }

func (s *stubServer) Chat(req *assistantv1.ChatRequest, stream assistantv1.AssistantService_ChatServer) error {
	if s.failStream {
		return statusStreamError()
	}
	if req.GetMessage() == "" {
		return statusStreamError()
	}
	events := []*assistantv1.ChatResponse{
		{Event: &assistantv1.ChatResponse_TierNotice{TierNotice: &assistantv1.TierNotice{
			Resolved: assistantv1.Tier_TIER_FAST, Reason: "fallback", Degraded: true,
		}}},
		{Event: &assistantv1.ChatResponse_TextDelta{TextDelta: &assistantv1.TextDelta{Text: "Возьмите "}}},
		{Event: &assistantv1.ChatResponse_TextDelta{TextDelta: &assistantv1.TextDelta{Text: "Astral R7"}}},
		{Event: &assistantv1.ChatResponse_ToolStarted{ToolStarted: &assistantv1.ToolTrace{Tool: "catalog_search", Summary: "поиск"}}},
		{Event: &assistantv1.ChatResponse_ToolFinished{ToolFinished: &assistantv1.ToolTrace{Tool: "catalog_search", Summary: "найдено 3"}}},
		{Event: &assistantv1.ChatResponse_ProductCards{ProductCards: &assistantv1.ProductCards{
			Products: []*catalogv1.Product{{
				Sku:   "HM-CPU-001",
				Title: "Процессор Astral R7",
				Price: &catalogv1.Money{MinorUnits: 2799000, CurrencyCode: "RUB"},
			}},
		}}},
		{Event: &assistantv1.ChatResponse_Done{Done: &assistantv1.Done{
			Usage: &assistantv1.Usage{TotalTokens: 120}, LatencyMs: 640,
			Resolved: assistantv1.Tier_TIER_FAST,
		}}},
	}
	for _, ev := range events {
		if err := stream.Send(ev); err != nil {
			return err
		}
	}
	return nil
}

func clientOnStub(t *testing.T, stub *stubServer) *Client {
	t.Helper()

	server := grpc.NewServer()
	assistantv1.RegisterAssistantServiceServer(server, stub)
	lis := bufconn.Listen(128 * 1024)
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

	return &Client{conn: conn, assistant: assistantv1.NewAssistantServiceClient(conn)}
}

func TestWireChatStreamsEveryEventKind(t *testing.T) {
	c := clientOnStub(t, &stubServer{})

	var events []viewassistant.Event
	err := c.Chat(context.Background(), viewassistant.ChatInput{
		SessionID: "s-1", Message: "Подскажи процессор", Tier: "fast",
	}, func(ev viewassistant.Event) { events = append(events, ev) })
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}

	if len(events) != 7 {
		t.Fatalf("expected 7 events, got %d: %+v", len(events), events)
	}

	// Tier notice mapping (resolved + degraded).
	if events[0].Kind != viewassistant.EventTierNotice ||
		events[0].TierResolved != "fast" || events[0].TierReason != "fallback" || !events[0].Degraded {
		t.Fatalf("tier event drifted: %+v", events[0])
	}
	// Text deltas concatenate into the answer.
	if events[1].Kind != viewassistant.EventTextDelta || events[1].Text != "Возьмите " ||
		events[2].Text != "Astral R7" {
		t.Fatalf("deltas drifted: %+v %+v", events[1], events[2])
	}
	// Tool trace start/finish.
	if events[3].Tool != "catalog_search" || events[3].Kind != viewassistant.EventToolStarted ||
		events[4].Kind != viewassistant.EventToolFinished || events[4].ToolSummary != "найдено 3" {
		t.Fatalf("tool events drifted: %+v %+v", events[3], events[4])
	}
	// Product cards carry the price mapping.
	if events[5].Kind != viewassistant.EventProductCards || len(events[5].Cards) != 1 ||
		events[5].Cards[0].SKU != "HM-CPU-001" || events[5].Cards[0].Price.MinorUnits != 2799000 {
		t.Fatalf("cards drifted: %+v", events[5])
	}
	// Done carries usage + latency.
	if events[6].Kind != viewassistant.EventDone || events[6].UsageTokens != 120 || events[6].LatencyMs != 640 {
		t.Fatalf("done drifted: %+v", events[6])
	}
}

func TestWireChatStreamErrorSurfaces(t *testing.T) {
	c := clientOnStub(t, &stubServer{failStream: true})
	err := c.Chat(context.Background(), viewassistant.ChatInput{
		SessionID: "s-1", Message: "Привет",
	}, func(viewassistant.Event) {})
	if err == nil {
		t.Fatal("a mid-stream failure must surface as an error")
	}
	_ = io.EOF
}
