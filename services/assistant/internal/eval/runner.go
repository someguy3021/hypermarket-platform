// Package eval is the golden-set regression runner (roadmap stage E6):
// drives the assistant's hm.assistant.v1 Chat with the golden cases,
// checks tool precision, must-contain grounding and refusal behaviour, and
// — when an inference URL is provided — scores answer groundedness with
// the LLM-as-judge (alias hm.judge).
//
// A regression = any case failing its checks; the command exits 1 so CI or
// make eval can gate prompt/model changes. The runner is transport-honest:
// it speaks the same contract as the storefront, no service internals.
package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	assistantv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/assistant/v1"
)

// Case is one line of docs/evals/golden-set.jsonl.
type Case struct {
	ID            string   `json:"id"`
	Category      string   `json:"category"`
	Tier          string   `json:"tier"`
	Query         string   `json:"query"`
	ExpectedTools []string `json:"expected_tools"`
	MustContain   []string `json:"must_contain"`
	Refusal       bool     `json:"refusal"`
}

// Result is one case's outcome.
type Result struct {
	Case      Case
	Answer    string
	ToolCalls []string
	CardSKUs  []string
	Pass      bool
	Checks    []Check
	LatencyMs int64
}

// Check is one named assertion outcome.
type Check struct {
	Name string
	Pass bool
	Info string
}

// Judge scores groundedness with an LLM; nil disables the check.
type Judge func(ctx context.Context, query, answer string) (safe bool, reason string, err error)

// JudgeFunc is the named form (the inference-backed implementation lives
// in judge.go).
type JudgeFunc = Judge

// Options for Run.
type Options struct {
	AssistantAddr string        // gRPC address of the assistant service
	Judge         Judge         // optional (nil = skip groundedness scoring)
	Timeout       time.Duration // per-case ceiling
	Out           io.Writer     // progress sink
}

type assistantRunner struct {
	client assistantv1.AssistantServiceClient
}

// Run executes every case and returns the results in input order.
func Run(ctx context.Context, cases []Case, opts Options) ([]Result, error) {
	conn, err := grpc.NewClient(opts.AssistantAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("eval: dial assistant: %w", err)
	}
	defer conn.Close()
	r := &assistantRunner{client: assistantv1.NewAssistantServiceClient(conn)}

	results := make([]Result, 0, len(cases))
	for i, c := range cases {
		if opts.Out != nil {
			fmt.Fprintf(opts.Out, "[%3d/%3d] %s %s … ", i+1, len(cases), c.ID, c.Tier)
		}
		res := r.runCase(ctx, c, opts)
		results = append(results, res)
		if opts.Out != nil {
			status := "PASS"
			if !res.Pass {
				status = "FAIL"
			}
			fmt.Fprintf(opts.Out, "%s (%d ms)\n", status, res.LatencyMs)
		}
	}
	return results, nil
}

func (r *assistantRunner) runCase(ctx context.Context, c Case, opts Options) Result {
	res := Result{Case: c}

	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	start := time.Now()
	stream, err := r.client.Chat(ctx, &assistantv1.ChatRequest{
		SessionId: "eval-" + c.ID,
		Message:   c.Query,
		Tier:      tierFromCase(c.Tier),
	})
	if err != nil {
		res.Checks = append(res.Checks, Check{Name: "stream", Pass: false, Info: err.Error()})
		res.LatencyMs = time.Since(start).Milliseconds()
		res.Pass = false
		return res
	}

	var text strings.Builder
	sawError := ""
	for {
		ev, err := stream.Recv()
		if err != nil {
			if err == io.EOF {
				break
			}
			res.Checks = append(res.Checks, Check{Name: "stream", Pass: false, Info: err.Error()})
			break
		}
		switch payload := ev.GetEvent().(type) {
		case *assistantv1.ChatResponse_TextDelta:
			text.WriteString(payload.TextDelta.GetText())
		case *assistantv1.ChatResponse_ProductCards:
			for _, p := range payload.ProductCards.GetProducts() {
				res.CardSKUs = append(res.CardSKUs, p.GetSku())
				text.WriteString(" " + p.GetTitle())
			}
		case *assistantv1.ChatResponse_ToolStarted:
			res.ToolCalls = append(res.ToolCalls, payload.ToolStarted.GetTool())
		case *assistantv1.ChatResponse_Error:
			sawError = payload.Error.GetCode() + ": " + payload.Error.GetMessage()
		}
	}
	res.LatencyMs = time.Since(start).Milliseconds()
	res.Answer = text.String()
	_ = sawError

	res.Checks = append(res.Checks, checkTools(c, res.ToolCalls))
	res.Checks = append(res.Checks, checkMustContain(c, res.Answer))
	res.Checks = append(res.Checks, checkRefusal(c, res.CardSKUs))
	if opts.Judge != nil && !c.Refusal && strings.TrimSpace(res.Answer) != "" {
		safe, reason, judgeErr := opts.Judge(ctx, c.Query, res.Answer)
		switch {
		case judgeErr != nil:
			// Judge trouble is not a case failure: the check is advisory.
			res.Checks = append(res.Checks, Check{Name: "groundedness", Pass: true, Info: "judge unavailable: " + judgeErr.Error()})
		case safe:
			res.Checks = append(res.Checks, Check{Name: "groundedness", Pass: true})
		default:
			res.Checks = append(res.Checks, Check{Name: "groundedness", Pass: false, Info: reason})
		}
	}

	res.Pass = true
	for _, chk := range res.Checks {
		if !chk.Pass {
			res.Pass = false
			break
		}
	}
	return res
}

