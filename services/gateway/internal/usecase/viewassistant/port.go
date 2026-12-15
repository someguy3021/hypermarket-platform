// Package viewassistant is the gateway's application layer for the chat
// consultant: one pass-through use case over hm.assistant.v1. Degradation
// lives here too — when the assistant service is down the storefront gets a
// graceful error event instead of a broken connection.
package viewassistant

import (
	"context"
	"errors"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
)

// ErrInvalidInput signals a malformed chat request.
var ErrInvalidInput = errors.New("viewassistant: invalid input")

// EventKind mirrors the assistant stream's event kinds.
type EventKind string

const (
	EventTierNotice   EventKind = "tier"
	EventTextDelta    EventKind = "delta"
	EventToolStarted  EventKind = "tool_started"
	EventToolFinished EventKind = "tool_finished"
	EventProductCards EventKind = "cards"
	EventDone         EventKind = "done"
	EventError        EventKind = "error"
)

// Event is one streamed chat event for the storefront.
type Event struct {
	Kind EventKind

	TierResolved string // "auto"|"fast"|"standard"|"smart"
	TierReason   string
	Degraded     bool

	Text string

	Tool        string
	ToolSummary string

	Cards []view.Product

	UsageTokens int
	LatencyMs   int64

	ErrCode string
	ErrText string
}

// ChatInput is one user turn from the widget.
type ChatInput struct {
	SessionID string
	Message   string
	// Tier is "auto"|"fast"|"standard"|"smart"; empty = auto.
	Tier string
}

// Emitter consumes stream events.
type Emitter func(Event)

// AssistantPort is the driven port for the assistant service.
type AssistantPort interface {
	// Chat streams one turn; it returns only transport-level failures
	// (assistant unreachable) — turn-level errors arrive as events.
	Chat(ctx context.Context, in ChatInput, emit Emitter) error
}
