package assistant

import (
	"context"

	"strings"
	"sync"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/domain/assistant"
)

// --- fakes ----------------------------------------------------------------

type fakeCatalog struct {
	search     SearchResult
	searchErr  error
	getProduct Product
	getErr     error
}

func (f *fakeCatalog) Search(_ context.Context, _ SearchQuery) (SearchResult, error) {
	return f.search, f.searchErr
}

func (f *fakeCatalog) Get(_ context.Context, _ string) (Product, error) {
	return f.getProduct, f.getErr
}

func (f *fakeCatalog) Categories(_ context.Context) ([]Category, error) {
	return []Category{{ID: "c-bath", Slug: "bath-mats", Title: "Коврики для ванной"}}, nil
}

type fakeInventory struct {
	stock int32
}

func (f *fakeInventory) Stock(_ context.Context, _ string) (*int32, error) {
	v := f.stock
	return &v, nil
}

// fakeLLM scripts the two passes: pass 1 (tools), pass 2 (stream deltas).
type fakeLLM struct {
	mu            sync.Mutex
	pass1         assistant.ChatResponse
	pass1Err      error
	streamErr     error
	streamDeltas  []assistant.StreamDelta
	completeCalls int
	streamCalls   int
	seenMessages  []assistant.Message
}

func (f *fakeLLM) Complete(_ context.Context, req assistant.ChatRequest) (assistant.ChatResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.completeCalls++
	f.seenMessages = append(f.seenMessages, req.Messages...)
	return f.pass1, f.pass1Err
}

func (f *fakeLLM) Stream(_ context.Context, req assistant.ChatRequest) (<-chan assistant.StreamDelta, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.streamCalls++
	f.seenMessages = append(f.seenMessages, req.Messages...)
	if f.streamErr != nil {
		return nil, f.streamErr
	}
	out := make(chan assistant.StreamDelta, len(f.streamDeltas)+1)
	for _, d := range f.streamDeltas {
		out <- d
	}
	close(out)
	return out, nil
}

// collector gathers emitted events for assertions.
type collector struct {
	events []Event
}

func (c *collector) emit(ev Event) { c.events = append(c.events, ev) }

func (c *collector) kinds() map[EventKind]int {
	out := map[EventKind]int{}
	for _, ev := range c.events {
		out[ev.Kind]++
	}
	return out
}

func (c *collector) text() string {
	var sb strings.Builder
	for _, ev := range c.events {
		if ev.Kind == EventTextDelta {
			sb.WriteString(ev.Text)
		}
	}
	return sb.String()
}

func demoProduct() Product {
	return Product{
		ID: "p1", SKU: "HM-BM-001", Title: "Коврик для ванной AquaStep 50x80",
		PriceMinor: 69000, Currency: "RUB", Brand: "AquaStep",
		Attributes: map[string]Value{"material": {Kind: "string", String: "ПВХ"}},
	}
}

// --- router ---------------------------------------------------------------

func TestRouteTier(t *testing.T) {
	t.Parallel()

	cases := []struct {
		requested assistant.Tier
		message   string
		want      assistant.Tier
		wantAuto  bool
	}{
		{assistant.TierAuto, "коврики для ванны", assistant.TierStandard, false}, // no markers -> consult
		{assistant.TierAuto, "какие есть в продаже коврики", assistant.TierFast, false},
		{assistant.TierAuto, "найди видеокарту", assistant.TierFast, false},
		{assistant.TierAuto, "подбери мне части для ПК", assistant.TierStandard, false},
		{assistant.TierAuto, "что лучше из этих двух видеокарт", assistant.TierStandard, false},
		{assistant.TierFast, "подбери ПК", assistant.TierFast, false},
		{assistant.TierStandard, "коврики", assistant.TierStandard, false},
		{assistant.TierSmart, "коврики", assistant.TierStandard, false}, // phase 1 cap
	}
	for _, tc := range cases {
		got, reason := RouteTier(tc.requested, tc.message)
		if got != tc.want {
			t.Fatalf("RouteTier(%v, %q) = %v (reason %s), want %v", tc.requested, tc.message, got, reason, tc.want)
		}
	}
}

