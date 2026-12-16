package view

// Category is one node of the storefront's category tree; roots have an
// empty ParentID.
type Category struct {
	ID       string
	ParentID string
	Slug     string
	Title    string
	Children []Category
}
