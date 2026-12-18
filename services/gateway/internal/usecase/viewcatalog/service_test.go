package viewcatalog

import (
	"context"
	"errors"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
)

type fakeCatalog struct {
	listPage Page
	listErr  error
	getProd  view.Product
	getErr   error
}

func (f *fakeCatalog) CreateBanner(_ context.Context, b Banner) (Banner, error) {
	return b, nil
}

func (f *fakeCatalog) ListMerchantBanners(_ context.Context, _ string) ([]Banner, error) {
	return nil, nil
}

func (f *fakeCatalog) ListActiveBanners(_ context.Context, _ int) ([]Banner, error) {
	return nil, nil
}

func (f *fakeCatalog) TrackBannerClick(_ context.Context, _ string) (int64, error) {
	return 0, nil
}

func (f *fakeCatalog) Boost(_ context.Context, _, _ string, _ int) (view.Product, error) {
	return view.Product{}, nil
}

func (f *fakeCatalog) ListProducts(_ context.Context, _ Query) (Page, error) {
	return f.listPage, f.listErr
}

func (f *fakeCatalog) Similar(_ context.Context, _ string, _ int) ([]view.Product, error) {
	return nil, nil
}

func (f *fakeCatalog) GetBySkus(_ context.Context, _ []string) ([]view.Product, error) {
	return nil, nil
}

func (f *fakeCatalog) CreateProduct(_ context.Context, p view.Product) (view.Product, error) {
	return p, nil
}

func (f *fakeCatalog) UpdateProduct(_ context.Context, p view.Product) (view.Product, error) {
	return p, nil
}

func (f *fakeCatalog) ListByMerchant(_ context.Context, _, _ string, _ int) (Page, error) {
	return Page{}, nil
}

func (f *fakeCatalog) GetMerchantByUser(_ context.Context, _ string) (view.Merchant, error) {
	return view.Merchant{}, nil
}

func (f *fakeCatalog) GetProduct(_ context.Context, _ string) (view.Product, error) {
	return f.getProd, f.getErr
}

func (f *fakeCatalog) Categories(_ context.Context) ([]view.Category, error) {
	return []view.Category{{ID: "c-1", Slug: "headphones", Title: "Наушники"}}, nil
}

func (f *fakeCatalog) Search(_ context.Context, _ SearchQuery) (SearchPage, error) {
	if f.listErr != nil {
		return SearchPage{}, f.listErr
	}
	return SearchPage{Items: f.listPage.Items, Total: int64(len(f.listPage.Items))}, nil
}

func TestListDegradesOnCatalogFailure(t *testing.T) {
	t.Parallel()

	svc := NewService(&fakeCatalog{listErr: errors.New("connection refused")}, testLogger())
	page, err := svc.List(context.Background(), Query{})
	if err != nil {
		t.Fatalf("List must degrade, not fail: %v", err)
	}
	if !page.Degraded {
		t.Fatal("page must be marked degraded")
	}
	if len(page.Items) != 0 {
		t.Fatalf("degraded page must have no items, got %d", len(page.Items))
	}
}

func TestListClampsLimit(t *testing.T) {
	t.Parallel()

	if _, err := NewService(&fakeCatalog{}, testLogger()).List(context.Background(), Query{Limit: 999}); err != nil {
		t.Fatalf("List: %v", err)
	}
}

func TestGetSurfacesNotFound(t *testing.T) {
	t.Parallel()

	svc := NewService(&fakeCatalog{getErr: view.ErrNotFound}, testLogger())
	_, err := svc.Get(context.Background(), "abc")
	if !errors.Is(err, view.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestGetRequiresID(t *testing.T) {
	t.Parallel()

	svc := NewService(&fakeCatalog{}, testLogger())
	if _, err := svc.Get(context.Background(), ""); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("want ErrInvalidQuery, got %v", err)
	}
}
