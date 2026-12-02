package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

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
}

type orderDTO struct {
	ID            string            `json:"id"`
	Status        string            `json:"status"`
	Items         []orderItemDTO    `json:"items"`
	Total         moneyDTO          `json:"total"`
	FailureReason string            `json:"failure_reason,omitempty"`
	Insufficient  []insufficientDTO `json:"insufficient,omitempty"`
	PaymentTxID   string            `json:"payment_tx_id,omitempty"`
}

type orderItemDTO struct {
	SKU       string   `json:"sku"`
	Title     string   `json:"title"`
	Quantity  int32    `json:"quantity"`
	UnitPrice moneyDTO `json:"unit_price"`
}

type insufficientDTO struct {
	SKU       string `json:"sku"`
	Requested int32  `json:"requested"`
	Available int32  `json:"available"`
}

func toOrderDTO(o view.Order) orderDTO {
	out := orderDTO{
		ID:            o.ID,
		Status:        o.Status,
		Total:         moneyDTO{MinorUnits: o.Total.MinorUnits, Currency: o.Total.Currency},
		FailureReason: o.FailureReason,
		PaymentTxID:   o.PaymentTxID,
		Items:         make([]orderItemDTO, 0, len(o.Items)),
	}
	for _, it := range o.Items {
		out.Items = append(out.Items, orderItemDTO{
			SKU:       it.SKU,
			Title:     it.Title,
			Quantity:  it.Quantity,
			UnitPrice: moneyDTO{MinorUnits: it.UnitPrice.MinorUnits, Currency: it.UnitPrice.Currency},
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

	o, err := h.checkout.Create(r.Context(), viewcheckout.CreateCmd{
		UserID:         req.UserID,
		Items:          items,
		IdempotencyKey: req.IdempotencyKey,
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
