// taxonomy.go implements the taxonomy side of the catalog Repository port:
// the category tree, hybrid faceted search, and filter validation against
// the category's effective attribute definitions (own defs + ancestors').
package postgres

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/usecase/catalog"
)

// Hybrid score weights: lexical (ts_rank) is the base, trigram similarity
// rescues typos and inflections the stemmer misses, semantic cosine
// similarity contributes when an embedding is available.
const (
	weightLexical  = 1.0
	weightTrigram  = 0.5
	weightSemantic = 0.7
	// facetValueLimit caps one facet bucket list.
	facetValueLimit = 20
)

// Search implements catalog.Repository: one hybrid search page with facets.
// The filter whitelist is the category's effective definitions; unknown or
// non-filterable keys and wrongly-typed values are invalid queries, never
// SQL input. The query text is embedded once and shared by the page, count
// and every facet query.
func (r *ProductRepository) Search(ctx context.Context, q catalog.SearchQuery) (catalog.SearchResult, error) {
	vec := r.embedQuery(ctx, q.Query)

	b, err := r.buildScope(ctx, q, vec)
	if err != nil {
		return catalog.SearchResult{}, err
	}

	total, err := r.searchCount(ctx, b)
	if err != nil {
		return catalog.SearchResult{}, err
	}
	items, err := r.searchPage(ctx, b, q, vec)
	if err != nil {
		return catalog.SearchResult{}, err
	}
	if err := r.loadAttributes(ctx, items); err != nil {
		return catalog.SearchResult{}, err
	}
	facets, err := r.searchFacets(ctx, q, vec)
	if err != nil {
		return catalog.SearchResult{}, err
	}

	res := catalog.SearchResult{Items: items, Facets: facets, Total: total}
	if len(items) == q.Limit && q.Offset+q.Limit < int(total) {
		res.NextCursor = catalog.EncodeSearchOffset(q.Offset + q.Limit)
	}
	return res, nil
}

// embedQuery returns the query embedding, or nil when there is no text, no
// embedder, or the embedder failed (semantic half degrades to lexical).
func (r *ProductRepository) embedQuery(ctx context.Context, query string) []float32 {
	if r.embedder == nil || strings.TrimSpace(query) == "" {
		return nil
	}
	vec, err := r.embedder.Embed(ctx, []string{query})
	if err != nil || len(vec) != 1 {
		r.log.WarnContext(ctx, "query embedding unavailable, lexical only", "error", err)
		return nil
	}
	return vec[0]
}

