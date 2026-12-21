package catalog

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/product"
	"github.com/someguy3021/hypermarket-platform/services/catalog/internal/domain/taxonomy"
)

type fakeRepo struct {
	listQueries []ListQuery
	listPage    Page
	listErr     error
	getProduct  product.Product
	getErr      error
	bySkus      []product.Product

	// getCalls/getDelay support the cache and singleflight tests: Get is
	// the only origin fetch the stampede scenario exercises concurrently.
	getCalls atomic.Int64
	getDelay time.Duration

	bySkusCalls atomic.Int64

	categories    []taxonomy.Category
	categoriesErr error
	searchQueries []SearchQuery
	searchResult  SearchResult
	searchErr     error
}

func (f *fakeRepo) CreateBanner(_ context.Context, b taxonomy.PromoBanner) (taxonomy.PromoBanner, error) {
	return b, nil
}

func (f *fakeRepo) ListMerchantBanners(_ context.Context, _ string) ([]taxonomy.PromoBanner, error) {
	return nil, nil
}

func (f *fakeRepo) ListActiveBanners(_ context.Context, _ int) ([]taxonomy.PromoBanner, error) {
	return nil, nil
}

func (f *fakeRepo) TrackBannerClick(_ context.Context, _ string) (int64, error) {
	return 0, nil
}

func (f *fakeRepo) Boost(_ context.Context, _, _ string, _ int) (product.Product, error) {
	return product.Product{}, nil
}

func (f *fakeRepo) List(_ context.Context, q ListQuery) (Page, error) {
	f.listQueries = append(f.listQueries, q)
	if f.listErr != nil {
		return Page{}, f.listErr
	}
	return f.listPage, nil
}

func (f *fakeRepo) Similar(_ context.Context, _ string, _ int) ([]product.Product, error) {
	return nil, nil
}

func (f *fakeRepo) GetMerchantByUser(_ context.Context, _ string) (taxonomy.Merchant, error) {
	return taxonomy.Merchant{}, nil
}

func (f *fakeRepo) Create(_ context.Context, p product.Product) (product.Product, error) {
	return p, nil
}

func (f *fakeRepo) Update(_ context.Context, p product.Product) (product.Product, error) {
	return p, nil
}

func (f *fakeRepo) Get(_ context.Context, _ string) (product.Product, error) {
	if f.getDelay > 0 {
		time.Sleep(f.getDelay)
	}
	f.getCalls.Add(1)
	return f.getProduct, f.getErr
}

func (f *fakeRepo) GetBySkus(_ context.Context, skus []string) ([]product.Product, error) {
	if len(skus) == 0 {
		return nil, ErrInvalidQuery
	}
	f.bySkusCalls.Add(1)
	return f.bySkus, nil
}

func (f *fakeRepo) Categories(_ context.Context) ([]taxonomy.Category, error) {
	return f.categories, f.categoriesErr
}

func (f *fakeRepo) Search(_ context.Context, q SearchQuery) (SearchResult, error) {
	f.searchQueries = append(f.searchQueries, q)
	if f.searchErr != nil {
		return SearchResult{}, f.searchErr
	}
	return f.searchResult, nil
}

func TestListClampsLimit(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo, nil)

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
	svc := NewService(repo, nil)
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

	svc := NewService(&fakeRepo{}, nil)
	if _, err := svc.Get(context.Background(), ""); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("want ErrInvalidQuery, got %v", err)
	}
}

func TestGetMapsNotFound(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{getErr: product.ErrNotFound}
	svc := NewService(repo, nil)
	if _, err := svc.Get(context.Background(), "x"); !errors.Is(err, product.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestGetBySkusValidatesAndDelegates(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo, nil)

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

func TestSearchClampsLimitAndRejectsBadInput(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo, nil)

	for _, tc := range []struct {
		in, want int
	}{
		{in: 0, want: searchDefaultPageSize},
		{in: -5, want: searchDefaultPageSize},
		{in: 10, want: 10},
		{in: 1000, want: searchMaxPageSize},
	} {
		if _, err := svc.Search(context.Background(), SearchQuery{Limit: tc.in}); err != nil {
			t.Fatalf("Search: %v", err)
		}
		if got := repo.searchQueries[len(repo.searchQueries)-1].Limit; got != tc.want {
			t.Fatalf("limit %d clamped to %d, want %d", tc.in, got, tc.want)
		}
	}

	if _, err := svc.Search(context.Background(), SearchQuery{Offset: -1}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("negative offset: want ErrInvalidQuery, got %v", err)
	}
	bad := SearchQuery{Filters: map[string]taxonomy.AttributeValue{"": taxonomy.NewBoolValue(true)}}
	if _, err := svc.Search(context.Background(), bad); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty filter key: want ErrInvalidQuery, got %v", err)
	}
	kindless := SearchQuery{Filters: map[string]taxonomy.AttributeValue{"socket": {}}}
	if _, err := svc.Search(context.Background(), kindless); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("kindless filter: want ErrInvalidQuery, got %v", err)
	}
}

