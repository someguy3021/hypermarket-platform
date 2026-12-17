package httpapi

import (
	"errors"
	"net/http"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcart"
)

// sessionID extracts the anonymous cart session from the X-Session-Id
// header. A signed-in customer (valid Bearer token) owns the user-keyed
// cart instead — the token subject wins over the session id.
func sessionID(r *http.Request) (string, bool) {
	sid := r.Header.Get("X-Session-Id")
	if sid == "" {
		return "", false
	}
	return sid, true
}

// owner resolves the cart owner for the request: the JWT subject when a
// valid token is present, the anonymous session id otherwise.
func (h *handlers) cartOwner(r *http.Request) (sess, userID string, ok bool) {
	sid, present := sessionID(r)
	if !present {
		return "", "", false
	}
	if h.authView != nil {
		if id, err := h.authView.IdentityFrom(r.Context(), bearer(r)); err == nil && id.UserID != "" {
			return sid, id.UserID, true
		}
	}
	return sid, "", true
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
	sid, uid, ok := h.cartOwner(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "X-Session-Id header is required"})
		return
	}

	cart, err := h.cart.Add(r.Context(), sid, uid, req.SKU, req.Quantity)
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
	sid, uid, ok := h.cartOwner(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "X-Session-Id header is required"})
		return
	}
	cart, err := h.cart.Get(r.Context(), sid, uid)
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
	sid, uid, ok := h.cartOwner(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "X-Session-Id header is required"})
		return
	}
	cart, err := h.cart.Remove(r.Context(), sid, uid, req.SKU)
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
	sid, uid, ok := h.cartOwner(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "X-Session-Id header is required"})
		return
	}
	if err := h.cart.Clear(r.Context(), sid, uid); err != nil {
		h.log.Error("clear cart failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "cart unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cleared"})
}

// mergeCart handles POST /api/v1/cart/merge — the sign-in flow moves the
// anonymous session cart into the user's cart. Requires a valid token.
func (h *handlers) mergeCart(w http.ResponseWriter, r *http.Request) {
	sid, ok := sessionID(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "X-Session-Id header is required"})
		return
	}
	if h.authView == nil {
		writeJSON(w, http.StatusNotImplemented, errorResponse{Error: "cart merge disabled (no JWT secret configured)"})
		return
	}
	id, err := h.authView.IdentityFrom(r.Context(), bearer(r))
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "invalid or missing access token"})
		return
	}
	cart, err := h.cart.Merge(r.Context(), sid, id.UserID)
	switch {
	case errors.Is(err, viewcart.ErrInvalidQuery):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case err != nil:
		h.log.Error("cart merge failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "cart unavailable"})
	default:
		writeJSON(w, http.StatusOK, cart)
	}
}

// setCartQuantity implements PATCH /api/v1/cart/items: exact line
// quantity, 0 removes the line.
func (h *handlers) setCartQuantity(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SKU      string `json:"sku"`
		Quantity int32  `json:"quantity"`
	}
	if err := jsonDecode(r, &req); err != nil || req.SKU == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}
	sid, uid, ok := h.cartOwner(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "X-Session-Id header is required"})
		return
	}
	cart, err := h.cart.SetQuantity(r.Context(), sid, uid, req.SKU, req.Quantity)
	switch {
	case errors.Is(err, viewcart.ErrInvalidQuery):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case err != nil:
		h.log.Error("set cart quantity failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "cart unavailable"})
	default:
		writeJSON(w, http.StatusOK, cart)
	}
}
