package webhooks

// Unit tests for the payment webhook: HMAC-SHA256 signature enforcement
// (constant-time verify), payload parsing and the delivery contract. The
// handler takes the concrete *charge.Service, so the test builds a REAL
// service over fake ports.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/money"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/domain/payment"
	"github.com/someguy3021/hypermarket-platform/services/payments/internal/usecase/charge"
)

const whSecret = "whsec-shared"

type fakeGateway struct{}

func (fakeGateway) Attempt(_ context.Context, _ string, _ money.Money) (charge.GatewayResult, error) {
	return charge.GatewayResult{TxID: "gwtx-test"}, nil
}

type fakeRepo struct{}

func (fakeRepo) UpsertPending(_ context.Context, p payment.Payment) (payment.Payment, error) {
	return p, nil
}
func (fakeRepo) Save(_ context.Context, _ payment.Payment) error         { return nil }
func (fakeRepo) Get(_ context.Context, _ string) (payment.Payment, error) {
	return payment.Payment{}, payment.ErrNotFound
}

type fakeWebhookStore struct {
	seen map[string]bool
}

func (f *fakeWebhookStore) InsertDelivery(_ context.Context, deliveryID, _, _, _ string) (bool, error) {
	if f.seen == nil {
		f.seen = map[string]bool{}
	}
	if f.seen[deliveryID] {
		return false, nil
	}
	f.seen[deliveryID] = true
	return true, nil
}

func webhookServer(t *testing.T) *httptest.Server {
	t.Helper()
	svc := charge.NewService(fakeGateway{}, fakeRepo{}, &fakeWebhookStore{})
	r := chi.NewRouter()
	NewRouter(whSecret, svc, slog.New(slog.NewTextHandler(io.Discard, nil)))(r)
	return httptest.NewServer(r)
}

func signed(srv *httptest.Server, body string) (*http.Response, error) {
	mac := hmac.New(sha256.New, []byte(whSecret))
	mac.Write([]byte(body))
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/webhooks/payment-gateway",
		strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Gateway-Signature", hex.EncodeToString(mac.Sum(nil)))
	return http.DefaultClient.Do(req)
}

func TestWebhookAcceptsSignedDelivery(t *testing.T) {
	srv := webhookServer(t)
	defer srv.Close()

	resp, err := signed(srv, `{"delivery_id":"d-1","order_id":"o-1","status":"paid","tx_id":"gwtx-1"}`)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("signed delivery: status %d body %s", resp.StatusCode, raw)
	}
	raw, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(raw), `"accepted":true`) {
		t.Fatalf("acceptance contract drifted: %s", raw)
	}
}

func TestWebhookRejectsBadAndTamperedSignature(t *testing.T) {
	srv := webhookServer(t)
	defer srv.Close()

	// A forged signature hex is 401.
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/webhooks/payment-gateway",
		strings.NewReader(`{"delivery_id":"d-2"}`))
	req.Header.Set("X-Gateway-Signature", hex.EncodeToString([]byte("deadbeef")))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("forged signature: want 401, got %d", resp.StatusCode)
	}

	// Tampering: the signature is valid, but the sent body differs from
	// the signed bytes — the HMAC check must catch it.
	body := `{"delivery_id":"d-3","order_id":"o-1","status":"paid","tx_id":"gwtx-1"}`
	mac := hmac.New(sha256.New, []byte(whSecret))
	mac.Write([]byte(body))
	tampered := body[:len(body)-2] + `,"x":1}`
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/webhooks/payment-gateway",
		strings.NewReader(tampered))
	req.Header.Set("X-Gateway-Signature", hex.EncodeToString(mac.Sum(nil)))
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("tampered post: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tampered body: want 401, got %d", resp2.StatusCode)
	}
}

func TestWebhookDuplicateDeliveryIsIdempotent(t *testing.T) {
	srv := webhookServer(t)
	defer srv.Close()

	body := `{"delivery_id":"d-dup","order_id":"o-1","status":"paid","tx_id":"gwtx-1"}`
	for i, wantDuplicate := range []bool{false, true} {
		resp, err := signed(srv, body)
		if err != nil {
			t.Fatalf("delivery %d: %v", i, err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("delivery %d: status %d", i, resp.StatusCode)
		}
		if wantDuplicate && !strings.Contains(string(raw), `"duplicate":true`) {
			t.Fatalf("second delivery must be flagged duplicate: %s", raw)
		}
	}
}
