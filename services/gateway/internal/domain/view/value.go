package view

// Value is one typed attribute value in storefront shapes (mirrors the
// catalog contract's typed values).
type Value struct {
	Kind   string // "string", "number", "bool"
	String string
	Number float64
	Bool   bool
}

// FacetValue is one aggregation bucket of a filterable attribute.
type FacetValue struct {
	Value Value
	Label string
	Count int64
}

// Facet is one filterable attribute aggregated over a search scope.
type Facet struct {
	Key    string
	Title  string
	Values []FacetValue
}
