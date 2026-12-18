package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/domain/view"
	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewcheckout"
)

// createOrderRequest is the storefront wire form of POST /api/v1/orders.
type createOrderRequest struct {
	UserID         string `json:"user_id"`
	IdempotencyKey string `json:"idempotency_key"`
	Items          []struct {
		SKU      string `json:"sku"`
		Quantity int32  `json:"quantity"`
	} `json:"items"`
	// Checkout-page choices.
	DeliveryMethod string `json:"delivery_method"`
	Address        string `json:"address"`
	PromoCode      string `json:"promo_code"`
}

type orderDTO struct {
	ID             string            `json:"id"`
	Status         string            `json:"status"`
	Items          []orderItemDTO    `json:"items"`
	Total          moneyDTO          `json:"total"`
	FailureReason  string            `json:"failure_reason,omitempty"`
	Insufficient   []insufficientDTO `json:"insufficient,omitempty"`
	PaymentTxID    string            `json:"payment_tx_id,omitempty"`
	DeliveryMethod string            `json:"delivery_method,omitempty"`
	Address        string            `json:"address,omitempty"`
	PromoCode      string            `json:"promo_code,omitempty"`
	DiscountMinor  int64             `json:"discount_minor,omitempty"`
}

type orderItemDTO struct {
	SKU            string   `json:"sku"`
	Title          string   `json:"title"`
	Quantity       int32    `json:"quantity"`
	UnitPrice      moneyDTO `json:"unit_price"`
	ShippingStatus string   `json:"shipping_status,omitempty"`
}

type insufficientDTO struct {
	SKU       string `json:"sku"`
	Requested int32  `json:"requested"`
	Available int32  `json:"available"`
}

func toOrderDTO(o view.Order) orderDTO {
	out := orderDTO{
		ID:             o.ID,
		Status:         o.Status,
		Total:          moneyDTO{MinorUnits: o.Total.MinorUnits, Currency: o.Total.Currency},
		FailureReason:  o.FailureReason,
		PaymentTxID:    o.PaymentTxID,
		DeliveryMethod: o.DeliveryMethod,
		Address:        o.Address,
		PromoCode:      o.PromoCode,
		DiscountMinor:  o.DiscountMinor,
		Items:          make([]orderItemDTO, 0, len(o.Items)),
	}
	for _, it := range o.Items {
		out.Items = append(out.Items, orderItemDTO{
			SKU:            it.SKU,
			Title:          it.Title,
			Quantity:       it.Quantity,
			UnitPrice:      moneyDTO{MinorUnits: it.UnitPrice.MinorUnits, Currency: it.UnitPrice.Currency},
			ShippingStatus: it.ShippingStatus,
		})
	}
	for _, ins := range o.Insufficient {
		out.Insufficient = append(out.Insufficient, insufficientDTO{
			SKU: ins.SKU, Requested: ins.Requested, Available: ins.Available,
		})
	}
	return out
}

func (h *handlers) createOrder(w http.ResponseWriter, r *http.Request) {
	var req createOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}

	items := make([]view.ItemQuantity, 0, len(req.Items))
	for _, it := range req.Items {
		items = append(items, view.ItemQuantity{SKU: it.SKU, Quantity: it.Quantity})
	}

	// The access token is the only trustworthy source of ownership: when a
	// signed-in customer checks out, the JWT subject overrides any
	// client-supplied user_id. Guest orders keep an empty owner.
	if h.authView != nil {
		if id, idErr := h.authView.IdentityFrom(r.Context(), bearer(r)); idErr == nil && id.UserID != "" {
			req.UserID = id.UserID
		}
	}

	o, err := h.checkout.Create(r.Context(), viewcheckout.CreateCmd{
		UserID:         req.UserID,
		Items:          items,
		IdempotencyKey: req.IdempotencyKey,
		DeliveryMethod: req.DeliveryMethod,
		Address:        req.Address,
		PromoCode:      req.PromoCode,
	})
	switch {
	case errors.Is(err, viewcheckout.ErrInvalidQuery):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case errors.Is(err, view.ErrOrderNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "order not found"})
	case err != nil:
		// Writes never degrade: surface the real failure, let the client retry
		// with the same idempotency key.
		h.log.Error("create order failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "checkout unavailable, retry with the same idempotency_key"})
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusCreated, toOrderDTO(o))
	}
}

func (h *handlers) getOrder(w http.ResponseWriter, r *http.Request) {
	o, err := h.checkout.Get(r.Context(), chi.URLParam(r, "id"))
	switch {
	case errors.Is(err, view.ErrOrderNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "order not found"})
	case errors.Is(err, viewcheckout.ErrInvalidQuery):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case err != nil:
		h.log.Error("get order failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "checkout unavailable"})
	default:
		writeJSON(w, http.StatusOK, toOrderDTO(o))
	}
}

// myOrders serves the signed-in customer's order history (keyset pages,
// newest first). Unlike the admin surface it needs no role — any valid
// access token identifies the user whose orders are listed.
func (h *handlers) myOrders(w http.ResponseWriter, r *http.Request) {
	if h.authView == nil {
		writeJSON(w, http.StatusNotImplemented, errorResponse{Error: "order history disabled (no JWT secret configured)"})
		return
	}
	id, err := h.authView.IdentityFrom(r.Context(), bearer(r))
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "invalid or missing access token"})
		return
	}
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil && r.URL.Query().Get("limit") != "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "limit must be an integer"})
		return
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	page, err := h.checkout.List(r.Context(), id.UserID, r.URL.Query().Get("cursor"), limit)
	if errors.Is(err, viewcheckout.ErrInvalidQuery) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request"})
		return
	}
	if err != nil {
		h.log.Error("order history failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "upstream unavailable"})
		return
	}
	items := make([]orderDTO, 0, len(page.Orders))
	for _, o := range page.Orders {
		items = append(items, toOrderDTO(o))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"orders":      items,
		"next_cursor": page.NextCursor,
	})
}

// cancelOrder implements POST /api/v1/orders/{id}/cancel.
func (h *handlers) cancelOrder(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	o, err := h.checkout.Cancel(r.Context(), id)
	switch {
	case errors.Is(err, view.ErrOrderNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "order not found"})
	case errors.Is(err, viewcheckout.ErrInvalidQuery):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case err != nil:
		writeJSON(w, http.StatusConflict, errorResponse{Error: err.Error()})
	default:
		writeJSON(w, http.StatusOK, toOrderDTO(o))
	}
}

// pickupPoints implements GET /api/v1/pickup-points?city=…
func (h *handlers) pickupPoints(w http.ResponseWriter, r *http.Request) {
	points, err := h.checkout.PickupPoints(r.Context(), r.URL.Query().Get("city"))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "upstream unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, points)
}
