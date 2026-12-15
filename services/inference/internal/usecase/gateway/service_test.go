package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"
)

func testRouting() Routing {
	return Routing{
		Upstreams: map[string]Upstream{
			"llamacpp":   {BaseURL: "http://localhost:8080"},
			"vllm":       {BaseURL: "http://localhost:8001", APIKeyEnv: "TEST_UPSTREAM_KEY"},
			"openrouter": {BaseURL: "https://openrouter.example/api/v1", APIKeyEnv: "TEST_ROUTER_KEY"},
		},
		Aliases: map[string]AliasRule{
			"hm.t1": {Upstream: "llamacpp", Model: "dory-4b", BudgetTokens: 2048},
			"hm.t2": {
				Upstream: "vllm", Model: "qwen4-35b-a3b", BudgetTokens: 8192,
				FallbackUpstream: "openrouter", FallbackModel: "qwen/qwen4-35b-a3b",
			},
		},
	}
}

func TestResolveBuildsAttemptChain(t *testing.T) {
	svc := NewService(testRouting(), 30*time.Second, slog.Default(), nil)

	attempt, err := svc.Resolve(context.Background(), "hm.t2")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if attempt.Primary.Model != "qwen4-35b-a3b" || attempt.Primary.APIKeyEnv != "TEST_UPSTREAM_KEY" {
		t.Fatalf("primary target wrong: %+v", attempt.Primary)
	}
	if attempt.Fallback == nil || attempt.Fallback.Model != "qwen/qwen4-35b-a3b" {
		t.Fatalf("fallback target wrong: %+v", attempt.Fallback)
	}
	if attempt.Budget.MaxTokens != 8192 {
		t.Fatalf("budget: %d", attempt.Budget.MaxTokens)
	}

	if _, err := svc.Resolve(context.Background(), "hm.nope"); !errors.Is(err, ErrUnknownAlias) {
		t.Fatalf("unknown alias: want ErrUnknownAlias, got %v", err)
	}
}

func TestParseRoutingValidation(t *testing.T) {
	t.Parallel()

	if _, err := ParseRouting(`{"a":{"base_url":"http://x"}}`, `{"hm.t1":{"upstream":"missing","model":"m"}}`); err == nil {
		t.Fatal("alias with unknown upstream: want error")
	}
	if _, err := ParseRouting(`{"a":{"base_url":"http://x"}}`, `{"hm.t1":{"upstream":"a","model":""}}`); err == nil {
		t.Fatal("alias without model: want error")
	}
	if _, err := ParseRouting(`{bad`, `{}`); err == nil {
		t.Fatal("broken JSON: want error")
	}
	if r, err := ParseRouting(`{}`, `{}`); err != nil || len(r.Aliases) != 0 {
		t.Fatalf("empty table is legal: %v %v", r, err)
	}
}

func TestClampBudgetTightensOnly(t *testing.T) {
	t.Parallel()

	svc := NewService(testRouting(), time.Second, slog.Default(), nil)
	budget := Budget{MaxTokens: 2048}

	body := []byte(`{"model":"hm.t1","max_tokens":8000,"messages":[{"role":"user","content":"hi"}],"temperature":0.2}`)
	out, err := svc.ClampBudget(budget, body)
	if err != nil {
		t.Fatalf("clamp: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(out, &payload); err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if payload["max_tokens"] != float64(2048) {
		t.Fatalf("max_tokens not clamped: %v", payload["max_tokens"])
	}
	if payload["temperature"] != float64(0.2) {
		t.Fatalf("other fields must survive: %v", payload["temperature"])
	}

	// Within budget: body untouched byte-for-byte.
	untouched := []byte(`{"model":"hm.t1","max_tokens":128}`)
	out, err = svc.ClampBudget(budget, untouched)
	if err != nil || string(out) != string(untouched) {
		t.Fatalf("within-budget body must pass through: %q %v", out, err)
	}

	// Zero budget: no clamping at all.
	out, err = svc.ClampBudget(Budget{}, []byte(`{"max_tokens":999999}`))
	if err != nil || string(out) != `{"max_tokens":999999}` {
		t.Fatalf("zero budget: %q %v", out, err)
	}
}

func TestParseUsageAndStreamLine(t *testing.T) {
	t.Parallel()

	usage, ok := ParseUsage([]byte(`{"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`))
	if !ok || usage.InputTokens != 10 || usage.OutputTokens != 5 || usage.TotalTokens != 15 {
		t.Fatalf("parse usage: %+v ok=%v", usage, ok)
	}
	if _, ok := ParseUsage([]byte(`{"choices":[]}`)); ok {
		t.Fatal("body without usage must not parse")
	}

	u, ok := ParseStreamUsage(`data: {"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`)
	if !ok || u.TotalTokens != 3 {
		t.Fatalf("stream usage: %+v ok=%v", u, ok)
	}
	if _, ok := ParseStreamUsage(`data: [DONE]`); ok {
		t.Fatal("[DONE] is not usage")
	}
	if _, ok := ParseStreamUsage(`event: message`); ok {
		t.Fatal("non-data line is not usage")
	}
}

func TestModelsSorted(t *testing.T) {
	t.Parallel()

	svc := NewService(testRouting(), time.Second, slog.Default(), nil)
	got := svc.Models()
	if len(got) != 2 || got[0] != "hm.t1" || got[1] != "hm.t2" {
		t.Fatalf("models: %v", got)
	}
}