// --- T0 flow --------------------------------------------------------------

func TestT0FlowEmitsSearchAndCards(t *testing.T) {
	t.Parallel()

	catalog := &fakeCatalog{search: SearchResult{
		Items: []Product{demoProduct()}, Total: 1,
	}}
	svc := NewService(catalog, &fakeInventory{}, nil, NewMemorySessions(0, 0), "")
	c := &collector{}

	err := svc.Chat(context.Background(), ChatInput{SessionID: "s1", Message: "какие есть в продаже коврики", Tier: assistant.TierFast}, c.emit)
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	kinds := c.kinds()
	if kinds[EventTierNotice] != 1 || kinds[EventTextDelta] != 1 || kinds[EventProductCards] != 1 || kinds[EventDone] != 1 {
		t.Fatalf("event kinds wrong: %v", kinds)
	}
	if len(c.events[2].Cards) != 1 || c.events[2].Cards[0].SKU != "HM-BM-001" {
		t.Fatalf("cards missing: %+v", c.events[2])
	}
}

func TestT0FlowEmptyResult(t *testing.T) {
	t.Parallel()

	svc := NewService(&fakeCatalog{}, &fakeInventory{}, nil, NewMemorySessions(0, 0), "")
	c := &collector{}

	if err := svc.Chat(context.Background(), ChatInput{SessionID: "s", Message: "квантовые диски", Tier: assistant.TierFast}, c.emit); err != nil {
		t.Fatalf("chat: %v", err)
	}
	if !strings.Contains(c.text(), "ничего не нашлось") {
		t.Fatalf("empty-result template missing: %q", c.text())
	}
	if c.kinds()[EventProductCards] != 0 {
		t.Fatal("no cards on empty result")
	}
}

// --- T1 flow --------------------------------------------------------------

func TestT1FlowToolPassThenStream(t *testing.T) {
	t.Parallel()

	catalog := &fakeCatalog{search: SearchResult{Items: []Product{demoProduct()}, Total: 1}}
	llm := &fakeLLM{
		pass1: assistant.ChatResponse{
			ToolCalls: []assistant.ToolCall{{
				ID: "call-1", Name: ToolSearchProducts,
				Arguments: `{"query":"коврики для ванны"}`,
			}},
			Usage: assistant.Usage{InputTokens: 100, OutputTokens: 10, TotalTokens: 110},
		},
		streamDeltas: []assistant.StreamDelta{
			{Content: "Вот подходящие "},
			{Content: "коврики.", FinishReason: "stop"},
		},
	}
	svc := NewService(catalog, &fakeInventory{}, llm, NewMemorySessions(0, 0), "")
	c := &collector{}

	err := svc.Chat(context.Background(), ChatInput{SessionID: "s", Message: "нужен коврик в ванную", Tier: assistant.TierStandard}, c.emit)
	if err != nil {
		t.Fatalf("chat: %v", err)
	}

	kinds := c.kinds()
	if kinds[EventToolStarted] != 1 || kinds[EventToolFinished] != 1 {
		t.Fatalf("tool trace missing: %v", kinds)
	}
	if kinds[EventProductCards] != 1 {
		t.Fatalf("cards from tool pass missing: %v", kinds)
	}
	if !strings.Contains(c.text(), "Вот подходящие коврики.") {
		t.Fatalf("streamed answer missing: %q", c.text())
	}

	// Terminal event carries aggregated usage.
	done := c.events[len(c.events)-1]
	if done.Kind != EventDone || done.Usage.TotalTokens < 110 {
		t.Fatalf("done usage: %+v", done)
	}
}

