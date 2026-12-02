package checkout

import "context"

// Promotion is one active SKU discount resolved at order time.
type Promotion struct {
	SKU             string
	DiscountPercent int32
	CampaignID      string
}

// PromotionsPort is the driven port to the admin service's campaign
// registry. Implementations must degrade loudly: an unknown campaign state
// must not silently change prices (checkout applies only what admin
// reports active right now).
type PromotionsPort interface {
	GetActivePromotions(ctx context.Context, skus []string) ([]Promotion, error)
}
