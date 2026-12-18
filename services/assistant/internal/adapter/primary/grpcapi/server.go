// Package grpcapi is the assistant's primary adapter: it exposes the chat
// orchestrator over hm.assistant.v1, mapping orchestrator events onto the
// ChatResponse stream one-to-one. Transport details never leak into the
// use case layer.
package grpcapi

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	assistantv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/assistant/v1"
	catalogv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/catalog/v1"
	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/domain/assistant"
	usecase "github.com/someguy3021/hypermarket-platform/services/assistant/internal/usecase/assistant"
)

// Server implements assistantv1.AssistantServiceServer.
type Server struct {
	assistantv1.UnimplementedAssistantServiceServer
	svc         *usecase.Service
	turnTimeout time.Duration
	log         *slog.Logger
}

func NewServer(svc *usecase.Service, turnTimeout time.Duration, log *slog.Logger) *Server {
	return &Server{svc: svc, turnTimeout: turnTimeout, log: log}
}

// Chat runs one turn and streams its events.
func (s *Server) Chat(req *assistantv1.ChatRequest, stream assistantv1.AssistantService_ChatServer) error {
	ctx, cancel := context.WithTimeout(stream.Context(), s.turnTimeout)
	defer cancel()

	tier := fromProtoTier(req.GetTier())

	emit := func(ev usecase.Event) {
		out := toProtoEvent(ev)
		if err := stream.Send(out); err != nil {
			// Client went away mid-turn; log and stop emitting.
			s.log.Debug("chat send failed (client gone)", "error", err)
		}
	}

	if err := s.svc.Chat(ctx, usecase.ChatInput{
		SessionID: req.GetSessionId(),
		Message:   req.GetMessage(),
		Tier:      tier,
	}, emit); err != nil {
		return status.Error(codes.Internal, "assistant failure")
	}
	return nil
}

func fromProtoTier(tier assistantv1.Tier) assistant.Tier {
	switch tier {
	case assistantv1.Tier_TIER_FAST:
		return assistant.TierFast
	case assistantv1.Tier_TIER_STANDARD:
		return assistant.TierStandard
	case assistantv1.Tier_TIER_SMART:
		return assistant.TierSmart
	default:
		return assistant.TierAuto
	}
}

func toProtoTier(tier assistant.Tier) assistantv1.Tier {
	switch tier {
	case assistant.TierFast:
		return assistantv1.Tier_TIER_FAST
	case assistant.TierStandard:
		return assistantv1.Tier_TIER_STANDARD
	case assistant.TierSmart:
		return assistantv1.Tier_TIER_SMART
	default:
		return assistantv1.Tier_TIER_AUTO
	}
}

func toProtoEvent(ev usecase.Event) *assistantv1.ChatResponse {
	out := &assistantv1.ChatResponse{}
	switch ev.Kind {
	case usecase.EventTierNotice:
		out.Event = &assistantv1.ChatResponse_TierNotice{
			TierNotice: &assistantv1.TierNotice{
				Resolved: toProtoTier(ev.TierResolved),
				Reason:   ev.TierReason,
				Degraded: ev.Degraded,
			},
		}
	case usecase.EventTextDelta:
		out.Event = &assistantv1.ChatResponse_TextDelta{
			TextDelta: &assistantv1.TextDelta{Text: ev.Text},
		}
	case usecase.EventToolStarted, usecase.EventToolFinished:
		out.Event = &assistantv1.ChatResponse_ToolStarted{
			ToolStarted: &assistantv1.ToolTrace{Tool: ev.Tool, Summary: ev.ToolSummary},
		}
		if ev.Kind == usecase.EventToolFinished {
			out.Event = &assistantv1.ChatResponse_ToolFinished{
				ToolFinished: &assistantv1.ToolTrace{Tool: ev.Tool, Summary: ev.ToolSummary},
			}
		}
	case usecase.EventProductCards:
		cards := make([]*catalogv1.Product, 0, len(ev.Cards))
		for _, p := range ev.Cards {
			cards = append(cards, toProtoProduct(p))
		}
		out.Event = &assistantv1.ChatResponse_ProductCards{
			ProductCards: &assistantv1.ProductCards{Products: cards},
		}
	case usecase.EventDone:
		out.Event = &assistantv1.ChatResponse_Done{
			Done: &assistantv1.Done{
				Resolved:  toProtoTier(ev.TierResolved),
				Usage:     toProtoUsage(ev.Usage),
				LatencyMs: ev.LatencyMs,
			},
		}
	case usecase.EventError:
		out.Event = &assistantv1.ChatResponse_Error{
			Error: &assistantv1.ErrorEvent{Code: ev.ErrCode, Message: ev.ErrText},
		}
	}
	return out
}

func toProtoUsage(u assistant.Usage) *assistantv1.Usage {
	return &assistantv1.Usage{
		InputTokens:  int32(u.InputTokens),
		OutputTokens: int32(u.OutputTokens),
		TotalTokens:  int32(u.TotalTokens),
	}
}

func toProtoProduct(p usecase.Product) *catalogv1.Product {
	var attrs []*catalogv1.ProductAttribute
	if len(p.Attributes) > 0 {
		attrs = make([]*catalogv1.ProductAttribute, 0, len(p.Attributes))
		for key, v := range p.Attributes {
			attrs = append(attrs, &catalogv1.ProductAttribute{Key: key, Value: toProtoAttrValue(v)})
		}
	}
	return &catalogv1.Product{
		Id:       p.ID,
		Sku:      p.SKU,
		Title:    p.Title,
		Description: p.Description,
		Brand:    p.Brand,
		Category: p.Category,
		Price: &catalogv1.Money{
			MinorUnits:   p.PriceMinor,
			CurrencyCode: p.Currency,
		},
		ImageUrl:   p.ImageURL,
		Attributes: attrs,
	}
}

func toProtoAttrValue(v usecase.Value) *catalogv1.AttributeValue {
	switch v.Kind {
	case "number":
		return &catalogv1.AttributeValue{Value: &catalogv1.AttributeValue_NumberValue{NumberValue: v.Number}}
	case "bool":
		return &catalogv1.AttributeValue{Value: &catalogv1.AttributeValue_BoolValue{BoolValue: v.Bool}}
	default:
		return &catalogv1.AttributeValue{Value: &catalogv1.AttributeValue_StringValue{StringValue: v.String}}
	}
}