// Categories implements catalog.Repository: the whole tree, nested in Go.
func (r *ProductRepository) Categories(ctx context.Context) ([]taxonomy.Category, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, parent_id, slug, title FROM categories ORDER BY slug`)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()

	type node struct {
		taxonomy.Category
		parent string
	}
	nodes := make([]node, 0, 32)
	for rows.Next() {
		var (
			id       string
			parentID *string
			slug     string
			title    string
		)
		if err := rows.Scan(&id, &parentID, &slug, &title); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		n := node{Category: taxonomy.Category{ID: id, Slug: slug, Title: title}}
		if parentID != nil {
			n.parent = *parentID
		}
		nodes = append(nodes, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}

	byID := make(map[string]*node, len(nodes))
	for i := range nodes {
		byID[nodes[i].ID] = &nodes[i]
	}
	// Collect root indices first: a root's Category must be copied only
	// after all its children are attached (a child sorted after its parent
	// would otherwise vanish from the returned tree).
	var rootIdx []int
	for i := range nodes {
		n := &nodes[i]
		if n.parent == "" {
			rootIdx = append(rootIdx, i)
			continue
		}
		p, ok := byID[n.parent]
		if !ok {
			return nil, fmt.Errorf("category %s: parent %s missing", n.ID, n.parent)
		}
		p.Children = append(p.Children, n.Category)
	}
	roots := make([]taxonomy.Category, 0, len(rootIdx))
	for _, i := range rootIdx {
		roots = append(roots, nodes[i].Category)
	}
	return roots, nil
}

// --- scope building -------------------------------------------------------

// scopeBuilder assembles the shared SQL pieces of one search request: the
// recursive category-subtree CTE and the WHERE conditions. Every placeholder
// is a numbered $N produced by addArg — user input never reaches the query
// as SQL text.
type scopeBuilder struct {
	cte  string // "" or "WITH RECURSIVE subtree AS (...)"
	cond []string
	args []any
}

// buildScope validates filters against effective defs and assembles
// conditions. queryVec is the precomputed query embedding (may be nil).
func (r *ProductRepository) buildScope(ctx context.Context, q catalog.SearchQuery, queryVec []float32) (*scopeBuilder, error) {
	defs, err := r.effectiveDefs(ctx, q.CategoryID)
	if err != nil {
		return nil, err
	}

	b := &scopeBuilder{}

	// Category subtree CTE + condition.
	if q.CategoryID != "" {
		var exists bool
		if err := r.pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM categories WHERE id = $1)`, q.CategoryID).Scan(&exists); err != nil {
			return nil, fmt.Errorf("check category: %w", err)
		}
		if !exists {
			return nil, fmt.Errorf("%w: unknown category", catalog.ErrInvalidQuery)
		}
		b.cte = `WITH RECURSIVE subtree AS (
			SELECT id FROM categories WHERE id = ` + b.addArg(q.CategoryID) + `
			UNION ALL
			SELECT c.id FROM categories c JOIN subtree s ON c.parent_id = s.id
		)`
		b.cond = append(b.cond, "p.category_id IN (SELECT id FROM subtree)")
	}

	// Filters: whitelist + type validation, one EXISTS condition each.
	for key, v := range q.Filters {
		def, ok := defs[key]
		if !ok || !def.Filterable {
			return nil, fmt.Errorf("%w: filter %q is not filterable here", catalog.ErrInvalidQuery, key)
		}
		if err := def.Validate(v); err != nil {
			return nil, fmt.Errorf("%w: %s", catalog.ErrInvalidQuery, err.Error())
		}
		defArg := b.addArg(def.ID)
		switch def.Type {
		case taxonomy.TypeString, taxonomy.TypeEnum:
			valArg := b.addArg(v.String)
			b.cond = append(b.cond, fmt.Sprintf(
				"EXISTS (SELECT 1 FROM product_attributes pa WHERE pa.product_id = p.id AND pa.attribute_def_id = %s AND pa.value_string = %s)",
				defArg, valArg))
		case taxonomy.TypeNumber:
			valArg := b.addArg(v.Number)
			b.cond = append(b.cond, fmt.Sprintf(
				"EXISTS (SELECT 1 FROM product_attributes pa WHERE pa.product_id = p.id AND pa.attribute_def_id = %s AND pa.value_number = %s)",
				defArg, valArg))
		case taxonomy.TypeBool:
			valArg := b.addArg(v.Bool)
			b.cond = append(b.cond, fmt.Sprintf(
				"EXISTS (SELECT 1 FROM product_attributes pa WHERE pa.product_id = p.id AND pa.attribute_def_id = %s AND pa.value_bool = %s)",
				defArg, valArg))
		}
	}

	// Price bounds.
	if q.PriceMin != nil {
		b.cond = append(b.cond, fmt.Sprintf("p.price_minor >= %s", b.addArg(q.PriceMin.MinorUnits)))
	}
	if q.PriceMax != nil {
		b.cond = append(b.cond, fmt.Sprintf("p.price_minor <= %s", b.addArg(q.PriceMax.MinorUnits)))
	}

	// Free text: full-text match OR trigram similarity (typo tolerance).
	// The tsquery binds words with OR: a marketplace query is conversational
	// ("какие есть в продаже коврики для ванны") and must not require every
	// word; ts_rank ordering keeps multi-word hits ahead. websearch_to_tsquery
	// tolerates garbage tokens, so joining raw words with " or " is safe.
	if strings.TrimSpace(q.Query) != "" {
		tq := b.addArg(q.Query)
		tqOr := b.addArg(strings.Join(strings.Fields(q.Query), " or "))
		b.cond = append(b.cond, fmt.Sprintf(
			"(p.search_vector @@ websearch_to_tsquery('russian', %s) OR lower(p.title || ' ' || p.brand) %% lower(%s))",
			tqOr, tq))
	}
	return b, nil
}

