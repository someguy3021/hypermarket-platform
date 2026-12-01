package product

import (
	"errors"
	"strings"
	"testing"
)

func build(mutate func(*Product)) (Product, error) {
	p := Product{
		ID:       "11111111-1111-1111-1111-111111111111",
		SKU:      "HM-TEST-001",
		Title:    "Тестовый товар",
		Category: "Тесты",
		Price:    Money{MinorUnits: 9900, Currency: "RUB"},
	}
	mutate(&p)
	return New(p.ID, p.SKU, p.Title, p.Description, p.Brand, p.Category, p.Price, p.ImageURL)
}

func TestNewValidProduct(t *testing.T) {
	t.Parallel()

	p, err := build(func(*Product) {})
	if err != nil {
		t.Fatalf("valid product rejected: %v", err)
	}
	if p.SKU != "HM-TEST-001" || p.Price.MinorUnits != 9900 {
		t.Fatalf("unexpected product: %+v", p)
	}
}

func TestNewEnforcesInvariants(t *testing.T) {
	t.Parallel()

	cases := map[string]func(*Product){
		"empty id":        func(p *Product) { p.ID = " " },
		"empty sku":       func(p *Product) { p.SKU = "" },
		"oversize sku":    func(p *Product) { p.SKU = strings.Repeat("x", 65) },
		"empty title":     func(p *Product) { p.Title = "" },
		"oversize title":  func(p *Product) { p.Title = strings.Repeat("т", 301) },
		"empty category":  func(p *Product) { p.Category = "" },
		"negative price":  func(p *Product) { p.Price.MinorUnits = -1 },
		"bad currency":    func(p *Product) { p.Price.Currency = "rub" },
		"short currency":  func(p *Product) { p.Price.Currency = "RU" },
		"oversize brand":  func(p *Product) { p.Brand = strings.Repeat("b", 101) },
		"oversize descr":  func(p *Product) { p.Description = strings.Repeat("d", 5001) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := build(mutate); !errors.Is(err, ErrInvalid) {
				t.Fatalf("want ErrInvalid, got %v", err)
			}
		})
	}
}