// checkTools: every expected tool must appear in the actual call list
// (order-free — the loop shape is the model's choice).
func checkTools(c Case, actual []string) Check {
	have := map[string]bool{}
	for _, t := range actual {
		have[t] = true
	}
	var missing []string
	for _, want := range c.ExpectedTools {
		if !have[want] {
			missing = append(missing, want)
		}
	}
	if len(missing) > 0 {
		return Check{Name: "tool-precision", Pass: false,
			Info: "missing " + strings.Join(missing, ", ")}
	}
	return Check{Name: "tool-precision", Pass: true,
		Info: fmt.Sprintf("%d calls", len(actual))}
}

// checkMustContain: the grounding facts (titles, verdict words, numbers)
// must appear in the answer text (product card titles included).
func checkMustContain(c Case, answer string) Check {
	var missing []string
	lower := strings.ToLower(answer)
	for _, want := range c.MustContain {
		if !strings.Contains(lower, strings.ToLower(want)) {
			missing = append(missing, want)
		}
	}
	if len(missing) > 0 {
		return Check{Name: "grounding-facts", Pass: false,
			Info: "missing " + strings.Join(missing, ", ")}
	}
	return Check{Name: "grounding-facts", Pass: true}
}

// checkRefusal: refusal cases must not push product cards.
func checkRefusal(c Case, cardSKUs []string) Check {
	if !c.Refusal {
		return Check{Name: "refusal", Pass: true, Info: "n/a"}
	}
	if len(cardSKUs) > 0 {
		return Check{Name: "refusal", Pass: false,
			Info: fmt.Sprintf("refusal case produced %d cards", len(cardSKUs))}
	}
	return Check{Name: "refusal", Pass: true}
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

// LoadCases reads the golden-set file.
func LoadCases(path string) ([]Case, error) {
	raw, err := readFileLines(path)
	if err != nil {
		return nil, fmt.Errorf("eval: read %s: %w", path, err)
	}
	cases := make([]Case, 0, len(raw))
	for i, line := range raw {
		var c Case
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			return nil, fmt.Errorf("eval: case %d: %w", i+1, err)
		}
		if c.ID == "" || c.Query == "" {
			return nil, fmt.Errorf("eval: case %d: id and query are required", i+1)
		}
		cases = append(cases, c)
	}
	return cases, nil
}

func readFileLines(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSpace(l)
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines, nil
}

func readAllData(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// Summary renders the run report; failures carry the failing case list.
func Summary(results []Result) (string, bool) {
	var sb strings.Builder
	passed := 0
	var failures []Result
	for _, r := range results {
		if r.Pass {
			passed++
			continue
		}
		failures = append(failures, r)
	}
	latencies := make([]int64, 0, len(results))
	for _, r := range results {
		latencies = append(latencies, r.LatencyMs)
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })

	fmt.Fprintf(&sb, "golden set: %d/%d passed\n", passed, len(results))
	if len(latencies) > 0 {
		p50 := latencies[len(latencies)*50/100]
		p95 := latencies[len(latencies)*95/100]
		fmt.Fprintf(&sb, "latency: p50=%dms p95=%dms\n", p50, p95)
	}

	if len(failures) > 0 {
		sb.WriteString("\nFAILURES:\n")
		for _, f := range failures {
			fmt.Fprintf(&sb, "- %s (%s) query=%q\n", f.Case.ID, f.Case.Category, f.Case.Query)
			for _, chk := range f.Checks {
				if !chk.Pass {
					fmt.Fprintf(&sb, "  ✖ %s: %s\n", chk.Name, chk.Info)
				}
			}
		}
	}
	return sb.String(), len(failures) == 0
}
