package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"user_persona/internal/platform/httpx"
	"user_persona/internal/platform/metrics"
	"user_persona/services/profile-service/internal/domain"
)

type Handler struct {
	service profileServicer
	metrics *metrics.Registry
}

type profileServicer interface {
	GetProfileByPhone(ctx context.Context, phoneValue, actor string) (*domain.Profile, error)
	RebuildProfile(ctx context.Context, userID int64) (*domain.Profile, error)
	RebuildProfilesBatch(ctx context.Context, request domain.ProfileRebuildBatchRequest, actor string) (*domain.ProfileRebuildBatchResponse, error)
	ListProfileRebuildTasks(ctx context.Context, request domain.ProfileRebuildTaskListRequest, actor string) (*domain.ProfileRebuildTaskListResponse, error)
	GetProfileRebuildTaskStats(ctx context.Context, request domain.ProfileRebuildTaskStatsRequest, actor string) (*domain.ProfileRebuildTaskStatsResponse, error)
	GetProfileRebuildTask(ctx context.Context, taskID int64, actor string) (*domain.ProfileRebuildTaskDetail, error)
	GetProfileRebuildTaskFailuresPage(ctx context.Context, taskID int64, page, size int, actor string) (*domain.ProfileRebuildTaskFailurePage, error)
	GetProfileRebuildTaskItemsPage(ctx context.Context, taskID int64, page, size int, statusFilter, actor string) (*domain.ProfileRebuildTaskItemPage, error)
	ExportProfileRebuildTaskCSV(ctx context.Context, taskID int64, statusFilter, actor string) (*domain.ProfileRebuildExport, error)
	CancelProfileRebuildTask(ctx context.Context, taskID int64, actor string) (*domain.ProfileRebuildTaskDetail, error)
	GetProfileByUserID(ctx context.Context, userID int64, actor string) (*domain.Profile, error)
	GetTagsByUserID(ctx context.Context, userID int64) ([]domain.UserTag, error)
	QuerySegments(ctx context.Context, request domain.SegmentQueryRequest, actor string) (*domain.SegmentQueryResponse, error)
	ListSegmentTasks(ctx context.Context, request domain.SegmentTaskListRequest, actor string) (*domain.SegmentTaskListResponse, error)
	GetSegmentTask(ctx context.Context, taskID int64, actor string) (*domain.SegmentTaskDetail, error)
	GetSegmentResultsPage(ctx context.Context, taskID int64, page, size int, actor string) (*domain.SegmentResultPage, error)
	ExportSegmentResultsCSV(ctx context.Context, taskID int64, actor string) (*domain.SegmentExport, error)
}

func NewHandler(service profileServicer, registry *metrics.Registry) *Handler {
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
	mux.HandleFunc("/profiles/by-phone/", h.handleGetProfileByPhone)
	mux.HandleFunc("/profiles/rebuild", h.handleBatchRebuildProfiles)
	mux.HandleFunc("/profiles/rebuild/stats", h.handleGetProfileRebuildTaskStats)
	mux.HandleFunc("/profiles/rebuild/tasks", h.handleListProfileRebuildTasks)
	mux.HandleFunc("/profiles/rebuild/tasks/", h.handleGetProfileRebuildTask)
	mux.HandleFunc("/profiles/rebuild/", h.handleRebuildProfile)
	mux.HandleFunc("/profiles/", h.handleGetProfileByID)
	mux.HandleFunc("/segments", h.handleListSegments)
	mux.HandleFunc("/segments/query", h.handleQuerySegments)
	mux.HandleFunc("/segments/", h.handleGetSegmentTask)
	mux.HandleFunc("/tags/users/", h.handleGetTagsByUserID)
	return mux
}

