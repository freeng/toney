package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"user_persona/internal/platform/httpx"
	"user_persona/internal/platform/metrics"
	"user_persona/services/tag-service/internal/domain"
)

type Handler struct {
	service tagServicer
	metrics *metrics.Registry
}

type tagServicer interface {
	GetTagsByUserID(ctx context.Context, userID int64) ([]domain.UserTag, error)
	GetTagState(ctx context.Context, userID int64) (*domain.TagState, error)
	RebuildTags(ctx context.Context, userID int64) (*domain.TagState, error)
	QueryUserIDs(ctx context.Context, request domain.TagUserQueryRequest) (*domain.TagUserQueryResponse, error)
	ListRecentActiveUserIDs(ctx context.Context, limit int) (*domain.RecentActiveUsersResponse, error)
}

func NewHandler(service tagServicer, registry *metrics.Registry) *Handler {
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
	mux.HandleFunc("/tags/users/", h.handleGetTagsByUserID)
	mux.HandleFunc("/tag-state/users/recent", h.handleListRecentActiveUsers)
	mux.HandleFunc("/tag-state/users/", h.handleGetTagState)
	mux.HandleFunc("/tags/rebuild/", h.handleRebuildTags)
	mux.HandleFunc("/tag-segments/users/query", h.handleQueryTagUsers)
	return mux
}

func (h *Handler) handleGetTagsByUserID(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	userID, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/tags/users/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	tags, err := h.service.GetTagsByUserID(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": tags})
}

func (h *Handler) handleGetTagState(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	userID, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/tag-state/users/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	state, err := h.service.GetTagState(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if state == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag state not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, state)
}

func (h *Handler) handleListRecentActiveUsers(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	limit := 100
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = parsed
	}

	response, err := h.service.ListRecentActiveUserIDs(r.Context(), limit)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleRebuildTags(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	userID, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/tags/rebuild/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	state, err := h.service.RebuildTags(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if state == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag state not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, state)
}

func (h *Handler) handleQueryTagUsers(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var request domain.TagUserQueryRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	response, err := h.service.QueryUserIDs(r.Context(), request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httpx.WriteJSON(w, http.StatusOK, response)
}
