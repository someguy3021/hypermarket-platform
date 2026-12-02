package httpapi

import (
	"context"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/adapter/secondary/admingrpc"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
)

// promosResolver converts admingrpc promotions into a sku->percent map.
type promosResolver struct{ admin *admingrpc.Client }

func (r promosResolver) resolve(ctx context.Context, skus []string) (map[string]int32, error) {
	if r.admin == nil {
		return map[string]int32{}, nil // admin surface disabled
	}
	promos, err := r.admin.GetActivePromotions(ctx, skus)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int32, len(promos))
	for _, p := range promos {
		out[p.SKU] = p.DiscountPercent
	}
	return out, nil
}

// attachPromos decorates the products with active campaign discounts.
// Failure is non-fatal for reads: the page renders without badges.
func (h *handlers) attachPromos(ctx context.Context, items []productDTO) {
	if len(items) == 0 {
		return
	}
	skus := make([]string, 0, len(items))
	for i := range items {
		skus = append(skus, items[i].SKU)
	}
	bySku, err := h.promos.resolve(ctx, skus)
	if err != nil {
		h.log.Debug("promotions resolve failed", "error", err)
		return
	}
	for i := range items {
		if pct, ok := bySku[items[i].SKU]; ok {
			items[i].DiscountPercent = pct
		}
	}
}

// productWithPromo converts a view product with its active discount.
func productWithPromo(h *handlers, p view.Product) productDTO {
	dto := toProductDTO(p)
	h.attachPromos(context.Background(), []productDTO{dto})
	return dto
}
