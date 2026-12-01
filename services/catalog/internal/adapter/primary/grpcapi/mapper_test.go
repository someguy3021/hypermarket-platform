package grpcapi

import (
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
)

func TestToProtoProduct(t *testing.T) {
	t.Parallel()

	p, err := product.New(
		"11111111-1111-1111-1111-111111111111",
		"HM-TEST-001",
		"Тестовый товар",
		"Описание",
		"Бренд",
		"Тесты",
		product.Money{MinorUnits: 149990, Currency: "RUB"},
		"",
	)
	if err != nil {
		t.Fatalf("product.New: %v", err)
	}

	got := toProtoProduct(p)
	if got.Id != p.ID || got.Sku != p.SKU || got.Title != p.Title {
		t.Fatalf("field mismatch: %+v", got)
	}
	if got.Price.MinorUnits != 149990 || got.Price.CurrencyCode != "RUB" {
		t.Fatalf("money mismatch: %+v", got.Price)
	}
}