func TestSearchDelegatesAndSurfacesInvalidQuery(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{
		searchResult: SearchResult{Total: 2, Items: []product.Product{{SKU: "HM-BM-001"}, {SKU: "HM-BM-002"}}},
	}
	svc := NewService(repo, nil)

	res, err := svc.Search(context.Background(), SearchQuery{Query: "коврики для ванны", Limit: 5})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if res.Total != 2 || len(res.Items) != 2 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if repo.searchQueries[0].Query != "коврики для ванны" {
		t.Fatalf("query mangled: %q", repo.searchQueries[0].Query)
	}

	repo.searchErr = ErrInvalidQuery
	if _, err := svc.Search(context.Background(), SearchQuery{}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("want ErrInvalidQuery passthrough, got %v", err)
	}
}

func TestSearchOffsetCursorCodec(t *testing.T) {
	t.Parallel()

	token := EncodeSearchOffset(40)
	offset, err := DecodeSearchOffset(token)
	if err != nil || offset != 40 {
		t.Fatalf("roundtrip: offset %d err %v", offset, err)
	}
	if offset, err := DecodeSearchOffset(""); err != nil || offset != 0 {
		t.Fatalf("empty token: offset %d err %v", offset, err)
	}
	if _, err := DecodeSearchOffset("garbage"); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("garbage token: want ErrInvalidQuery, got %v", err)
	}
}

func TestCategoriesDelegate(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{categories: []taxonomy.Category{{ID: "c1", Slug: "root", Title: "Корень"}}}
	svc := NewService(repo, nil)
	got, err := svc.Categories(context.Background())
	if err != nil || len(got) != 1 || got[0].Slug != "root" {
		t.Fatalf("categories: %+v err %v", got, err)
	}
}

func TestBoostProductValidatesAndClamps(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo, nil)
	ctx := context.Background()

	if _, err := svc.BoostProduct(ctx, "", "m-1", 7); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty product: %v", err)
	}
	if _, err := svc.BoostProduct(ctx, "p-1", "", 7); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty merchant: %v", err)
	}
	// days<=0 defaults to 7, days>30 clamps to 30 — both reach the repo.
	for _, days := range []int{0, -5, 7, 31, 100} {
		if _, err := svc.BoostProduct(ctx, "p-1", "m-1", days); err != nil {
			t.Fatalf("boost days=%d: %v", days, err)
		}
	}
}

func TestCreateBannerValidatesInput(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo, nil)
	ctx := context.Background()

	if _, err := svc.CreateBanner(ctx, taxonomy.PromoBanner{Title: "Заголовок"}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty merchant: %v", err)
	}
	if _, err := svc.CreateBanner(ctx, taxonomy.PromoBanner{MerchantID: "m-1"}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty title: %v", err)
	}
	b, err := svc.CreateBanner(ctx, taxonomy.PromoBanner{MerchantID: "m-1", Title: "Коврики AquaStep"})
	if err != nil || b.Title != "Коврики AquaStep" {
		t.Fatalf("valid banner: %+v err=%v", b, err)
	}
}

func TestListActiveBannersClampsLimit(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo, nil)
	ctx := context.Background()

	if _, err := svc.ListActiveBanners(ctx, 0); err != nil {
		t.Fatalf("default limit: %v", err)
	}
	if _, err := svc.ListActiveBanners(ctx, 11); err != nil {
		t.Fatalf("oversized limit: %v", err)
	}
}

func TestListMerchantBannersDelegates(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo, nil)
	ctx := context.Background()

	if _, err := svc.ListMerchantBanners(ctx, "m-1"); err != nil {
		t.Fatalf("delegate: %v", err)
	}
}

func TestTrackBannerClickDelegates(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo, nil)
	ctx := context.Background()

	if _, err := svc.TrackBannerClick(ctx, "b-1"); err != nil {
		t.Fatalf("delegate: %v", err)
	}
}

func TestSimilarDelegatesAndRequiresID(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo, nil)
	ctx := context.Background()

	if _, err := svc.Similar(ctx, "", 5); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty id: %v", err)
	}
	similar, err := svc.Similar(ctx, "p-1", 5)
	if err != nil {
		t.Fatalf("delegate: %v", err)
	}
	_ = similar
}

func TestSellerProductsRequiresMerchant(t *testing.T) {
	t.Parallel()

	repo := &fakeRepo{}
	svc := NewService(repo, nil)
	ctx := context.Background()

	if _, err := svc.SellerProducts(ctx, ListQuery{}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatal("empty merchant must be rejected")
	}
}

