package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/someguy3021/hypermarket-platform/services/gateway/internal/usecase/viewauth"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// bearer extracts the Authorization: Bearer token.
func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// requireAdmin gates the admin surface: a valid access token with the
// admin role. Without an auth secret configured the routes stay disabled.
func (h *handlers) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.authView == nil || h.admin == nil {
			writeJSON(w, http.StatusNotImplemented, errorResponse{Error: "admin surface disabled (no JWT secret configured)"})
			return
		}
		id, err := h.authView.IdentityFrom(r.Context(), bearer(r))
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "invalid or missing access token"})
			return
		}
		if id.Role != "admin" {
			writeJSON(w, http.StatusForbidden, errorResponse{Error: "admin role required"})
			return
		}
		next(w, r)
	}
}

func writeProtoJSON(w http.ResponseWriter, code int, m proto.Message) {
	buf, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(m)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "marshal failed"})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write(buf)
}

func (h *handlers) adminListOrders(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	resp, err := h.admin.ListOrders(r.Context(), r.URL.Query().Get("user_id"), r.URL.Query().Get("cursor"), int32(limit))
	if err != nil {
		h.log.Error("admin list orders failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "admin upstream unavailable"})
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

func (h *handlers) adminSetStock(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SKU       string `json:"sku"`
		Available int32  `json:"available"`
	}
	if err := jsonDecode(r, &req); err != nil || req.SKU == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "sku and available are required"})
		return
	}
	if err := h.admin.SetStock(r.Context(), req.SKU, req.Available); err != nil {
		h.log.Error("admin set stock failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "admin upstream unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *handlers) adminListNotifications(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	resp, err := h.admin.ListNotifications(r.Context(), r.URL.Query().Get("cursor"), int32(limit))
	if err != nil {
		h.log.Error("admin list notifications failed", "error", err)
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "admin upstream unavailable"})
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

// authRegister proxies hm.auth.v1 Register.
func (h *handlers) authRegister(w http.ResponseWriter, r *http.Request) {
	var req viewauth.Credentials
	if err := jsonDecode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}
	userID, err := h.authView.Register(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"user_id": userID})
}

// authLogin proxies hm.auth.v1 Login.
func (h *handlers) authLogin(w http.ResponseWriter, r *http.Request) {
	var req viewauth.Credentials
	if err := jsonDecode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}
	pair, err := h.authView.Login(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "bad credentials or invalid request"})
		return
	}
	writeJSON(w, http.StatusOK, pair)
}

// authRefresh proxies hm.auth.v1 Refresh (rotation).
func (h *handlers) authRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := jsonDecode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}
	pair, err := h.authView.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "session revoked or invalid request"})
		return
	}
	writeJSON(w, http.StatusOK, pair)
}
