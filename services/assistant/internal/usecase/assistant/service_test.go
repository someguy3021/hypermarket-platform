package assistant

import (
	"context"
	"errors"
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
	pass2         assistant.ChatResponse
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
	if f.pass1Err != nil {
		return assistant.ChatResponse{}, f.pass1Err
	}
	if f.completeCalls == 1 {
		return f.pass1, nil
	}
	return f.pass2, nil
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
		{assistant.TierSmart, "коврики", assistant.TierSmart, false},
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
	svc := NewService(Deps{Catalog: catalog, Inventory: &fakeInventory{}, LLM: nil, Sessions: NewMemorySessions(0, 0)}, Options{})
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

	svc := NewService(Deps{Catalog: &fakeCatalog{}, Inventory: &fakeInventory{}, LLM: nil, Sessions: NewMemorySessions(0, 0)}, Options{})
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
		pass2: assistant.ChatResponse{Content: "Вот подходящие коврики.", Usage: assistant.Usage{InputTokens: 40, OutputTokens: 12, TotalTokens: 52}},
	}
	svc := NewService(Deps{Catalog: catalog, Inventory: &fakeInventory{}, LLM: llm, Sessions: NewMemorySessions(0, 0)}, Options{})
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
	svc := NewService(Deps{Catalog: &fakeCatalog{}, Inventory: &fakeInventory{}, LLM: llm, Sessions: NewMemorySessions(0, 0)}, Options{})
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
	svc := NewService(Deps{Catalog: catalog, Inventory: &fakeInventory{}, LLM: llm, Sessions: NewMemorySessions(0, 0)}, Options{})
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
	svc := NewService(Deps{Catalog: catalog, Inventory: &fakeInventory{}, LLM: nil, Sessions: NewMemorySessions(0, 0)}, Options{})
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

	svc := NewService(Deps{Catalog: &fakeCatalog{}, Inventory: &fakeInventory{}, LLM: nil, Sessions: NewMemorySessions(0, 0)}, Options{})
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

// --- phase 2: T2 agentic loop, validator tool, cart, rerank, judge --------

type fakeCart struct {
	mu    sync.Mutex
	added []string
	quan  []int32
	sess  []string
}

func (f *fakeCart) AddItem(_ context.Context, sessionID, sku string, quantity int32) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.added = append(f.added, sku)
	f.quan = append(f.quan, quantity)
	f.sess = append(f.sess, sessionID)
	return nil
}

type fakeReranker struct {
	scores []float64
	titles []string
}

func (f *fakeReranker) Rerank(_ context.Context, query string, titles []string) ([]float64, error) {
	f.titles = titles
	return f.scores, nil
}

func TestT2AgentLoopRunsValidator(t *testing.T) {
	t.Parallel()

	catalog := &fakeCatalog{
		getProduct: Product{
			ID: "p1", SKU: "HM-CPU-001", Title: "Процессор Astral R7", PriceMinor: 2799000,
			Currency: "RUB", Brand: "Astral",
			Attributes: map[string]Value{"socket": {Kind: "string", String: "AM5"}, "tdp_w": {Kind: "number", Number: 105}},
		},
		getErr: nil,
	}
	// One Get per SKU; the second SKU (motherboard) needs a different
	// product — the fake returns the same one, so the validator sees a
	// matching socket pair and reports compatible.
	llm := &fakeLLM{
		pass1: assistant.ChatResponse{
			ToolCalls: []assistant.ToolCall{{
				ID: "c1", Name: ToolValidatePcBuild,
				Arguments: `{"cpu":"HM-CPU-001","motherboard":"HM-CPU-001"}`,
			}},
			Usage: assistant.Usage{InputTokens: 200, OutputTokens: 20, TotalTokens: 220},
		},
		pass2: assistant.ChatResponse{Content: "Сокеты совпадают — сборка совместима."},
	}
	svc := NewService(Deps{Catalog: catalog, Inventory: &fakeInventory{}, LLM: llm, Sessions: NewMemorySessions(0, 0)}, Options{})
	c := &collector{}

	err := svc.Chat(context.Background(), ChatInput{SessionID: "s", Message: "проверь сборку", Tier: assistant.TierSmart}, c.emit)
	if err != nil {
		t.Fatalf("chat: %v", err)
	}

	if llm.completeCalls != 2 {
		t.Fatalf("agent loop must stop after the validator round: %d passes", llm.completeCalls)
	}
	if !strings.Contains(c.text(), "совместима") {
		t.Fatalf("validator verdict missing from answer: %q", c.text())
	}
	for _, ev := range c.events {
		if ev.Kind == EventTierNotice && ev.TierResolved == assistant.TierSmart {
			return
		}
	}
	t.Fatal("tier notice must resolve to smart")
}

