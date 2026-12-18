package httpapi

// T1 handler tests: the public reviews/Q&A surface and the seller's
// answers — through the full router with a scripted reviews port.

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcatalog"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewreviews"
)

func reviewsTestServer(t *testing.T, port *fakeReviewsPort) *httptest.Server {
	t.Helper()
	return httptest.NewServer(newFullRouter(t,
		&fakePort{page: viewcatalog.Page{Items: []view.Product{sampleProduct()}}},
		&fakeCheckoutPort{}, &fakeCartPort{}, port, &fakeAuthPort{}, &fakeAdminPort{}))
}

func TestProductReviewsListAndValidation(t *testing.T) {
	port := &fakeReviewsPort{page: viewreviews.ReviewPage{Reviews: []viewreviews.Review{{
		ID: "r-1", SKU: "HM-A", Author: "Владимир", Rating: 4, Text: "Звук тёплый",
	}}, NextCursor: "tok"}}
	srv := reviewsTestServer(t, port)
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodGet, "/api/v1/reviews?sku=HM-A", "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: status %d", resp.StatusCode)
	}
	reviews, _ := body["reviews"].([]any)
	if len(reviews) != 1 {
		t.Fatalf("reviews drifted: %v", body)
	}

	// A missing sku is rejected by the usecase layer.
	resp2, _ := doJSON(t, srv, http.MethodGet, "/api/v1/reviews", "", "")
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing sku: want 400, got %d", resp2.StatusCode)
	}
}

