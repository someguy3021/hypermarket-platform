// Command eval drives the golden-set regression suite against a live
// assistant (roadmap stage E6). Env:
//
//	EVAL_ADDR          gRPC address of the assistant (default localhost:50061)
//	EVAL_INFERENCE_URL inference base URL for the groundedness judge
//	                   (alias hm.judge); empty disables the judge check
//	EVAL_TIMEOUT       per-case ceiling (default 45s)
//	EVAL_SET           path to the golden set (default docs/evals/golden-set.jsonl)
//
// Exit code 1 on any case failure — the regression gate for prompt/model
// changes (CI wiring: OQ #5).
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/eval"
)

func main() {
	addr := getenv("EVAL_ADDR", "localhost:50061")
	setPath := getenv("EVAL_SET", "docs/evals/golden-set.jsonl")
	timeout := 45 * time.Second
	if raw := os.Getenv("EVAL_TIMEOUT"); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil {
			timeout = d
		}
	}

	cases, err := eval.LoadCases(setPath)
	if err != nil {
		slog.Error("eval failed", "error", err)
		os.Exit(2)
	}

	opts := eval.Options{
		AssistantAddr: addr,
		Timeout:       timeout,
		Out:           os.Stdout,
	}
	if inferenceURL := os.Getenv("EVAL_INFERENCE_URL"); inferenceURL != "" {
		opts.Judge = eval.NewLLMJudge(inferenceURL)
	}

	results, err := eval.Run(context.Background(), cases, opts)
	if err != nil {
		slog.Error("eval failed", "error", err)
		os.Exit(2)
	}

	report, pass := eval.Summary(results)
	fmt.Fprintln(os.Stdout, report)
	if !pass {
		os.Exit(1)
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
