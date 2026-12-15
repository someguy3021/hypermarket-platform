package assistant

import (
	"context"
	"sync"
	"time"

	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/domain/assistant"
)

// MemorySessions is the in-memory SessionStore: one message list per
// session id with a sliding TTL. Phase 1 scope — sessions die with the
// process, which is acceptable for a chat widget (the client regenerates
// session ids); a Valkey-backed store can replace it later through the
// same port.
type MemorySessions struct {
	mu  sync.Mutex
	m   map[string]*memorySession
	ttl time.Duration
	// max keeps one session's history bounded.
	max int
}

type memorySession struct {
	msgs    []assistant.Message
	expires time.Time
}

func NewMemorySessions(ttl time.Duration, max int) *MemorySessions {
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	if max <= 0 {
		max = 20
	}
	return &MemorySessions{m: make(map[string]*memorySession), ttl: ttl, max: max}
}

func (s *MemorySessions) History(_ context.Context, sessionID string) []assistant.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.m[sessionID]
	if !ok || time.Now().After(sess.expires) {
		return nil
	}
	return append([]assistant.Message(nil), sess.msgs...)
}

func (s *MemorySessions) Append(_ context.Context, sessionID string, msgs []assistant.Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	// Lazy janitor: stale sessions go on Append instead of a timer goroutine.
	for id, sess := range s.m {
		if now.After(sess.expires) {
			delete(s.m, id)
		}
	}
	sess, ok := s.m[sessionID]
	if !ok {
		sess = &memorySession{}
		s.m[sessionID] = sess
	}
	sess.msgs = append(sess.msgs, msgs...)
	if len(sess.msgs) > s.max {
		sess.msgs = sess.msgs[len(sess.msgs)-s.max:]
	}
	sess.expires = now.Add(s.ttl)
}
