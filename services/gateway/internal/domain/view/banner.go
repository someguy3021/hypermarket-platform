package view

// Banner is a self-serve merchant promo banner (S7): one carousel slot on
// the storefront home with honest impression/click counters.
type Banner struct {
	ID          string `json:"id"`
	MerchantID  string `json:"merchant_id,omitempty"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle,omitempty"`
	CTAHref     string `json:"cta_href"`
	ColorFrom   string `json:"color_from"`
	ColorTo     string `json:"color_to"`
	Active      bool   `json:"active"`
	Impressions int64  `json:"impressions"`
	Clicks      int64  `json:"clicks"`
}
