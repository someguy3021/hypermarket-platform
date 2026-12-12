package catalog

import (
	"context"
	"errors"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
)

type fakeRepo struct {
	listQueries []ListQuery
	listPage    Page
	listErr     error
	getProduct  product.Product
	getErr      error
	bySkus      []product.Product
}

func (f *fakeRepo) List(_ context.Context, q ListQuery) (Page, error) {
	f.listQueries = append(f.listQueries, q)
	if f.listErr != nil {
		return Page{}, f.listErr
	}
	return f.listPage, nil
}

func (f *fakeRepo) Get(_ context.Context, _ string) (product.Product, error) {
	return f.getProduct, f.getErr
}

func (f *fakeRepo) GetBySkus(_ context.Context, skus []string) ([]product.Product, error) {
	if len(skus) == 0 {
		return nil, ErrInvalidQuery
	}
	return f.bySkus, nil
}

func TestListClampsLimit(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo)

	for _, tc := range []struct {
		in, want int
	}{
		{in: 0, want: defaultPageSize},
		{in: -5, want: defaultPageSize},
		{in: 10, want: 10},
		{in: 1000, want: maxPageSize},
	} {
		if _, err := svc.List(context.Background(), ListQuery{Limit: tc.in}); err != nil {
			t.Fatalf("List: %v", err)
		}
		got := repo.listQueries[len(repo.listQueries)-1].Limit
		if got != tc.want {
			t.Fatalf("limit %d clamped to %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestListPassesCursorOpaque(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo)
	const token = "b2FwYXF1ZV90b2tlbg=="

	if _, err := svc.List(context.Background(), ListQuery{Cursor: token}); err != nil {
		t.Fatalf("List: %v", err)
	}
	if got := repo.listQueries[0].Cursor; got != token {
		t.Fatalf("cursor mangled: %q", got)
	}
}

func TestGetRequiresID(t *testing.T) {
	t.Parallel()

	svc := NewService(&fakeRepo{})
	if _, err := svc.Get(context.Background(), ""); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("want ErrInvalidQuery, got %v", err)
	}
}

func TestGetMapsNotFound(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{getErr: product.ErrNotFound}
	svc := NewService(repo)
	if _, err := svc.Get(context.Background(), "x"); !errors.Is(err, product.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestGetBySkusValidatesAndDelegates(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo)

	if _, err := svc.GetBySkus(context.Background(), nil); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty skus: want ErrInvalidQuery, got %v", err)
	}
	repo.bySkus = []product.Product{{SKU: "HM-BK-001"}}
	got, err := svc.GetBySkus(context.Background(), []string{"HM-BK-001"})
	if err != nil {
		t.Fatalf("GetBySkus: %v", err)
	}
	if len(got) != 1 || got[0].SKU != "HM-BK-001" {
		t.Fatalf("unexpected result: %+v", got)
	}
}
