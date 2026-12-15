// assistant.go is the gateway's chat surface: POST /api/v1/assistant/chat
// proxies the assistant's gRPC stream as Server-Sent Events for the
// storefront widget, with per-session rate limiting. The blanket request
// timeout does not apply to these routes — SSE lives as long as the turn
// does (bounded by the turn ceiling below).
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewassistant"
)

// chatRateLimit caps chat turns per session: chatRounds within chatWindow.
const (
	chatRounds = 12
	chatWindow = time.Minute
)

// sessionLimiter is a compact sliding-window limiter keyed by session id.
// A mutex over one map is plenty at storefront scale; a Valkey-backed
// limiter can replace it later through the same shape.
type sessionLimiter struct {
	mu      sync.Mutex
	hits    map[string][]time.Time
	window  time.Duration
	perTurn int
}

func newSessionLimiter(window time.Duration, perTurn int) *sessionLimiter {
	return &sessionLimiter{hits: map[string][]time.Time{}, window: window, perTurn: perTurn}
}

// allow reports whether the session may fire another turn right now.
func (l *sessionLimiter) allow(sessionID string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	hits := l.hits[sessionID]
	kept := hits[:0]
	for _, t := range hits {
		if now.Sub(t) <= l.window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.perTurn {
		l.hits[sessionID] = kept
		return false
	}
	l.hits[sessionID] = append(kept, now)
	return true
}

type chatRequestBody struct {
	SessionID string `json:"session_id"`
	Message   string `json:"message"`
	Tier      string `json:"tier"`
}

// assistantChat streams one chat turn as SSE. Events map one-to-one onto
// the assistant stream: `event: <kind>` + `data: <json>`.
func (h *handlers) assistantChat(w http.ResponseWriter, r *http.Request) {
	var body chatRequestBody
	if err := jsonDecode(r, &body); err != nil || body.SessionID == "" || body.Message == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "session_id and message are required",
		})
		return
	}

	if !h.chatLimiter.allow(body.SessionID, time.Now()) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": "too many chat requests; slow down a little",
		})
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "streaming unsupported",
		})
		return
	}

	// The turn ceiling: SSE lives no longer than one assistant turn.
	ctx, cancel := context.WithTimeout(r.Context(), h.chatTurnTimeout)
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	writeEvent := func(ev viewassistant.Event) {
		payload, err := json.Marshal(ev)
		if err != nil {
			return
		}
		_, _ = w.Write([]byte("event: " + string(ev.Kind) + "\ndata: " + string(payload) + "\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
	}

	in := viewassistant.ChatInput{
		SessionID: body.SessionID,
		Message:   body.Message,
		Tier:      body.Tier,
	}
	if err := h.assistantSvc.Chat(ctx, in, writeEvent); err != nil {
		writeEvent(viewassistant.Event{Kind: viewassistant.EventError,
			ErrCode: "bad-request", ErrText: err.Error()})
	}
}

// assistantConfig exposes the tier switch for the widget's settings.
func (h *handlers) assistantConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"tiers": []map[string]string{
			{"id": "fast", "title": "Быстро", "hint": "поиск по каталогу, без модели"},
			{"id": "standard", "title": "Умно", "hint": "консультант с инструментами"},
		},
		"default_tier": "auto",
	})
}
