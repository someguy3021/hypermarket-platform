package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/someguy3021/hypermarket-platform/services/assistant/internal/domain/assistant"
)

// Tool names exposed to the model. Guardrail: these are the ONLY effectful
// surfaces the model can reach, and every one is a scoped catalog/inventory/
// cart query — no free-form data access anywhere.
const (
	ToolSearchProducts  = "search_products"
	ToolGetProduct      = "get_product"
	ToolCheckStock      = "check_stock"
	ToolValidatePcBuild = "validate_pc_build"
	ToolAddToCart       = "add_to_cart"
)

// toolSpecs returns the tool surface for one tier. T1 gets the read-only
// trio; T2 (the agentic tier) additionally gets the build validator and —
// when enabled — the cart writer (the chat session id IS the cart session
// id on the storefront).
func (s *Service) toolSpecs(tier assistant.Tier) []assistant.ToolSpec {
	specs := []assistant.ToolSpec{
		{
			Name:        ToolSearchProducts,
			Description: "Поиск товаров по каталогу. Возвращает до N товаров с ценой и характеристиками.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":     map[string]any{"type": "string", "description": "Поисковый запрос на русском языке"},
					"category":  map[string]any{"type": "string", "description": "Подсказка категории (например: коврики для ванной, процессоры)"},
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
	if tier != assistant.TierSmart {
		return specs
	}

	specs = append(specs, assistant.ToolSpec{
		Name: ToolValidatePcBuild,
		Description: "Проверка совместимости подобранных компонентов ПК (детерминированные правила: сокеты, " +
			"тип памяти, мощность БП, длины и форм-факторы). Сначала найди компоненты search_products, " +
			"затем передай их sku по ролям сюда. Отсутствующую роль просто опусти — она будет помечена.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"cpu":         map[string]any{"type": "string", "description": "sku процессора"},
				"motherboard": map[string]any{"type": "string", "description": "sku материнской платы"},
				"ram":         map[string]any{"type": "string", "description": "sku оперативной памяти"},
				"gpu":         map[string]any{"type": "string", "description": "sku видеокарты"},
				"psu":         map[string]any{"type": "string", "description": "sku блока питания"},
				"ssd":         map[string]any{"type": "string", "description": "sku накопителя"},
				"case":        map[string]any{"type": "string", "description": "sku корпуса"},
			},
		},
	})
	if s.opts.EnableCartTool {
		specs = append(specs, assistant.ToolSpec{
			Name:        ToolAddToCart,
			Description: "Добавить товар в корзину пользователя (sku из search_products/get_product).",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"sku":      map[string]any{"type": "string"},
					"quantity": map[string]any{"type": "number", "description": "Количество, по умолчанию 1"},
				},
				"required": []string{"sku"},
			},
		})
	}
	return specs
}

// toolResult carries what one tool produced: the LLM-facing digest and the
// product cards for the UI.
type toolResult struct {
	digest string
	cards  []Product
}

// execTool dispatches one model-issued tool call. sessionID is the chat
// turn's session — the cart tool writes into the same session cart the
// storefront already uses. Unknown tools and malformed arguments come back
// as an error digest (never a panic and never a raw stack trace for the
// model).
func (s *Service) execTool(ctx context.Context, call assistant.ToolCall, sessionID string) (toolResult, error) {
	switch call.Name {
	case ToolSearchProducts:
		return s.toolSearch(ctx, call.Arguments)
	case ToolGetProduct:
		return s.toolGetProduct(ctx, call.Arguments)
	case ToolCheckStock:
		return s.toolCheckStock(ctx, call.Arguments)
	case ToolValidatePcBuild:
		return s.toolValidatePcBuild(ctx, call.Arguments)
	case ToolAddToCart:
		return s.toolAddToCart(ctx, call.Arguments, sessionID)
	default:
		return toolResult{}, fmt.Errorf("unknown tool %q", call.Name)
	}
}