func (b *scopeBuilder) addArg(v any) string {
	b.args = append(b.args, v)
	return "$" + strconv.Itoa(len(b.args))
}

func (b *scopeBuilder) where() string {
	if len(b.cond) == 0 {
		return "TRUE"
	}
	return strings.Join(b.cond, " AND ")
}

// effectiveDefs returns the definitions visible from a category (its own and
// every ancestor's). Empty categoryID = all definitions. When a descendant
// redefines a key the nearest (deepest) definition wins — rows are scanned
// shallow-first so the map overwrite lands on the deepest.
func (r *ProductRepository) effectiveDefs(ctx context.Context, categoryID string) (map[string]taxonomy.AttributeDef, error) {
	var query string
	var args []any
	if categoryID != "" {
		query = `WITH RECURSIVE sub AS (
			SELECT id, 0 AS depth FROM categories WHERE id = $1
			UNION ALL
			SELECT c.id, s.depth + 1 FROM categories c JOIN sub s ON c.parent_id = s.id
		)
		SELECT d.id, d.category_id, d.key, d.title, d.type, d.unit, d.required, d.filterable, d.enum_values
		FROM attribute_defs d JOIN sub s ON d.category_id = s.id
		ORDER BY s.depth ASC`
		args = append(args, categoryID)
	} else {
		query = `SELECT d.id, d.category_id, d.key, d.title, d.type, d.unit, d.required, d.filterable, d.enum_values
		FROM attribute_defs d`
	}
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("load attribute defs: %w", err)
	}
	defer rows.Close()

	defs := make(map[string]taxonomy.AttributeDef, 16)
	for rows.Next() {
		var d taxonomy.AttributeDef
		var t string
		if err := rows.Scan(&d.ID, &d.CategoryID, &d.Key, &d.Title, &t, &d.Unit,
			&d.Required, &d.Filterable, &d.EnumValues); err != nil {
			return nil, fmt.Errorf("scan attribute def: %w", err)
		}
		d.Type = taxonomy.AttributeType(t)
		defs[d.Key] = d
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load attribute defs: %w", err)
	}
	return defs, nil
}

// --- count / page / facets ------------------------------------------------

func (r *ProductRepository) searchCount(ctx context.Context, b *scopeBuilder) (int64, error) {
	query := b.cte + `
SELECT count(*) FROM products p WHERE ` + b.where()
	var total int64
	if err := r.pool.QueryRow(ctx, query, b.args...).Scan(&total); err != nil {
		return 0, fmt.Errorf("search count: %w", err)
	}
	return total, nil
}

// scoreExpr is the hybrid ranking expression; the text argument and the
// optional query-vector argument are already bound by the caller. The vector
// placeholder is cast at BOTH occurrences (a bare "$n IS NOT NULL" would
// leave the parameter type undetermined — SQLSTATE 42P08).
func scoreExpr(tqArg, vecArg string) string {
	return fmt.Sprintf(`(
		CASE WHEN %s <> '' THEN
			%g * ts_rank(p.search_vector, websearch_to_tsquery('russian', %s))
			+ %g * similarity(lower(p.title || ' ' || p.brand), lower(%s))
			+ CASE WHEN p.embedding IS NOT NULL AND (%s)::vector IS NOT NULL
				THEN %g * (1 - (p.embedding <=> (%s)::vector))
				ELSE 0 END
		ELSE 0 END
	)`, tqArg, weightLexical, tqArg, weightTrigram, tqArg, vecArg, weightSemantic, vecArg)
}

