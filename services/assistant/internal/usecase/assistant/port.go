// Package assistant is the application layer of the storefront's chat
// consultant: tier routing, the T0 (search-only) and T1 (grounded LLM tool
// pass) flows and session history. Ports abstract the LLM runtime (the
// inference gateway through an adapter — eino lives there), the catalog and
// inventory services.
package assistant

import (
	"context"

	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/domain/assistant"
)

// CatalogPort abstracts the catalog service's search surface.
type CatalogPort interface {
	// Search runs one hybrid faceted search page.
	Search(ctx context.Context, q SearchQuery) (SearchResult, error)
	// Get returns one product (with attributes) by id.
	Get(ctx context.Context, id string) (Product, error)
	// Categories returns the category tree for hint resolution.
	Categories(ctx context.Context) ([]Category, error)
}

// InventoryPort abstracts the inventory service's stock lookup.
type InventoryPort interface {
	// Stock returns the available level for one SKU (nil, nil when the SKU
	// is unknown).
	Stock(ctx context.Context, sku string) (*int32, error)
}

// CartPort abstracts the cart service's session cart (the add_to_cart tool,
// phase-3 surface: the chat session id IS the cart session id on the
// storefront).
type CartPort interface {
	// AddItem puts one sku+quantity into the session cart.
	AddItem(ctx context.Context, sessionID, sku string, quantity int32) error
}

// Reranker is the optional second retrieval stage (phase-2 surface): the
// adapter calls the inference gateway's /v1/rerank. Implementations must
// degrade gracefully — rerank quality is a polish, never a hard dependency.
type Reranker interface {
	// Rerank returns one relevance score per title, in input order.
	Rerank(ctx context.Context, query string, titles []string) ([]float64, error)
}

// LLMClient abstracts the chat-model runtime behind the inference gateway.
// Implementations live in adapters (the Go one wraps the eino ChatModel);
// the use case stays framework-free.
type LLMClient interface {
	// Complete returns one full answer (tool calls ride on it).
	Complete(ctx context.Context, req assistant.ChatRequest) (assistant.ChatResponse, error)
	// Stream returns a delta channel; the channel closes after the terminal
	// delta (with FinishReason set) or after an Err delta.
	Stream(ctx context.Context, req assistant.ChatRequest) (<-chan assistant.StreamDelta, error)
}

// SessionStore keeps per-session conversation history.
type SessionStore interface {
	// History returns the stored messages for a session (empty when new).
	History(ctx context.Context, sessionID string) []assistant.Message
	// Append extends the session history and refreshes its TTL.
	Append(ctx context.Context, sessionID string, msgs []assistant.Message)
}