func (s *Service) toolSearch(ctx context.Context, argsJSON string) (toolResult, error) {
	var args struct {
		Query    string `json:"query"`
		Category string `json:"category"`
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
	res, err := s.deps.Catalog.Search(ctx, q)
	if err != nil {
		return toolResult{}, fmt.Errorf("catalog search failed: %w", err)
	}

	// Optional second retrieval stage (flag-gated): rerank the page by
	// relevance to the query. Failure keeps the original order — rerank is
	// polish, never a hard dependency.
	if s.opts.EnableRerank && s.deps.Reranker != nil && len(res.Items) > 2 {
		res.Items = s.rerankItems(ctx, args.Query, res.Items)
	}

	return toolResult{digest: renderSearchDigest(args.Query, res), cards: res.Items}, nil
}

// rerankItems reorders one search page by the reranker's scores.
func (s *Service) rerankItems(ctx context.Context, query string, items []Product) []Product {
	titles := make([]string, len(items))
	for i, p := range items {
		titles[i] = p.Title
	}
	scores, err := s.deps.Reranker.Rerank(ctx, query, titles)
	if err != nil || len(scores) != len(items) {
		return items // graceful degradation: original catalog order
	}
	indexed := make([]int, len(items))
	for i := range indexed {
		indexed[i] = i
	}
	sort.SliceStable(indexed, func(a, b int) bool { return scores[indexed[a]] > scores[indexed[b]] })
	out := make([]Product, len(items))
	for i, idx := range indexed {
		out[i] = items[idx]
	}
	return out
}

func (s *Service) toolGetProduct(ctx context.Context, argsJSON string) (toolResult, error) {
	var args struct {
		ProductID string `json:"product_id"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return toolResult{}, fmt.Errorf("bad arguments: %w", err)
	}
	p, err := s.deps.Catalog.Get(ctx, args.ProductID)
	if err != nil {
		return toolResult{digest: `{"error":"product not found"}`}, nil
	}
	stock, err := s.deps.Inventory.Stock(ctx, p.SKU)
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
	stock, err := s.deps.Inventory.Stock(ctx, args.SKU)
	if err != nil {
		return toolResult{}, fmt.Errorf("inventory lookup failed: %w", err)
	}
	if stock == nil {
		return toolResult{digest: `{"sku":` + quoteJSON(args.SKU) + `,"available":null}`}, nil
	}
	return toolResult{digest: fmt.Sprintf(`{"sku":%q,"available":%d}`, args.SKU, *stock)}, nil
}

// toolValidatePcBuild runs the deterministic rules engine (pcbuild.go) over
// the role→SKU map the model assembled with search_products.
func (s *Service) toolValidatePcBuild(ctx context.Context, argsJSON string) (toolResult, error) {
	var args map[BuildRole]string
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return toolResult{}, fmt.Errorf("bad arguments: %w", err)
	}

	parts := make(map[BuildRole]Product, len(args))
	var notFound []string
	for role, sku := range args {
		if strings.TrimSpace(sku) == "" {
			continue
		}
		p, err := s.deps.Catalog.Get(ctx, sku)
		if err != nil {
			notFound = append(notFound, fmt.Sprintf("%s: %s", roleTitles[role], sku))
			continue
		}
		parts[role] = p
	}

	report := validatePcBuild(parts)
	if len(notFound) > 0 {
		sort.Strings(notFound)
		for _, nf := range notFound {
			report.Issues = append(report.Issues, BuildIssue{
				Kind: IssueWarning, Detail: "товар не найден в каталоге — " + nf})
		}
		if report.Compatible {
			report.Summary = "Сборка соберётся, но есть замечания."
		}
	}
	return toolResult{digest: renderBuildReport(report)}, nil
}

// toolAddToCart writes into the session cart (the chat session id doubles
// as the cart session id on the storefront).
func (s *Service) toolAddToCart(ctx context.Context, argsJSON string, sessionID string) (toolResult, error) {
	if s.deps.Cart == nil {
		return toolResult{digest: `{"error":"cart tool is disabled"}`}, nil
	}
	var args struct {
		SKU      string  `json:"sku"`
		Quantity float64 `json:"quantity"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return toolResult{}, fmt.Errorf("bad arguments: %w", err)
	}
	if strings.TrimSpace(args.SKU) == "" {
		return toolResult{}, fmt.Errorf("bad arguments: sku is required")
	}
	quantity := int32(args.Quantity)
	if quantity < 1 {
		quantity = 1
	}
	if quantity > 99 {
		quantity = 99
	}
	if err := s.deps.Cart.AddItem(ctx, sessionID, args.SKU, quantity); err != nil {
		return toolResult{}, fmt.Errorf("cart add failed: %w", err)
	}
	return toolResult{digest: fmt.Sprintf(`{"added":%q,"quantity":%d}`, args.SKU, quantity)}, nil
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
	roots, err := s.deps.Catalog.Categories(ctx)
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

// --- exported MCP facade (cmd/assistant-mcp) ------------------------------
// The MCP server serves the same tool surface to external clients; these
// thin wrappers return the LLM-facing digests without the orchestrator.

// Search runs one search_products call and returns its digest.
func (s *Service) Search(ctx context.Context, query string, max int) (string, error) {
	if max <= 0 {
		max = 8
	}
	args, _ := json.Marshal(map[string]any{"query": query})
	res, err := s.toolSearch(ctx, string(args))
	if err != nil {
		return "", err
	}
	return res.digest, nil
}

// GetProduct runs one get_product call and returns its digest.
func (s *Service) GetProduct(ctx context.Context, productID string) (string, error) {
	args, _ := json.Marshal(map[string]string{"product_id": productID})
	res, err := s.toolGetProduct(ctx, string(args))
	if err != nil {
		return "", err
	}
	return res.digest, nil
}

// CheckStock runs one check_stock call and returns its digest.
func (s *Service) CheckStock(ctx context.Context, sku string) string {
	args, _ := json.Marshal(map[string]string{"sku": sku})
	res, err := s.toolCheckStock(ctx, string(args))
	if err != nil {
		return fmt.Sprintf(`{"error":%s}`, quoteJSON(err.Error()))
	}
	return res.digest
}

// ValidateBuild runs one validate_pc_build call and returns its digest.
func (s *Service) ValidateBuild(ctx context.Context, roles ...string) string {
	keys := []string{"cpu", "motherboard", "ram", "gpu", "psu", "ssd", "case"}
	args := map[string]string{}
	for i, role := range keys {
		if i < len(roles) && roles[i] != "" {
			args[role] = roles[i]
		}
	}
	argsJSON, _ := json.Marshal(args)
	res, err := s.toolValidatePcBuild(ctx, string(argsJSON))
	if err != nil {
		return fmt.Sprintf(`{"error":%s}`, quoteJSON(err.Error()))
	}
	return res.digest
}
