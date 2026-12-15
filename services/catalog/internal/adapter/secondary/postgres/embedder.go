// embedder.go is the catalog's semantic-search secondary adapter: an
// OpenAI-compatible embeddings client pointed at the inference gateway, plus
// the EmbeddingSink methods the use case backfill loop drives. Embeddings
// are stored as pgvector text literals — no pgvector Go client needed.
package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
)

// EmbedModelAlias is the inference-gateway alias the catalog embeds through
// (routed server-side to the configured embedding engine).
const EmbedModelAlias = "hm.embed"

// EmbedderClient implements catalog.Embedder over POST /v1/embeddings.
type EmbedderClient struct {
	url   string // base URL, e.g. http://inference:8091
	model string
	hc    *http.Client
}

// NewEmbedderClient wires the embeddings client to an OpenAI-compatible
// base URL (the inference gateway).
func NewEmbedderClient(baseURL string, timeout time.Duration) *EmbedderClient {
	return &EmbedderClient{
		url:   baseURL,
		model: EmbedModelAlias,
		hc:    &http.Client{Timeout: timeout},
	}
}

// embedRequest mirrors the OpenAI embeddings request schema.
type embedRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

// embedResponse mirrors the OpenAI embeddings response schema.
type embedResponse struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
}

// Embed implements catalog.Embedder: one vector per input text, in order.
func (c *EmbedderClient) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	body, err := json.Marshal(embedRequest{Model: c.model, Input: texts})
	if err != nil {
		return nil, fmt.Errorf("embeddings: marshal: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.url+"/v1/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("embeddings: request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("embeddings: call: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embeddings: upstream %d", resp.StatusCode)
	}

	var parsed embedResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("embeddings: decode: %w", err)
	}
	out := make([][]float32, len(texts))
	for _, d := range parsed.Data {
		if d.Index < 0 || d.Index >= len(out) {
			return nil, fmt.Errorf("embeddings: index %d out of range", d.Index)
		}
		out[d.Index] = d.Embedding
	}
	for i, v := range out {
		if len(v) == 0 {
			return nil, fmt.Errorf("embeddings: missing vector for input %d", i)
		}
	}
	return out, nil
}

// ProductsWithoutEmbedding implements catalog.EmbeddingSink.
func (r *ProductRepository) ProductsWithoutEmbedding(ctx context.Context, limit int) ([]product.Product, error) {
	rows, err := r.pool.Query(ctx, `
SELECT `+productColumns+` FROM products
WHERE embedding IS NULL
ORDER BY created_at DESC
LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("products without embedding: %w", err)
	}
	defer rows.Close()

	items := make([]product.Product, 0, limit)
	for rows.Next() {
		p, _, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("products without embedding: %w", err)
	}
	return items, nil
}

// SaveEmbedding implements catalog.EmbeddingSink.
func (r *ProductRepository) SaveEmbedding(ctx context.Context, productID string, vector []float32) error {
	uid, err := uuid.Parse(productID)
	if err != nil {
		return fmt.Errorf("save embedding: %w", err)
	}
	tag, err := r.pool.Exec(ctx,
		`UPDATE products SET embedding = $2::vector WHERE id = $1`, uid, vectorLiteral(vector))
	if err != nil {
		return fmt.Errorf("save embedding: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("save embedding: product %s not found", productID)
	}
	return nil
}
