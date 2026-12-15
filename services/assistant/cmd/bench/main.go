// Command bench benchmarks the two assistant implementations (Go/Eino vs
// Python/LangGraph) against the golden set over the same hm.assistant.v1
// contract (roadmap stage E6). Both must be up; the switch between them is
// pure addressing:
//
//	go run ./cmd/bench -addr localhost:50061 -set ../../docs/evals/golden-set.jsonl \
//	                    -tiers fast,standard -label go
//
// Metrics per tier: p50/p95 turn latency, tool-precision (expected tools
// present), refusal correctness. A summary table prints at the end.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"time"

	assistantv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/assistant/v1"
	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/eval"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	addr := flag.String("addr", "localhost:50061", "assistant gRPC address")
	setPath := flag.String("set", "docs/evals/golden-set.jsonl", "golden set path")
	tiers := flag.String("tiers", "fast,standard", "comma-separated tiers to measure")
	rounds := flag.Int("rounds", 3, "rounds per case (median stabilizes)")
	label := flag.String("label", "impl", "implementation label for the table")
	flag.Parse()

	cases, err := eval.LoadCases(*setPath)
	if err != nil {
		slog.Error("bench", "error", err)
		os.Exit(2)
	}

	conn, err := grpc.NewClient(*addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		slog.Error("bench", "error", err)
		os.Exit(2)
	}
	defer conn.Close()
	client := assistantv1.NewAssistantServiceClient(conn)

	var tierFilter map[string]bool
	if *tiers != "" {
		tierFilter = map[string]bool{}
		for _, t := range strings.Split(*tiers, ",") {
			tierFilter[strings.TrimSpace(t)] = true
		}
	}

	stats := map[string]*tierStat{}
	precisionByCase := map[string]bool{}

	for _, c := range cases {
		if tierFilter != nil && !tierFilter[c.Tier] {
			continue
		}
		stat, ok := stats[c.Tier]
		if !ok {
			stat = &tierStat{}
			stats[c.Tier] = stat
		}
		for round := 0; round < *rounds; round++ {
			start := time.Now()
			res := runOnce(context.Background(), client, c, fmt.Sprintf("bench-%s-%d-%d", c.ID, round, time.Now().UnixNano()))
			latency := time.Since(start).Milliseconds()
			// The first round of a case carries the correctness signal.
			if round == 0 {
				stat.total++
				if res {
					stat.precision++
					precisionByCase[c.ID] = true
				}
			}
			stat.latencies = append(stat.latencies, latency)
		}
	}

	fmt.Printf("\nbench: %s (%s, %d rounds/case)\n", *label, *addr, *rounds)
	fmt.Printf("%-10s %8s %8s %8s %12s\n", "tier", "n", "p50 ms", "p95 ms", "tool-precision")
	for _, tier := range sortedTiers(stats) {
		stat := stats[tier]
		ls := append([]int64(nil), stat.latencies...)
		sort.Slice(ls, func(i, j int) bool { return ls[i] < ls[j] })
		p50 := ls[len(ls)*50/100]
		p95 := ls[max(len(ls)*95/100, 1)-1]
		prec := 0.0
		if stat.total > 0 {
			prec = float64(stat.precision) / float64(stat.total) * 100
		}
		fmt.Printf("%-10s %8d %8d %8d %11.1f%%\n", tier, len(ls), p50, p95, prec)
	}
}

type tierStat struct {
	latencies []int64
	precision int
	total     int
}

func runOnce(ctx context.Context, client assistantv1.AssistantServiceClient, c eval.Case, session string) bool {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	stream, err := client.Chat(ctx, &assistantv1.ChatRequest{
		SessionId: session,
		Message:   c.Query,
		Tier:      tierFromCase(c.Tier),
	})
	if err != nil {
		return false
	}

	have := map[string]bool{}
	cardCount := 0
	var text strings.Builder
	for {
		ev, err := stream.Recv()
		if err != nil {
			break
		}
		switch payload := ev.GetEvent().(type) {
		case *assistantv1.ChatResponse_ToolStarted:
			have[payload.ToolStarted.GetTool()] = true
		case *assistantv1.ChatResponse_ProductCards:
			cardCount += len(payload.ProductCards.GetProducts())
		case *assistantv1.ChatResponse_TextDelta:
			text.WriteString(payload.TextDelta.GetText())
		}
	}

	for _, want := range c.ExpectedTools {
		if !have[want] {
			return false
		}
	}
	if c.Refusal && cardCount > 0 {
		return false
	}
	lower := strings.ToLower(text.String())
	for _, want := range c.MustContain {
		if !strings.Contains(lower, strings.ToLower(want)) {
			return false
		}
	}
	return true
}

func tierFromCase(tier string) assistantv1.Tier {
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

func sortedTiers(stats map[string]*tierStat) []string {
	out := make([]string, 0, len(stats))
	for t := range stats {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
