package httpapi

// Shared full-router fixture for T1 handler tests: every service wired —
// auth (fake tokens + auth port), admin (fake port), reviews (fake port),
// catalog/checkout/cart (the scripted fakes from handlers_test.go).

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	adminv1 "github.com/someguy3021/hypermarket-platform/api/gen/go/hm/admin/v1"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewadmin"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewauth"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcart"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewreviews"
)

// ---- fake reviews port ----

type fakeReviewsPort struct {
	mu        sync.Mutex
	page      viewreviews.ReviewPage
	rating    viewreviews.Rating
	added     viewreviews.Review
	votes     int64
	asked     viewreviews.Question
	questions viewreviews.QuestionPage
	answered  viewreviews.Question
	err       error
}

func (f *fakeReviewsPort) ListReviews(_ context.Context, _, _ string, _ int) (viewreviews.ReviewPage, error) {
	return f.page, f.err
}

func (f *fakeReviewsPort) Rating(_ context.Context, _ string) (viewreviews.Rating, error) {
	return f.rating, f.err
}

func (f *fakeReviewsPort) AddReview(_ context.Context, _, _ string, _ int32, _ string, _ string) (viewreviews.Review, error) {
	return f.added, f.err
}

func (f *fakeReviewsPort) VoteHelpful(_ context.Context, _, _ string) (int64, error) {
	return f.votes, f.err
}

func (f *fakeReviewsPort) AddReply(_ context.Context, _, _ string) (viewreviews.Review, error) {
	return f.added, f.err
}

func (f *fakeReviewsPort) ListAllReviews(_ context.Context, _ string, _ int) (viewreviews.ReviewPage, error) {
	return f.page, f.err
}

func (f *fakeReviewsPort) AskQuestion(_ context.Context, _, _, _, _ string) (viewreviews.Question, error) {
	return f.asked, f.err
}

func (f *fakeReviewsPort) Questions(_ context.Context, _, _ string, _ int) (viewreviews.QuestionPage, error) {
	return f.questions, f.err
}

func (f *fakeReviewsPort) AllQuestions(_ context.Context, _ string, _ int) (viewreviews.QuestionPage, error) {
	return f.questions, f.err
}

func (f *fakeReviewsPort) AnswerQuestion(_ context.Context, _, _ string) (viewreviews.Question, error) {
	return f.answered, f.err
}

// ---- fake auth port ----

type fakeAuthPort struct {
	userID string
	role   string
	pair   viewauth.TokenPair
	err    error
}

func (f *fakeAuthPort) Register(_ context.Context, _ viewauth.Credentials) (string, error) {
	return f.userID, f.err
}

func (f *fakeAuthPort) Login(_ context.Context, _ viewauth.Credentials) (viewauth.TokenPair, error) {
	return f.pair, f.err
}

func (f *fakeAuthPort) Refresh(_ context.Context, _ string) (viewauth.TokenPair, error) {
	return f.pair, f.err
}

// ---- fake admin port ----

type fakeAdminPort struct {
	mu            sync.Mutex
	orders        *adminv1.ListOrdersResponse
	notifications *adminv1.ListNotificationsResponse
	campaigns     []*adminv1.Campaign
	created       *adminv1.Campaign
	promotions    []*adminv1.Promotion
	err           error
}

func (f *fakeAdminPort) ListOrders(_ context.Context, _, _ string, _ int32) (*adminv1.ListOrdersResponse, error) {
	return f.orders, f.err
}

func (f *fakeAdminPort) SetStock(_ context.Context, _ string, _ int32) error { return f.err }

func (f *fakeAdminPort) ListNotifications(_ context.Context, _ string, _ int32) (*adminv1.ListNotificationsResponse, error) {
	return f.notifications, f.err
}

func (f *fakeAdminPort) CreateCampaign(_ context.Context, name string, discount int32, _ []string, _, _ string) (*adminv1.Campaign, error) {
	if f.created != nil {
		return f.created, nil
	}
	return &adminv1.Campaign{Id: "camp-1", Name: name, DiscountPercent: discount, Active: true}, f.err
}

func (f *fakeAdminPort) ListCampaigns(_ context.Context) ([]*adminv1.Campaign, error) {
	return f.campaigns, f.err
}

func (f *fakeAdminPort) SetCampaignActive(_ context.Context, _ string, _ bool) error { return f.err }

func (f *fakeAdminPort) DeleteCampaign(_ context.Context, _ string) error { return f.err }

func (f *fakeAdminPort) GetActivePromotions(_ context.Context, _ []string) ([]*adminv1.Promotion, error) {
	return f.promotions, f.err
}

// newFullRouter wires every service with scripted fakes. Tokens:
// seller-token / admin-token / buyer-token / garbage (see fakeTokens).
func newFullRouter(t *testing.T, port *fakePort, checkout *fakeCheckoutPort, cart *fakeCartPort,
	reviews *fakeReviewsPort, auth *fakeAuthPort, admin *fakeAdminPort) http.Handler {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	NewRouter(Config{RequestTimeout: time.Second, MaxConcurrent: 10, CORSOrigins: []string{"http://localhost:3000"}},
		viewcatalog.NewService(port, log),
		viewcheckout.NewService(checkout),
		viewcart.NewService(cart),
		viewauth.NewService(fakeTokens{}, auth),
		viewadmin.NewService(admin),
		nil, // assistant: nil exercises the degrade paths
		viewreviews.NewService(reviews),
		AssistantConfig{}, log)(r)
	return r
}

func fullTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(newFullRouter(t,
		&fakePort{page: viewcatalog.Page{Items: []view.Product{sampleProduct()}}},
		&fakeCheckoutPort{},
		&fakeCartPort{},
		&fakeReviewsPort{},
		&fakeAuthPort{},
		&fakeAdminPort{},
	))
}
