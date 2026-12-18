package taxonomy

// PromoBanner is a self-serve merchant banner (S7): one carousel slot on
// the storefront home, with honest impression/click counters.
type PromoBanner struct {
	ID          string
	MerchantID  string
	Title       string
	Subtitle    string
	CTAHref     string
	ColorFrom   string
	ColorTo     string
	Active      bool
	Impressions int64
	Clicks      int64
}
