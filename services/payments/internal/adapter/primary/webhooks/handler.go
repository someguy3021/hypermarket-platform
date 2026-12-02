// Package webhooks is the payments webhook HTTP endpoint: the shape a real
// gateway calls back through. HMAC-SHA256 over the raw body with a shared
// secret; deliveries dedupe by id.
package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/someguy3021/hypermarket-platform/services/payments/internal/usecase/charge"
)

const maxBodyBytes = 1 << 20

type handlers struct {
	svc    *charge.Service
	secret []byte
	log    *slog.Logger
}

// NewRouter mounts POST /webhooks/payment-gateway. Wired by server.Run's
// HTTPRoutes so probes stay on the shared runtime.
func NewRouter(secret string, svc *charge.Service, log *slog.Logger) func(r chi.Router) {
	h := &handlers{svc: svc, secret: []byte(secret), log: log}
	return func(r chi.Router) {
		r.Post("/webhooks/payment-gateway", h.paymentGateway)
	}
}

type webhookBody struct {
	DeliveryID string `json:"delivery_id"`
	OrderID    string `json:"order_id"`
	Status     string `json:"status"`
	TxID       string `json:"tx_id"`
}

func (h *handlers) paymentGateway(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !verifyHMAC(h.secret, body, r.Header.Get("X-Gateway-Signature")) {
		h.log.Warn("webhook signature rejected")
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}

	var payload webhookBody
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	inserted, err := h.svc.ApplyWebhook(r.Context(), payload.DeliveryID, payload.OrderID, payload.Status, payload.TxID)
	if err != nil {
		h.log.Error("webhook apply failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"accepted":  true,
		"duplicate": !inserted,
	})
}

// verifyHMAC is constant-time: signature = hex(HMAC-SHA256(secret, body)).
func verifyHMAC(secret, body []byte, signature string) bool {
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(expected), []byte(signature)) == 1
}
