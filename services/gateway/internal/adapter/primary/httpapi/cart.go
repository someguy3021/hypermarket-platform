package httpapi

import (
	"errors"
	"net/http"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcart"
)

// sessionID extracts the anonymous cart session from the X-Session-Id
// header. The auth service (hm.auth) replaces this with real user identity.
func sessionID(r *http.Request) (string, bool) {
	sid := r.Header.Get("X-Session-Id")
	if sid == "" {
		return "", false
	}
	return sid, true
}

func (h *handlers) addToCart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SKU      string `json:"sku"`
		Quantity int32  `json:"quantity"`
	}
	if err := jsonDecode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}
	sid, ok := sessionID(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "X-Session-Id header is required"})
		return
	}

	cart, err := h.cart.Add(r.Context(), sid, req.SKU, req.Quantity)
	switch {
	case errors.Is(err, viewcart.ErrInvalidQuery):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case err != nil:
		h.log.Error("add to cart failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "cart unavailable"})
	default:
		writeJSON(w, http.StatusOK, cart)
	}
}

func (h *handlers) getCart(w http.ResponseWriter, r *http.Request) {
	sid, ok := sessionID(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "X-Session-Id header is required"})
		return
	}
	cart, err := h.cart.Get(r.Context(), sid)
	if err != nil {
		h.log.Error("get cart failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "cart unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, cart)
}

func (h *handlers) removeCartItem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SKU string `json:"sku"`
	}
	if err := jsonDecode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}
	sid, ok := sessionID(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "X-Session-Id header is required"})
		return
	}
	cart, err := h.cart.Remove(r.Context(), sid, req.SKU)
	switch {
	case errors.Is(err, viewcart.ErrInvalidQuery):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case err != nil:
		h.log.Error("remove cart item failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "cart unavailable"})
	default:
		writeJSON(w, http.StatusOK, cart)
	}
}

func (h *handlers) clearCart(w http.ResponseWriter, r *http.Request) {
	sid, ok := sessionID(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "X-Session-Id header is required"})
		return
	}
	if err := h.cart.Clear(r.Context(), sid); err != nil {
		h.log.Error("clear cart failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "cart unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cleared"})
}
