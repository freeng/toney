package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"user_persona/internal/platform/httpx"
	"user_persona/internal/platform/metrics"
	"user_persona/services/user-service/internal/domain"
)

type Handler struct {
	service userServicer
	metrics *metrics.Registry
}

type userServicer interface {
	Init(ctx context.Context, rawPhone string) (*domain.User, error)
	GetByID(ctx context.Context, userID int64) (*domain.User, error)
	GetByPhone(ctx context.Context, rawPhone string) (*domain.User, error)
}

func NewHandler(service userServicer, registry *metrics.Registry) *Handler {
	return &Handler{
		service: service,
		metrics: registry,
	}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Handle("/metrics", h.metrics.Handler())
	mux.HandleFunc("/users/init", h.handleInit)
	mux.HandleFunc("/users/by-phone/", h.handleGetByPhone)
	mux.HandleFunc("/users/", h.handleGetByID)
	return mux
}

type initRequest struct {
	Phone string `json:"phone"`
}

func (h *Handler) handleInit(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var request initRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	user, err := h.service.Init(r.Context(), request.Phone)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httpx.WriteJSON(w, http.StatusOK, user)
}

func (h *Handler) handleGetByPhone(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	rawPhone := strings.TrimPrefix(r.URL.Path, "/users/by-phone/")
	user, err := h.service.GetByPhone(r.Context(), rawPhone)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if user == nil {
		httpx.WriteError(w, http.StatusNotFound, "user not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, user)
}

func (h *Handler) handleGetByID(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	rawID := strings.TrimPrefix(r.URL.Path, "/users/")
	userID, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	user, err := h.service.GetByID(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if user == nil {
		httpx.WriteError(w, http.StatusNotFound, "user not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, user)
}