func (h *Handler) handleGetProfileByPhone(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	actor := r.Header.Get("X-Actor")
	if actor == "" {
		actor = "anonymous"
	}

	phoneValue := strings.TrimPrefix(r.URL.Path, "/profiles/by-phone/")
	profile, err := h.service.GetProfileByPhone(r.Context(), phoneValue, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if profile == nil {
		httpx.WriteError(w, http.StatusNotFound, "profile not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, profile)
}

func (h *Handler) handleRebuildProfile(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	userID, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/profiles/rebuild/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	profile, err := h.service.RebuildProfile(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if profile == nil {
		httpx.WriteError(w, http.StatusNotFound, "profile not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, profile)
}

func (h *Handler) handleBatchRebuildProfiles(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var request domain.ProfileRebuildBatchRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	actor := r.Header.Get("X-Actor")
	if actor == "" {
		actor = "anonymous"
	}

	response, err := h.service.RebuildProfilesBatch(r.Context(), request, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleListProfileRebuildTasks(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	actor := r.Header.Get("X-Actor")
	if actor == "" {
		actor = "anonymous"
	}

	page, err := parsePositiveInt(r.URL.Query().Get("page"), 1)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid page")
		return
	}
	size, err := parsePositiveInt(r.URL.Query().Get("size"), 20)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid size")
		return
	}

	request := domain.ProfileRebuildTaskListRequest{
		Actor:  r.URL.Query().Get("actor"),
		Status: r.URL.Query().Get("status"),
		Scope:  r.URL.Query().Get("scope"),
		Page:   page,
		Size:   size,
	}
	createdFrom, err := parseOptionalTime(r.URL.Query().Get("created_from"), false)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid created_from")
		return
	}
	createdTo, err := parseOptionalTime(r.URL.Query().Get("created_to"), true)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid created_to")
		return
	}
	request.CreatedFrom = createdFrom
	request.CreatedTo = createdTo

	response, err := h.service.ListProfileRebuildTasks(r.Context(), request, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleGetProfileRebuildTaskStats(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	actor := r.Header.Get("X-Actor")
	if actor == "" {
		actor = "anonymous"
	}

	request := domain.ProfileRebuildTaskStatsRequest{
		Actor:  r.URL.Query().Get("actor"),
		Status: r.URL.Query().Get("status"),
		Scope:  r.URL.Query().Get("scope"),
	}
	createdFrom, err := parseOptionalTime(r.URL.Query().Get("created_from"), false)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid created_from")
		return
	}
	createdTo, err := parseOptionalTime(r.URL.Query().Get("created_to"), true)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid created_to")
		return
	}
	request.CreatedFrom = createdFrom
	request.CreatedTo = createdTo

	response, err := h.service.GetProfileRebuildTaskStats(r.Context(), request, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleGetProfileRebuildTask(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	actor := r.Header.Get("X-Actor")
	if actor == "" {
		actor = "anonymous"
	}

	path := strings.TrimPrefix(r.URL.Path, "/profiles/rebuild/tasks/")
	if strings.TrimSpace(path) == "" {
		if r.Method != http.MethodGet {
			httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		h.handleListProfileRebuildTasks(w, r)
		return
	}
	if strings.HasSuffix(path, "/cancel") {
		h.handleCancelProfileRebuildTask(w, r, actor, strings.TrimSuffix(path, "/cancel"))
		return
	}
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if strings.HasSuffix(path, "/export.csv") {
		h.handleExportProfileRebuildTask(w, r, actor, strings.TrimSuffix(path, "/export.csv"))
		return
	}
	if strings.HasSuffix(path, "/items") {
		h.handleGetProfileRebuildTaskItems(w, r, actor, strings.TrimSuffix(path, "/items"))
		return
	}
	if strings.HasSuffix(path, "/failures") {
		h.handleGetProfileRebuildTaskFailures(w, r, actor, strings.TrimSuffix(path, "/failures"))
		return
	}

	taskID, err := strconv.ParseInt(strings.TrimSuffix(path, "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	detail, err := h.service.GetProfileRebuildTask(r.Context(), taskID, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if detail == nil {
		httpx.WriteError(w, http.StatusNotFound, "profile rebuild task not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, detail)
}

func (h *Handler) handleGetProfileRebuildTaskFailures(w http.ResponseWriter, r *http.Request, actor, taskIDRaw string) {
	taskID, err := strconv.ParseInt(strings.TrimSuffix(taskIDRaw, "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	page, err := parsePositiveInt(r.URL.Query().Get("page"), 1)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid page")
		return
	}
	size, err := parsePositiveInt(r.URL.Query().Get("size"), 50)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid size")
		return
	}

	result, err := h.service.GetProfileRebuildTaskFailuresPage(r.Context(), taskID, page, size, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if result == nil {
		httpx.WriteError(w, http.StatusNotFound, "profile rebuild task not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) handleCancelProfileRebuildTask(w http.ResponseWriter, r *http.Request, actor, taskIDRaw string) {
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	taskID, err := strconv.ParseInt(strings.TrimSuffix(taskIDRaw, "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	result, err := h.service.CancelProfileRebuildTask(r.Context(), taskID, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if result == nil {
		httpx.WriteError(w, http.StatusNotFound, "profile rebuild task not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) handleGetProfileRebuildTaskItems(w http.ResponseWriter, r *http.Request, actor, taskIDRaw string) {
	taskID, err := strconv.ParseInt(strings.TrimSuffix(taskIDRaw, "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	page, err := parsePositiveInt(r.URL.Query().Get("page"), 1)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid page")
		return
	}
	size, err := parsePositiveInt(r.URL.Query().Get("size"), 100)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid size")
		return
	}

	result, err := h.service.GetProfileRebuildTaskItemsPage(r.Context(), taskID, page, size, r.URL.Query().Get("status"), actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if result == nil {
		httpx.WriteError(w, http.StatusNotFound, "profile rebuild task not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) handleExportProfileRebuildTask(w http.ResponseWriter, r *http.Request, actor, taskIDRaw string) {
	taskID, err := strconv.ParseInt(strings.TrimSuffix(taskIDRaw, "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	export, err := h.service.ExportProfileRebuildTaskCSV(r.Context(), taskID, r.URL.Query().Get("status"), actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if export == nil {
		httpx.WriteError(w, http.StatusNotFound, "profile rebuild task not found")
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+export.Filename+"\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(export.Content)
}

func (h *Handler) handleGetProfileByID(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	actor := r.Header.Get("X-Actor")
	if actor == "" {
		actor = "anonymous"
	}

	userID, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/profiles/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	profile, err := h.service.GetProfileByUserID(r.Context(), userID, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if profile == nil {
		httpx.WriteError(w, http.StatusNotFound, "profile not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, profile)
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

func (h *Handler) handleQuerySegments(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	actor := r.Header.Get("X-Actor")
	if actor == "" {
		actor = "anonymous"
	}

	var request domain.SegmentQueryRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	response, err := h.service.QuerySegments(r.Context(), request, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleGetSegmentTask(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	actor := r.Header.Get("X-Actor")
	if actor == "" {
		actor = "anonymous"
	}

	segmentPath := strings.TrimPrefix(r.URL.Path, "/segments/")
	if strings.TrimSpace(segmentPath) == "" {
		h.handleListSegmentsWithActor(w, r, actor)
		return
	}
	if strings.HasSuffix(segmentPath, "/export.csv") {
		h.handleExportSegmentResults(w, r, actor, strings.TrimSuffix(segmentPath, "/export.csv"))
		return
	}
	if strings.HasSuffix(segmentPath, "/results") {
		h.handleGetSegmentResults(w, r, actor, strings.TrimSuffix(segmentPath, "/results"))
		return
	}

	taskID, err := strconv.ParseInt(segmentPath, 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	detail, err := h.service.GetSegmentTask(r.Context(), taskID, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if detail == nil {
		httpx.WriteError(w, http.StatusNotFound, "segment task not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, detail)
}

func (h *Handler) handleListSegments(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	actor := r.Header.Get("X-Actor")
	if actor == "" {
		actor = "anonymous"
	}

	h.handleListSegmentsWithActor(w, r, actor)
}

func (h *Handler) handleListSegmentsWithActor(w http.ResponseWriter, r *http.Request, actor string) {
	page, err := parsePositiveInt(r.URL.Query().Get("page"), 1)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid page")
		return
	}
	size, err := parsePositiveInt(r.URL.Query().Get("size"), 20)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid size")
		return
	}

	request := domain.SegmentTaskListRequest{
		Actor:     r.URL.Query().Get("actor"),
		Status:    r.URL.Query().Get("status"),
		SortBy:    r.URL.Query().Get("sort_by"),
		SortOrder: r.URL.Query().Get("sort_order"),
		Page:      page,
		Size:      size,
	}
	createdFrom, err := parseOptionalTime(r.URL.Query().Get("created_from"), false)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid created_from")
		return
	}
	createdTo, err := parseOptionalTime(r.URL.Query().Get("created_to"), true)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid created_to")
		return
	}
	request.CreatedFrom = createdFrom
	request.CreatedTo = createdTo

	response, err := h.service.ListSegmentTasks(r.Context(), request, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleGetSegmentResults(w http.ResponseWriter, r *http.Request, actor, taskIDRaw string) {
	taskID, err := strconv.ParseInt(strings.TrimSuffix(taskIDRaw, "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	page, err := parsePositiveInt(r.URL.Query().Get("page"), 1)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid page")
		return
	}
	size, err := parsePositiveInt(r.URL.Query().Get("size"), 100)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid size")
		return
	}

	result, err := h.service.GetSegmentResultsPage(r.Context(), taskID, page, size, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if result == nil {
		httpx.WriteError(w, http.StatusNotFound, "segment task not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) handleExportSegmentResults(w http.ResponseWriter, r *http.Request, actor, taskIDRaw string) {
	taskID, err := strconv.ParseInt(strings.TrimSuffix(taskIDRaw, "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	export, err := h.service.ExportSegmentResultsCSV(r.Context(), taskID, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if export == nil {
		httpx.WriteError(w, http.StatusNotFound, "segment task not found")
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+export.Filename+"\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(export.Content)
}

func parsePositiveInt(raw string, fallback int) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, err
	}
	return value, nil
}

func parseOptionalTime(raw string, endOfDay bool) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}

	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return &parsed, nil
	}

	if parsed, err := time.ParseInLocation("2006-01-02", raw, time.Local); err == nil {
		if endOfDay {
			parsed = parsed.Add(24*time.Hour - time.Nanosecond)
		}
		return &parsed, nil
	}

	return nil, strconv.ErrSyntax
}