func TestT1DirectAnswerNoTools(t *testing.T) {
	t.Parallel()

	llm := &fakeLLM{pass1: assistant.ChatResponse{
		Content: "Сокет процессора должен совпадать с сокетом материнской платы.",
		Usage:   assistant.Usage{InputTokens: 50, OutputTokens: 20, TotalTokens: 70},
	}}
	svc := NewService(&fakeCatalog{}, &fakeInventory{}, llm, NewMemorySessions(0, 0), "")
	c := &collector{}

	err := svc.Chat(context.Background(), ChatInput{SessionID: "s", Message: "как собрать ПК", Tier: assistant.TierStandard}, c.emit)
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	if !strings.Contains(c.text(), "сокет") {
		t.Fatalf("answer missing: %q", c.text())
	}
	if llm.streamCalls != 0 {
		t.Fatalf("content answer must not trigger a stream pass: %d", llm.streamCalls)
	}
}

func TestT1DegradedFallsBackToT0(t *testing.T) {
	t.Parallel()

	catalog := &fakeCatalog{search: SearchResult{Items: []Product{demoProduct()}, Total: 1}}
	llm := &fakeLLM{pass1Err: ErrLLMUnavailable}
	svc := NewService(catalog, &fakeInventory{}, llm, NewMemorySessions(0, 0), "")
	c := &collector{}

	err := svc.Chat(context.Background(), ChatInput{SessionID: "s", Message: "подбери видеокарту", Tier: assistant.TierStandard}, c.emit)
	if err != nil {
		t.Fatalf("chat must degrade, not fail: %v", err)
	}

	degradedNotices := 0
	hasCards := false
	for _, ev := range c.events {
		if ev.Kind == EventTierNotice && ev.Degraded {
			degradedNotices++
		}
		if ev.Kind == EventProductCards {
			hasCards = true
		}
	}
	if degradedNotices != 1 {
		t.Fatalf("degraded tier notice missing: %d", degradedNotices)
	}
	if !hasCards {
		t.Fatal("T0 fallback must still produce cards")
	}
}

func TestT1LLMDownWithoutLLMClient(t *testing.T) {
	t.Parallel()

	catalog := &fakeCatalog{search: SearchResult{Items: []Product{demoProduct()}, Total: 1}}
	svc := NewService(catalog, &fakeInventory{}, nil, NewMemorySessions(0, 0), "")
	c := &collector{}

	err := svc.Chat(context.Background(), ChatInput{SessionID: "s", Message: "подбери видеокарту", Tier: assistant.TierStandard}, c.emit)
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	first := c.events[0]
	if first.Kind != EventTierNotice || first.TierResolved != assistant.TierFast || !first.Degraded {
		t.Fatalf("initial notice must resolve to degraded T0: %+v", first)
	}
}

func TestChatValidatesInput(t *testing.T) {
	t.Parallel()

	svc := NewService(&fakeCatalog{}, &fakeInventory{}, nil, NewMemorySessions(0, 0), "")
	c := &collector{}

	_ = svc.Chat(context.Background(), ChatInput{SessionID: "", Message: "hi", Tier: assistant.TierAuto}, c.emit)
	for _, ev := range c.events {
		if ev.Kind == EventError {
			return
		}
	}
	t.Fatal("empty session id must produce an error event")
}

func TestSessionsRememberHistory(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewMemorySessions(0, 4)
	store.Append(ctx, "s", []assistant.Message{{Role: assistant.RoleUser, Content: "a"}})
	store.Append(ctx, "s", []assistant.Message{{Role: assistant.RoleAssistant, Content: "b"}})

	got := store.History(ctx, "s")
	if len(got) != 2 || got[0].Content != "a" || got[1].Content != "b" {
		t.Fatalf("history: %+v", got)
	}

	// Window cap.
	for i := 0; i < 10; i++ {
		store.Append(ctx, "s", []assistant.Message{{Role: assistant.RoleUser, Content: "m"}})
	}
	if got := store.History(ctx, "s"); len(got) != 4 {
		t.Fatalf("history window: %d", len(got))
	}

	if h := store.History(ctx, "unknown"); len(h) != 0 {
		t.Fatalf("unknown session: %+v", h)
	}
}