func (r *ProductRepository) searchPage(ctx context.Context, b *scopeBuilder, q catalog.SearchQuery, queryVec []float32) ([]product.Product, error) {
	hasText := strings.TrimSpace(q.Query) != ""
	sort := q.Sort
	if sort == catalog.SortRelevance && !hasText {
		sort = catalog.SortNewest
	}

	tqArg := b.addArg(q.Query)
	vecArg := b.addArg(nil)
	if queryVec != nil {
		b.args[len(b.args)-1] = vectorLiteral(queryVec)
	}

	order := "p.created_at DESC, p.id DESC"
	switch sort {
	case catalog.SortRelevance:
		order = "score DESC, p.id DESC"
	case catalog.SortPriceAsc:
		order = "p.price_minor ASC, p.id DESC"
	case catalog.SortPriceDesc:
		order = "p.price_minor DESC, p.id DESC"
	}

	query := b.cte + fmt.Sprintf(`
SELECT %s, %s AS score
FROM products p
WHERE %s
ORDER BY %s
OFFSET %s LIMIT %s`,
		productColumns, scoreExpr(tqArg, vecArg), b.where(), order,
		b.addArg(q.Offset), b.addArg(q.Limit+1))

	rows, err := r.pool.Query(ctx, query, b.args...)
	if err != nil {
		return nil, fmt.Errorf("search page: %w", err)
	}
	defer rows.Close()

	items := make([]product.Product, 0, q.Limit)
	for rows.Next() {
		// One extra trailing score column beyond productColumns.
		p, _, err := scanProductWithScore(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search page: %w", err)
	}
	if len(items) > q.Limit {
		items = items[:q.Limit]
	}
	return items, nil
}

// searchFacets aggregates every filterable attribute over the scope with its
// own filter removed (facet counts answer "what else can I pick here").
// Each facet gets a fresh scope builder: arg numbering is per-query.
func (r *ProductRepository) searchFacets(ctx context.Context, q catalog.SearchQuery, queryVec []float32) ([]catalog.Facet, error) {
	defs, err := r.effectiveDefs(ctx, q.CategoryID)
	if err != nil {
		return nil, err
	}

	facets := make([]catalog.Facet, 0, len(defs))
	for key, def := range defs {
		if !def.Filterable {
			continue
		}
		sub := cloneQueryWithoutFilter(q, key)
		sb, err := r.buildScope(ctx, sub, queryVec)
		if err != nil {
			return nil, err
		}
		defArg := sb.addArg(def.ID)
		query := sb.cte + fmt.Sprintf(`
SELECT pa.value_string, pa.value_number, pa.value_bool, count(*) AS cnt
FROM products p
JOIN product_attributes pa ON pa.product_id = p.id AND pa.attribute_def_id = %s
WHERE %s
GROUP BY 1, 2, 3
ORDER BY cnt DESC
LIMIT %d`, defArg, sb.where(), facetValueLimit)

		rows, err := r.pool.Query(ctx, query, sb.args...)
		if err != nil {
			return nil, fmt.Errorf("facet %s: %w", key, err)
		}
		values, err := collectFacetValues(rows, def)
		rows.Close()
		if err != nil {
			return nil, fmt.Errorf("facet %s: %w", key, err)
		}
		if len(values) > 0 {
			facets = append(facets, catalog.Facet{Key: def.Key, Title: def.Title, Values: values})
		}
	}
	return facets, nil
}

func collectFacetValues(rows pgxRows, def taxonomy.AttributeDef) ([]catalog.FacetValue, error) {
	out := make([]catalog.FacetValue, 0, 8)
	for rows.Next() {
		var (
			s   *string
			n   *float64
			bl  *bool
			cnt int64
		)
		if err := rows.Scan(&s, &n, &bl, &cnt); err != nil {
			return nil, fmt.Errorf("scan facet value: %w", err)
		}
		var val taxonomy.AttributeValue
		switch def.Type {
		case taxonomy.TypeEnum, taxonomy.TypeString:
			if s == nil {
				continue
			}
			val = taxonomy.NewStringValue(*s)
		case taxonomy.TypeNumber:
			if n == nil {
				continue
			}
			val = taxonomy.NewNumberValue(*n)
		case taxonomy.TypeBool:
			if bl == nil {
				continue
			}
			val = taxonomy.NewBoolValue(*bl)
		}
		out = append(out, catalog.FacetValue{Value: val, Label: def.Label(val), Count: cnt})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// cloneQueryWithoutFilter copies the query minus one filter key.
func cloneQueryWithoutFilter(q catalog.SearchQuery, key string) catalog.SearchQuery {
	filters := make(map[string]taxonomy.AttributeValue, len(q.Filters))
	for k, v := range q.Filters {
		if k != key {
			filters[k] = v
		}
	}
	q.Filters = filters
	return q
}

// loadAttributes enriches page products with their taxonomy values in one
// batched query.
func (r *ProductRepository) loadAttributes(ctx context.Context, items []product.Product) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	for i, p := range items {
		ids[i] = p.ID
	}
	rows, err := r.pool.Query(ctx, `
SELECT pa.product_id, d.key, d.type, pa.value_string, pa.value_number, pa.value_bool
FROM product_attributes pa
JOIN attribute_defs d ON d.id = pa.attribute_def_id
WHERE pa.product_id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("load attributes: %w", err)
	}
	defer rows.Close()

	byID := make(map[string]product.Product, len(items))
	for i := range items {
		byID[items[i].ID] = items[i]
	}
	for rows.Next() {
		var (
			productID string
			key       string
			t         string
			s         *string
			n         *float64
			bl        *bool
		)
		if err := rows.Scan(&productID, &key, &t, &s, &n, &bl); err != nil {
			return fmt.Errorf("scan attribute: %w", err)
		}
		p, ok := byID[productID]
		if !ok {
			continue
		}
		if p.Attributes == nil {
			p.Attributes = map[string]taxonomy.AttributeValue{}
		}
		switch taxonomy.AttributeType(t) {
		case taxonomy.TypeString, taxonomy.TypeEnum:
			if s != nil {
				p.Attributes[key] = taxonomy.NewStringValue(*s)
			}
		case taxonomy.TypeNumber:
			if n != nil {
				p.Attributes[key] = taxonomy.NewNumberValue(*n)
			}
		case taxonomy.TypeBool:
			if bl != nil {
				p.Attributes[key] = taxonomy.NewBoolValue(*bl)
			}
		}
		byID[productID] = p
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("load attributes: %w", err)
	}
	for i := range items {
		if p, ok := byID[items[i].ID]; ok {
			items[i] = p
		}
	}
	return nil
}

// GetProductAttributes loads one product's attributes (used by Get).
// GetProductAttributes returns the product's attributes in display form:
// definition titles and units attached, ordered by title. Display strings
// format the typed value with its unit ("6.7\u2033", "16 ГБ", "да").
func (r *ProductRepository) GetProductAttributes(ctx context.Context, productID string) ([]taxonomy.ProductAttribute, error) {
	rows, err := r.pool.Query(ctx, `
SELECT d.key, d.title, d.type, d.unit, pa.value_string, pa.value_number, pa.value_bool
FROM product_attributes pa
JOIN attribute_defs d ON d.id = pa.attribute_def_id
WHERE pa.product_id = $1
ORDER BY d.title`, productID)
	if err != nil {
		return nil, fmt.Errorf("load attributes: %w", err)
	}
	defer rows.Close()

	attrs := make([]taxonomy.ProductAttribute, 0, 8)
	for rows.Next() {
		var (
			key, title, t, unit string
			s                   *string
			n                   *float64
			bl                  *bool
		)
		if err := rows.Scan(&key, &title, &t, &unit, &s, &n, &bl); err != nil {
			return nil, fmt.Errorf("scan attribute: %w", err)
		}
		kind := taxonomy.AttributeType(t)
		var v taxonomy.AttributeValue
		display := ""
		switch kind {
		case taxonomy.TypeString, taxonomy.TypeEnum:
			if s != nil {
				v = taxonomy.NewStringValue(*s)
				display = *s
			}
		case taxonomy.TypeNumber:
			if n != nil {
				v = taxonomy.NewNumberValue(*n)
				display = strconv.FormatFloat(*n, 'f', -1, 64)
				if unit != "" {
					display += " " + unit
				}
			}
		case taxonomy.TypeBool:
			if bl != nil {
				v = taxonomy.NewBoolValue(*bl)
				if *bl {
					display = "да"
				} else {
					display = "нет"
				}
			}
		}
		attrs = append(attrs, taxonomy.ProductAttribute{
			Key: key, Title: title, Type: kind, Unit: unit, Value: v, Display: display,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load attributes: %w", err)
	}
	return attrs, nil
}

// vectorLiteral renders a float vector as pgvector's text form "[1,2,3]".
func vectorLiteral(vec []float32) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i, v := range vec {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(strconv.FormatFloat(float64(v), 'g', -1, 32))
	}
	sb.WriteByte(']')
	return sb.String()
}

// Search cursor codec lives in the use case layer (transport adapters
// decode it; see catalog.EncodeSearchOffset).