func TestAddToCartToolWritesSessionCart(t *testing.T) {
	t.Parallel()

	cart := &fakeCart{}
	svc := NewService(Deps{Cart: cart}, Options{})

	res, err := svc.toolAddToCart(context.Background(), `{"sku":"HM-BK-001","quantity":2}`, "sess-1")
	if err != nil {
		t.Fatalf("tool: %v", err)
	}
	if cart.added[0] != "HM-BK-001" || cart.quan[0] != 2 || cart.sess[0] != "sess-1" {
		t.Fatalf("cart write: %+v", cart)
	}
	if !strings.Contains(res.digest, `"added":"HM-BK-001"`) {
		t.Fatalf("digest: %s", res.digest)
	}

	// Disabled cart degrades into an error digest, not a panic.
	svcDisabled := NewService(Deps{}, Options{})
	res, err = svcDisabled.toolAddToCart(context.Background(), `{"sku":"x"}`, "s")
	if err != nil {
		t.Fatalf("disabled tool: %v", err)
	}
	if !strings.Contains(res.digest, "disabled") {
		t.Fatalf("disabled digest: %s", res.digest)
	}
}

func TestRerankReordersSearchPage(t *testing.T) {
	t.Parallel()

	items := []Product{
		{SKU: "A", Title: "Коврик для йоги"},
		{SKU: "B", Title: "Коврик для ванной AquaStep"},
		{SKU: "C", Title: "Коврик для ванной SoftStep"},
	}
	catalog := &fakeCatalog{search: SearchResult{Items: items, Total: 3}}
	// Scores: bath mats win over the yoga mat.
	reranker := &fakeReranker{scores: []float64{0.1, 0.9, 0.8}}
	svc := NewService(Deps{Catalog: catalog, Reranker: reranker},
		Options{EnableRerank: true})

	res, err := svc.toolSearch(context.Background(), `{"query":"коврики для ванны"}`)
	if err != nil {
		t.Fatalf("toolSearch: %v", err)
	}
	if reranker.titles[0] != items[0].Title {
		t.Fatalf("reranker got wrong titles: %v", reranker.titles)
	}
	if res.cards[0].SKU != "B" || res.cards[1].SKU != "C" || res.cards[2].SKU != "A" {
		t.Fatalf("rerank order wrong: %+v", res.cards)
	}

	// Reranker failure keeps the catalog order (graceful degradation).
	svcBroken := NewService(Deps{
		Catalog:  catalog,
		Reranker: brokenReranker{},
	}, Options{EnableRerank: true})
	res, err = svcBroken.toolSearch(context.Background(), `{"query":"коврики"}`)
	if err != nil {
		t.Fatalf("toolSearch broken rerank: %v", err)
	}
	if res.cards[0].SKU != "A" {
		t.Fatalf("original order must survive a rerank failure: %+v", res.cards)
	}
}

type brokenReranker struct{}

func (brokenReranker) Rerank(_ context.Context, _ string, _ []string) ([]float64, error) {
	return nil, errors.New("rerank down")
}

func TestInlineJudgeBlocksUnsafeAnswer(t *testing.T) {
	t.Parallel()

	// Complete #1 = the answer; Complete #2 = the judge verdict.
	llm := &fakeLLM{
		pass1: assistant.ChatResponse{Content: "Это стоит 999999 рублей, точно."},
		pass2: assistant.ChatResponse{Content: `{"safe": false, "reason": "цена без фактов из инструментов"}`},
	}
	svc := NewService(Deps{LLM: llm, Sessions: NewMemorySessions(0, 0)},
		Options{EnableInlineJudge: true})
	c := &collector{}

	err := svc.Chat(context.Background(), ChatInput{SessionID: "s", Message: "сколько стоит?", Tier: assistant.TierStandard}, c.emit)
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	blocked := false
	for _, ev := range c.events {
		if ev.Kind == EventError && ev.ErrCode == "content-blocked" {
			blocked = true
		}
	}
	if !blocked {
		t.Fatalf("content-blocked event missing: %+v", c.events)
	}
	if llm.completeCalls != 2 {
		t.Fatalf("judge must be the second Complete: %d", llm.completeCalls)
	}
}

func TestAgentLoopBudgetExhaustionForcesStream(t *testing.T) {
	t.Parallel()

	catalog := &fakeCatalog{search: SearchResult{Items: []Product{demoProduct()}, Total: 1}}
	// The model keeps calling search forever; the round budget must cut it
	// off and force the no-tools answer pass (the Stream path).
	persistentCall := assistant.ToolCall{
		ID: "c-loop", Name: ToolSearchProducts, Arguments: `{"query":"коврики"}`,
	}
	llm := &fakeLLM{
		pass1: assistant.ChatResponse{ToolCalls: []assistant.ToolCall{persistentCall}},
		pass2: assistant.ChatResponse{ToolCalls: []assistant.ToolCall{persistentCall}},
		streamDeltas: []assistant.StreamDelta{
			{Content: "Лимит инструментов: вот что нашлось.", FinishReason: "stop"},
		},
	}
	svc := NewService(Deps{Catalog: catalog, Inventory: &fakeInventory{}, LLM: llm, Sessions: NewMemorySessions(0, 0)},
		Options{MaxAgentRounds: 2})
	c := &collector{}

	err := svc.Chat(context.Background(), ChatInput{SessionID: "s", Message: "найди коврики", Tier: assistant.TierSmart}, c.emit)
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	if llm.streamCalls != 1 {
		t.Fatalf("budget exhaustion must trigger exactly one stream pass: %d", llm.streamCalls)
	}
	if !strings.Contains(c.text(), "Лимит инструментов") {
		t.Fatalf("forced answer missing: %q", c.text())
	}
	if llm.completeCalls != 2 {
		t.Fatalf("round budget respected: %d passes", llm.completeCalls)
	}
}
