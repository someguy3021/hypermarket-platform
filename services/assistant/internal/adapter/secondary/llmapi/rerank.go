// rerank.go implements the use case Reranker port over the inference
// gateway's /v1/rerank route (Cohere-style: query + documents → indexed
// relevance scores). Rerank is an optional polish stage — every failure
// degrades to "keep the catalog order" at the call site.
package llmapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	usecase "github.com/someguy3021/hypermarket-platform/services/assistant/internal/usecase/assistant"
)

// RerankModelAlias is the inference-gateway alias the reranker calls
// through (routed server-side to the configured reranking engine).
const RerankModelAlias = "hm.rerank"

// RerankClient implements usecase.Reranker.
type RerankClient struct {
	url   string // base URL of the inference gateway
	model string
	hc    *http.Client
}

// NewRerankClient wires the reranker to the inference gateway.
func NewRerankClient(baseURL string, timeout time.Duration) *RerankClient {
	return &RerankClient{
		url:   baseURL,
		model: RerankModelAlias,
		hc:    &http.Client{Timeout: timeout},
	}
}

type rerankRequest struct {
	Model     string   `json:"model"`
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
}

type rerankResponse struct {
	Results []struct {
		Index          int     `json:"index"`
		RelevanceScore float64 `json:"relevance_score"`
	} `json:"results"`
}

// Rerank implements usecase.Reranker: one relevance score per title, in
// input order.
func (c *RerankClient) Rerank(ctx context.Context, query string, titles []string) ([]float64, error) {
	body, err := json.Marshal(rerankRequest{Model: c.model, Query: query, Documents: titles})
	if err != nil {
		return nil, fmt.Errorf("rerank: marshal: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+"/v1/rerank", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("rerank: request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("rerank: call: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rerank: upstream %d", resp.StatusCode)
	}

	var parsed rerankResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("rerank: decode: %w", err)
	}
	out := make([]float64, len(titles))
	for _, r := range parsed.Results {
		if r.Index < 0 || r.Index >= len(out) {
			return nil, fmt.Errorf("rerank: index %d out of range", r.Index)
		}
		out[r.Index] = r.RelevanceScore
	}
	return out, nil
}

var _ usecase.Reranker = (*RerankClient)(nil)
