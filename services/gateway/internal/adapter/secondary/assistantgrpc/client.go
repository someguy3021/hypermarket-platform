// Package assistantgrpc is the gateway's secondary adapter for the
// assistant service: it streams hm.assistant.v1 Chat events into the
// storefront view shapes.
package assistantgrpc

import (
	"context"
	"fmt"
	"io"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"

	assistantv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/assistant/v1"
	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewassistant"
)

// Client implements viewassistant.AssistantPort.
type Client struct {
	conn      *grpc.ClientConn
	assistant assistantv1.AssistantServiceClient
}

// New dials the assistant service.
func New(addr string, _ time.Duration) (*Client, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), // cluster-internal traffic
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("assistantgrpc: dial: %w", err)
	}
	return &Client{conn: conn, assistant: assistantv1.NewAssistantServiceClient(conn)}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

// Chat implements viewassistant.AssistantPort: one stream per turn.
func (c *Client) Chat(ctx context.Context, in viewassistant.ChatInput, emit viewassistant.Emitter) error {
	stream, err := c.assistant.Chat(ctx, &assistantv1.ChatRequest{
		SessionId: in.SessionID,
		Message:   in.Message,
		Tier:      toProtoTier(in.Tier),
	})
	if err != nil {
		return fmt.Errorf("assistantgrpc: chat: %w", err)
	}
	for {
		ev, err := stream.Recv()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return fmt.Errorf("assistantgrpc: recv: %w", err)
		}
		emit(toViewEvent(ev))
	}
}

func toProtoTier(tier string) assistantv1.Tier {
	switch tier {
	case "fast", "t0":
		return assistantv1.Tier_TIER_FAST
	case "standard", "t1":
		return assistantv1.Tier_TIER_STANDARD
	case "smart", "t2":
		return assistantv1.Tier_TIER_SMART
	default:
		return assistantv1.Tier_TIER_AUTO
	}
}

func toViewEvent(ev *assistantv1.ChatResponse) viewassistant.Event {
	out := viewassistant.Event{}
	switch payload := ev.GetEvent().(type) {
	case *assistantv1.ChatResponse_TierNotice:
		out.Kind = viewassistant.EventTierNotice
		out.TierResolved = tierString(payload.TierNotice.GetResolved())
		out.TierReason = payload.TierNotice.GetReason()
		out.Degraded = payload.TierNotice.GetDegraded()
	case *assistantv1.ChatResponse_TextDelta:
		out.Kind = viewassistant.EventTextDelta
		out.Text = payload.TextDelta.GetText()
	case *assistantv1.ChatResponse_ToolStarted:
		out.Kind = viewassistant.EventToolStarted
		out.Tool = payload.ToolStarted.GetTool()
		out.ToolSummary = payload.ToolStarted.GetSummary()
	case *assistantv1.ChatResponse_ToolFinished:
		out.Kind = viewassistant.EventToolFinished
		out.Tool = payload.ToolFinished.GetTool()
		out.ToolSummary = payload.ToolFinished.GetSummary()
	case *assistantv1.ChatResponse_ProductCards:
		out.Kind = viewassistant.EventProductCards
		cards := make([]view.Product, 0, len(payload.ProductCards.GetProducts()))
		for _, p := range payload.ProductCards.GetProducts() {
			cards = append(cards, toViewProduct(p))
		}
		out.Cards = cards
	case *assistantv1.ChatResponse_Done:
		out.Kind = viewassistant.EventDone
		out.UsageTokens = int(payload.Done.GetUsage().GetTotalTokens())
		out.LatencyMs = payload.Done.GetLatencyMs()
		out.TierResolved = tierString(payload.Done.GetResolved())
	case *assistantv1.ChatResponse_Error:
		out.Kind = viewassistant.EventError
		out.ErrCode = payload.Error.GetCode()
		out.ErrText = payload.Error.GetMessage()
	}
	return out
}

func tierString(t assistantv1.Tier) string {
	switch t {
	case assistantv1.Tier_TIER_FAST:
		return "fast"
	case assistantv1.Tier_TIER_STANDARD:
		return "standard"
	case assistantv1.Tier_TIER_SMART:
		return "smart"
	default:
		return "auto"
	}
}

func toViewProduct(p *catalogv1.Product) view.Product {
	if p == nil {
		return view.Product{}
	}
	m := p.GetPrice()
	return view.Product{
		ID:          p.GetId(),
		SKU:         p.GetSku(),
		Title:       p.GetTitle(),
		Description: p.GetDescription(),
		Brand:       p.GetBrand(),
		Category:    p.GetCategory(),
		Price:       view.Money{MinorUnits: m.GetMinorUnits(), Currency: m.GetCurrencyCode()},
		ImageURL:    p.GetImageUrl(),
	}
}

var _ viewassistant.AssistantPort = (*Client)(nil)
