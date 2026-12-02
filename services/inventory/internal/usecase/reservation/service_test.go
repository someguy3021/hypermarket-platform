package reservation

import (
	"context"
	"errors"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/inventory/internal/domain/stock"
)

type fakeRepo struct {
	cmd       ReserveCmd
	res       ReserveResult
	err       error
	released  bool
	stockView StockView
	known     bool
}

func (f *fakeRepo) Reserve(_ context.Context, cmd ReserveCmd) (ReserveResult, error) {
	f.cmd = cmd
	return f.res, f.err
}

func (f *fakeRepo) Release(_ context.Context, _ string) (bool, error) { return f.released, f.err }

func (f *fakeRepo) Get(_ context.Context, _ string) (StockView, bool, error) {
	return f.stockView, f.known, nil
}

func (f *fakeRepo) Upsert(_ context.Context, _ string, _ int32) error { return f.err }

func TestReserveNormalizesItems(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo)
	_, err := svc.Reserve(context.Background(), ReserveCmd{
		OrderID: "11111111-1111-1111-1111-111111111111",
		Items: []stock.ItemQuantity{
			{SKU: "HM-B", Quantity: 2},
			{SKU: "HM-A", Quantity: 1},
			{SKU: "HM-B", Quantity: 3},
		},
	})
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	got := repo.cmd.Items
	if len(got) != 2 {
		t.Fatalf("duplicates not merged: %+v", got)
	}
	if got[0].SKU != "HM-A" || got[0].Quantity != 1 {
		t.Fatalf("items not sorted/merged: %+v", got)
	}
	if got[1].SKU != "HM-B" || got[1].Quantity != 5 {
		t.Fatalf("quantities not summed: %+v", got[1])
	}
}

func TestReserveValidation(t *testing.T) {
	t.Parallel()

	svc := NewService(&fakeRepo{})

	cases := map[string]ReserveCmd{
		"empty order": {Items: []stock.ItemQuantity{{SKU: "A", Quantity: 1}}},
		"no items":    {OrderID: "11111111-1111-1111-1111-111111111111"},
		"bad qty": {OrderID: "11111111-1111-1111-1111-111111111111",
			Items: []stock.ItemQuantity{{SKU: "A", Quantity: 0}}},
		"huge qty": {OrderID: "11111111-1111-1111-1111-111111111111",
			Items: []stock.ItemQuantity{{SKU: "A", Quantity: 1001}}},
		"empty sku": {OrderID: "11111111-1111-1111-1111-111111111111",
			Items: []stock.ItemQuantity{{SKU: "", Quantity: 1}}},
	}
	for name, cmd := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := svc.Reserve(context.Background(), cmd); !errors.Is(err, ErrInvalidQuery) {
				t.Fatalf("want ErrInvalidQuery, got %v", err)
			}
		})
	}
}

func TestReleaseValidation(t *testing.T) {
	t.Parallel()

	if ok, err := NewService(&fakeRepo{}).Release(context.Background(), ""); !errors.Is(err, ErrInvalidQuery) || ok {
		t.Fatalf("want ErrInvalidQuery, got ok=%v err=%v", ok, err)
	}
}

func TestStockUnknownSKU(t *testing.T) {
	t.Parallel()

	_, known, err := NewService(&fakeRepo{}).Stock(context.Background(), "HM-X")
	if err != nil || known {
		t.Fatalf("want known=false, got known=%v err=%v", known, err)
	}
}
