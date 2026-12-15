package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/domain/assistant"
)

// Tool names exposed to the model. Guardrail: these are the ONLY effectful
// surfaces the model can reach, and every one is a read-only catalog or
// inventory query.
const (
	ToolSearchProducts = "search_products"
	ToolGetProduct     = "get_product"
	ToolCheckStock     = "check_stock"
)

// toolSpecs is the JSON-schema surface shown to the model.
func toolSpecs() []assistant.ToolSpec {
	return []assistant.ToolSpec{
		{
			Name:        ToolSearchProducts,
			Description: "Поиск товаров по каталогу. Возвращает до N товаров с ценой и характеристиками.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":     map[string]any{"type": "string", "description": "Поисковый запрос на русском языке"},
					"category":  map[string]any{"type": "string", "description": "Подсказка категории (например: коврики для ванной, процессоры)"},
					"max_price": map[string]any{"type": "number", "description": "Максимальная цена в рублях"},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        ToolGetProduct,
			Description: "Полная карточка одного товара по id.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"product_id": map[string]any{"type": "string"},
				},
				"required": []string{"product_id"},
			},
		},
		{
			Name:        ToolCheckStock,
			Description: "Доступный остаток товара на складе по sku.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"sku": map[string]any{"type": "string"},
				},
				"required": []string{"sku"},
			},
		},
	}
}

// toolResult carries what one tool produced: the LLM-facing digest and the
// product cards for the UI.
type toolResult struct {
	digest string
	 cards  []Product
}

// execTool dispatches one model-issued tool call against the ports. Unknown
// tools and malformed arguments come back as an error digest (never a panic
// and never a raw stack trace for the model).
func (s *Service) execTool(ctx context.Context, call assistant.ToolCall) (toolResult, error) {
	switch call.Name {
	case ToolSearchProducts:
		return s.toolSearch(ctx, call.Arguments)
	case ToolGetProduct:
		return s.toolGetProduct(ctx, call.Arguments)
	case ToolCheckStock:
		return s.toolCheckStock(ctx, call.Arguments)
	default:
		return toolResult{}, fmt.Errorf("unknown tool %q", call.Name)
	}
}

func (s *Service) toolSearch(ctx context.Context, argsJSON string) (toolResult, error) {
	var args struct {
		Query    string  `json:"query"`
		Category string  `json:"category"`
		MaxPrice float64 `json:"max_price"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return toolResult{}, fmt.Errorf("bad arguments: %w", err)
	}

	q := SearchQuery{Query: args.Query, Limit: 8}
	if args.Category != "" {
		if id := s.resolveCategoryHint(ctx, args.Category); id != "" {
			q.CategoryID = id
		}
	}

	res, err := s.catalog.Search(ctx, q)
	if err != nil {
		return toolResult{}, fmt.Errorf("catalog search failed: %w", err)
	}

	// Price filtering happens via the catalog's facet filter; without a
	// category-scoped price attribute the max_price hint filters post-hoc.
	if args.MaxPrice > 0 {
		filtered := make([]Product, 0, len(res.Items))
		for _, p := range res.Items {
			if float64(p.PriceMinor)/100 <= args.MaxPrice {
				filtered = append(filtered, p)
			}
		}
		res.Items = filtered
	}

	digest := renderSearchDigest(args.Query, res)
	return toolResult{digest: digest, cards: res.Items}, nil
}

func (s *Service) toolGetProduct(ctx context.Context, argsJSON string) (toolResult, error) {
	var args struct {
		ProductID string `json:"product_id"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return toolResult{}, fmt.Errorf("bad arguments: %w", err)
	}
	p, err := s.catalog.Get(ctx, args.ProductID)
	if err != nil {
		return toolResult{digest: `{"error":"product not found"}`}, nil
	}
	stock, err := s.inventory.Stock(ctx, p.SKU)
	stockLine := "остаток неизвестен"
	if err == nil && stock != nil {
		stockLine = fmt.Sprintf("доступно на складе: %d", *stock)
	}
	digest := fmt.Sprintf(`{"id":%q,"sku":%q,"title":%q,"price_minor":%d,"brand":%q,"category":%q,"attributes":%s,"stock":%q}`,
		p.ID, p.SKU, p.Title, p.PriceMinor, p.Brand, p.Category,
		renderAttributesJSON(p), stockLine)
	return toolResult{digest: digest, cards: []Product{p}}, nil
}

func (s *Service) toolCheckStock(ctx context.Context, argsJSON string) (toolResult, error) {
	var args struct {
		SKU string `json:"sku"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return toolResult{}, fmt.Errorf("bad arguments: %w", err)
	}
	stock, err := s.inventory.Stock(ctx, args.SKU)
	if err != nil {
		return toolResult{}, fmt.Errorf("inventory lookup failed: %w", err)
	}
	if stock == nil {
		return toolResult{digest: `{"sku":` + quoteJSON(args.SKU) + `,"available":null}`}, nil
	}
	return toolResult{digest: fmt.Sprintf(`{"sku":%q,"available":%d}`, args.SKU, *stock)}, nil
}

// resolveCategoryHint matches a free-text category hint ("коврики для
// ванной") onto a tree node title/slug. Best effort: no match leaves the
// search unscoped.
func (s *Service) resolveCategoryHint(ctx context.Context, hint string) string {
	hint = strings.ToLower(strings.TrimSpace(hint))
	if hint == "" {
		return ""
	}
	var walk func(nodes []Category) string
	walk = func(nodes []Category) string {
		for _, c := range nodes {
			title := strings.ToLower(c.Title)
			slug := strings.ToLower(c.Slug)
			if title == hint || slug == hint || strings.Contains(title, hint) {
				return c.ID
			}
			if id := walk(c.Children); id != "" {
				return id
			}
		}
		return ""
	}
	return walk(s.categoryTree(ctx))
}

func (s *Service) categoryTree(ctx context.Context) []Category {
	if s.categories != nil {
		return s.categories
	}
	roots, err := s.catalog.Categories(ctx)
	if err != nil {
		return nil
	}
	s.categories = roots
	return roots
}

func renderSearchDigest(query string, res SearchResult) string {
	type item struct {
		ID         string            `json:"id"`
		SKU        string            `json:"sku"`
		Title      string            `json:"title"`
		PriceMinor int64             `json:"price_minor"`
		Brand      string            `json:"brand"`
		Attributes map[string]string `json:"attributes,omitempty"`
	}
	items := make([]item, 0, len(res.Items))
	for _, p := range res.Items {
		attrs := map[string]string{}
		for k, v := range p.Attributes {
			switch v.Kind {
			case "number":
				attrs[k] = strconv.FormatFloat(v.Number, 'g', -1, 64)
			case "bool":
				attrs[k] = strconv.FormatBool(v.Bool)
			default:
				attrs[k] = v.String
			}
		}
		items = append(items, item{ID: p.ID, SKU: p.SKU, Title: p.Title,
			PriceMinor: p.PriceMinor, Brand: p.Brand, Attributes: attrs})
	}
	payload, err := json.Marshal(map[string]any{
		"query": query, "total": res.Total, "items": items,
	})
	if err != nil {
		return `{"items":[],"error":"digest marshal"}`
	}
	return string(payload)
}

func renderAttributesJSON(p Product) string {
	payload, err := json.Marshal(p.Attributes)
	if err != nil {
		return "{}"
	}
	return string(payload)
}

func quoteJSON(s string) string {
	payload, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(payload)
}
