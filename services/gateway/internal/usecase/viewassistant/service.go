package viewassistant

import (
	"context"
	"log/slog"

	"github.com/someguy3021/hypermarket-platform/pkg/obs"
)

// Service orchestrates chat use cases.
type Service struct {
	assistant AssistantPort
	log       *slog.Logger
}

func NewService(assistant AssistantPort, log *slog.Logger) *Service {
	return &Service{assistant: assistant, log: log}
}

// Chat streams one turn. An assistant outage surfaces as an error-event
// sequence (not a broken HTTP stream), so the widget can render a friendly
// fallback.
func (s *Service) Chat(ctx context.Context, in ChatInput, emit Emitter) error {
	ctx, done := obs.Span(ctx, "viewassistant.Chat")
	defer done()

	if in.SessionID == "" || in.Message == "" {
		return ErrInvalidInput
	}

	err := s.assistant.Chat(ctx, in, emit)
	if err != nil {
		s.log.WarnContext(ctx, "assistant degraded", "error", err)
		emit(Event{Kind: EventError, ErrCode: "assistant-unavailable",
			ErrText: "Ассистент сейчас недоступен. Попробуйте позже — поиск по каталогу продолжает работать."})
		emit(Event{Kind: EventDone, LatencyMs: 0})
	}
	return nil
}