func TestAddReviewWithIdentity(t *testing.T) {
	port := &fakeReviewsPort{added: viewreviews.Review{ID: "r-2", SKU: "HM-A", VerifiedBuyer: true}}
	srv := reviewsTestServer(t, port)
	defer srv.Close()

	// A signed-in reviewer rides the JWT into user_id.
	resp, body := doJSON(t, srv, http.MethodPost, "/api/v1/reviews", "buyer-token",
		`{"sku":"HM-A","rating":5,"text":"Отличный товар"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add: status %d body %v", resp.StatusCode, body)
	}
	if body["verified_buyer"] != true {
		t.Fatalf("verified buyer flag drifted: %v", body)
	}

	// An empty sku is a client error.
	resp2, _ := doJSON(t, srv, http.MethodPost, "/api/v1/reviews", "", `{"rating":5,"text":"x"}`)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty sku: want 400, got %d", resp2.StatusCode)
	}
}

func TestProductRatingShape(t *testing.T) {
	port := &fakeReviewsPort{rating: viewreviews.Rating{Average: 4.5, Count: 2}}
	srv := reviewsTestServer(t, port)
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodGet, "/api/v1/rating?sku=HM-A", "", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rating: status %d", resp.StatusCode)
	}
	// The rating fields sit flat on the response body.
	if body["count"] != float64(2) || body["average"] == nil {
		t.Fatalf("rating drifted: %v", body)
	}
}

func TestVoteHelpfulReturnsFreshCount(t *testing.T) {
	port := &fakeReviewsPort{votes: 9}
	srv := reviewsTestServer(t, port)
	defer srv.Close()

	resp, body := doJSON(t, srv, http.MethodPost, "/api/v1/reviews/r-1/vote", "",
		`{"voter":"session-1"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || body["helpful_count"] != float64(9) {
		t.Fatalf("vote: status %d body %v", resp.StatusCode, body)
	}

	// A missing voter is a client error.
	resp2, _ := doJSON(t, srv, http.MethodPost, "/api/v1/reviews/r-1/vote", "", `{}`)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing voter: want 400, got %d", resp2.StatusCode)
	}
}

func TestPublicQuestionsAskAndList(t *testing.T) {
	port := &fakeReviewsPort{questions: viewreviews.QuestionPage{Questions: []viewreviews.Question{{
		ID: "q-1", SKU: "HM-A", Author: "Никита", Text: "Подойдёт ли?",
	}}}}
	srv := reviewsTestServer(t, port)
	defer srv.Close()

	// Ask: identity rides the buyer token.
	resp, body := doJSON(t, srv, http.MethodPost, "/api/v1/products/HM-A/questions", "buyer-token",
		`{"text":"Подойдёт ли для стрима?"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("ask: status %d body %v", resp.StatusCode, body)
	}

	// An empty text is a client error.
	resp2, _ := doJSON(t, srv, http.MethodPost, "/api/v1/products/HM-A/questions", "", `{"text":"  "}`)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty text: want 400, got %d", resp2.StatusCode)
	}

	// The public list answers with the questions array.
	resp3, body3 := doJSON(t, srv, http.MethodGet, "/api/v1/products/HM-A/questions", "", "")
	defer resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("list: status %d", resp3.StatusCode)
	}
	qs, _ := body3["questions"].([]any)
	if len(qs) != 1 {
		t.Fatalf("questions drifted: %v", body3)
	}
}

func TestSellerQASurfaceGuardAndAnswer(t *testing.T) {
	port := &fakeReviewsPort{questions: viewreviews.QuestionPage{Questions: []viewreviews.Question{{
		ID: "q-1", SKU: "HM-A", Author: "Никита", Text: "Подойдёт ли?",
	}}, NextCursor: ""}, answered: viewreviews.Question{
		ID: "q-1", AnswerText: "Да, хватит", AnsweredAt: "2026-12-18T10:00:00Z",
	}}
	srv := reviewsTestServer(t, port)
	defer srv.Close()

	// Anonymous on the seller feed → 401.
	resp, _ := doJSON(t, srv, http.MethodGet, "/api/v1/seller/questions", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous: want 401, got %d", resp.StatusCode)
	}

	// The seller lists and answers.
	resp2, body2 := doJSON(t, srv, http.MethodGet, "/api/v1/seller/questions?limit=10", "seller-token", "")
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("seller list: status %d", resp2.StatusCode)
	}
	qs, _ := body2["questions"].([]any)
	if len(qs) != 1 {
		t.Fatalf("seller questions drifted: %v", body2)
	}

	resp3, body3 := doJSON(t, srv, http.MethodPost, "/api/v1/seller/questions/q-1/answer", "seller-token",
		`{"answer_text":"Да, хватит"}`)
	defer resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK || body3["answer_text"] != "Да, хватит" {
		t.Fatalf("answer: status %d body %v", resp3.StatusCode, body3)
	}

	// An empty answer is a client error.
	resp4, _ := doJSON(t, srv, http.MethodPost, "/api/v1/seller/questions/q-1/answer", "seller-token", `{}`)
	resp4.Body.Close()
	if resp4.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty answer: want 400, got %d", resp4.StatusCode)
	}
}

func TestSellerReviewsListAndReplyGuard(t *testing.T) {
	port := &fakeReviewsPort{page: viewreviews.ReviewPage{Reviews: []viewreviews.Review{
		{ID: "r-1", SKU: "HM-A", Rating: 4, Text: "ok"},
	}}}
	srv := reviewsTestServer(t, port)
	defer srv.Close()

	// Anonymous listing → 401 (guard inside sellerIdentity).
	resp, _ := doJSON(t, srv, http.MethodGet, "/api/v1/seller/reviews", "", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous list: want 401, got %d", resp.StatusCode)
	}

	resp2, body2 := doJSON(t, srv, http.MethodGet, "/api/v1/seller/reviews?limit=10", "seller-token", "")
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("seller list: status %d", resp2.StatusCode)
	}
	reviews, _ := body2["reviews"].([]any)
	if len(reviews) != 1 {
		t.Fatalf("seller reviews drifted: %v", body2)
	}

	// Reply needs the reply_text.
	resp3, _ := doJSON(t, srv, http.MethodPost, "/api/v1/seller/reviews/r-1/reply", "seller-token", `{}`)
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty reply: want 400, got %d", resp3.StatusCode)
	}
}
