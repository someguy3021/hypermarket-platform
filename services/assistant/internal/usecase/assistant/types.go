package assistant

import "strconv"

// View shapes over the catalog contract. The assistant owns these mirrors
// (services cannot import each other's internal packages), and the gRPC
// secondary adapter maps hm.catalog.v1 onto them.

// Value is one typed attribute value.
type Value struct {
	Kind   string  // "string", "number", "bool"
	String string
	Number float64
	Bool   bool
}

// Product is the assistant's view of a catalog product.
type Product struct {
	ID          string
	SKU         string
	Title       string
	Description string
	Brand       string
	Category    string
	PriceMinor  int64
	Currency    string
	ImageURL    string
	Attributes  map[string]Value
}

// AttributeLines renders the product's attributes as readable lines
// ("socket: AM5") for the model context.
func (p Product) AttributeLines() []string {
	out := make([]string, 0, len(p.Attributes))
	for key, v := range p.Attributes {
		var val string
		switch v.Kind {
		case "number":
			val = strconv.FormatFloat(v.Number, 'g', -1, 64)
		case "bool":
			val = strconv.FormatBool(v.Bool)
		default:
			val = v.String
		}
		out = append(out, key+": "+val)
	}
	return out
}

// Category is one node of the catalog tree.
type Category struct {
	ID       string
	ParentID string
	Slug     string
	Title    string
	Children []Category
}

// SearchQuery is one catalog search request from the assistant.
type SearchQuery struct {
	Query      string
	CategoryID string
	Filters    map[string]Value
	Limit      int
}

// SearchResult is one search page.
type SearchResult struct {
	Items []Product
	Total int64
}
