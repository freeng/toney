package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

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
	ListTagRules(ctx context.Context, request domain.TagRuleListRequest) ([]domain.TagRule, error)
	GetTagRule(ctx context.Context, id int64) (*domain.TagRule, error)
	CreateTagRule(ctx context.Context, request domain.TagRuleUpsertRequest, actor string) (*domain.TagRule, error)
	UpdateTagRule(ctx context.Context, id int64, request domain.TagRuleUpsertRequest, actor string) (*domain.TagRule, error)
	PreviewAdhocTagRule(ctx context.Context, request domain.TagRulePreviewRequest) (*domain.TagRulePreviewResponse, error)
	PreviewStoredTagRule(ctx context.Context, id int64, request domain.TagRulePreviewRequest) (*domain.TagRulePreviewResponse, error)
	ReplayAdhocTagRule(ctx context.Context, request domain.TagRuleReplayRequest) (*domain.TagRuleReplayResponse, error)
	ReplayStoredTagRule(ctx context.Context, id int64, request domain.TagRuleReplayRequest) (*domain.TagRuleReplayResponse, error)
	DetectAdhocTagRuleConflicts(ctx context.Context, request domain.TagRuleConflictRequest) (*domain.TagRuleConflictResponse, error)
	DetectStoredTagRuleConflicts(ctx context.Context, id int64, request domain.TagRuleConflictRequest) (*domain.TagRuleConflictResponse, error)
	SubmitTagRule(ctx context.Context, id int64, actor string) (*domain.TagRule, error)
	ApproveTagRule(ctx context.Context, id int64, actor string, request domain.TagRuleReviewRequest) (*domain.TagRule, error)
	RejectTagRule(ctx context.Context, id int64, actor string, request domain.TagRuleReviewRequest) (*domain.TagRule, error)
	ArchiveTagRule(ctx context.Context, id int64, actor string, request domain.TagRuleReviewRequest) (*domain.TagRule, error)
	RestoreTagRule(ctx context.Context, id int64, actor string, request domain.TagRuleRestoreRequest) (*domain.TagRule, error)
	RollbackTagRuleVersion(ctx context.Context, id int64, version int, actor string, request domain.TagRuleRollbackRequest) (*domain.TagRule, error)
	ListTagRuleVersions(ctx context.Context, id int64) ([]domain.TagRuleVersion, error)
	ListTagRuleAuditLogs(ctx context.Context, request domain.TagRuleAuditListRequest) (*domain.TagRuleAuditListResponse, error)
	RebuildTags(ctx context.Context, userID int64) (*domain.TagState, error)
	RebuildTagsBatch(ctx context.Context, request domain.TagRebuildBatchRequest, actor string) (*domain.TagRebuildBatchResponse, error)
	ListTagRebuildTasks(ctx context.Context, request domain.TagRebuildTaskListRequest) (*domain.TagRebuildTaskListResponse, error)
	GetTagRebuildTaskStats(ctx context.Context, request domain.TagRebuildTaskStatsRequest) (*domain.TagRebuildTaskStatsResponse, error)
	GetTagRebuildTask(ctx context.Context, taskID int64) (*domain.TagRebuildTaskDetail, error)
	GetTagRebuildTaskFailuresPage(ctx context.Context, taskID int64, page, size int) (*domain.TagRebuildTaskFailurePage, error)
	CancelTagRebuildTask(ctx context.Context, taskID int64, actor string) (*domain.TagRebuildTaskDetail, error)
	GetTagRebuildTaskItemsPage(ctx context.Context, taskID int64, page, size int, statusFilter string) (*domain.TagRebuildTaskItemPage, error)
	ExportTagRebuildTaskCSV(ctx context.Context, taskID int64, statusFilter string) (*domain.TagRebuildExport, error)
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
	mux.HandleFunc("/tag-rules", h.handleTagRules)
	mux.HandleFunc("/tag-rules/audit", h.handleTagRuleAuditList)
	mux.HandleFunc("/tag-rules/conflicts", h.handleTagRuleConflicts)
	mux.HandleFunc("/tag-rules/preview", h.handleTagRulePreview)
	mux.HandleFunc("/tag-rules/replay", h.handleTagRuleReplay)
	mux.HandleFunc("/tag-rules/", h.handleTagRule)
	mux.HandleFunc("/tags/users/", h.handleGetTagsByUserID)
	mux.HandleFunc("/tag-state/users/recent", h.handleListRecentActiveUsers)
	mux.HandleFunc("/tag-state/users/", h.handleGetTagState)
	mux.HandleFunc("/tags/rebuild", h.handleBatchRebuildTags)
	mux.HandleFunc("/tags/rebuild/stats", h.handleGetTagRebuildTaskStats)
	mux.HandleFunc("/tags/rebuild/tasks", h.handleListTagRebuildTasks)
	mux.HandleFunc("/tags/rebuild/tasks/", h.handleGetTagRebuildTask)
	mux.HandleFunc("/tags/rebuild/", h.handleRebuildTags)
	mux.HandleFunc("/tag-segments/users/query", h.handleQueryTagUsers)
	return mux
}

func (h *Handler) handleTagRules(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	switch r.Method {
	case http.MethodGet:
		request := domain.TagRuleListRequest{
			TagCode: r.URL.Query().Get("tag_code"),
			Status:  r.URL.Query().Get("status"),
		}
		if raw := strings.TrimSpace(r.URL.Query().Get("enabled")); raw != "" {
			enabled, err := strconv.ParseBool(raw)
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, "invalid enabled")
				return
			}
			request.Enabled = &enabled
		}

		items, err := h.service.ListTagRules(r.Context(), request)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		var request domain.TagRuleUpsertRequest
		if err := httpx.DecodeJSON(r, &request); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid json")
			return
		}

		rule, err := h.service.CreateTagRule(r.Context(), request, actorFromHeader(r))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, rule)
	default:
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) handleTagRule(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/tag-rules/"), "/")
	if path == "" {
		httpx.WriteError(w, http.StatusBadRequest, "invalid rule id")
		return
	}
	if strings.Contains(path, "/versions/") && strings.HasSuffix(path, "/rollback") {
		h.handleRollbackTagRuleVersion(w, r, path)
		return
	}
	if strings.HasSuffix(path, "/conflicts") {
		h.handleStoredTagRuleConflicts(w, r, strings.TrimSuffix(path, "/conflicts"))
		return
	}
	if strings.HasSuffix(path, "/replay") {
		h.handleStoredTagRuleReplay(w, r, strings.TrimSuffix(path, "/replay"))
		return
	}
	if strings.HasSuffix(path, "/preview") {
		h.handleStoredTagRulePreview(w, r, strings.TrimSuffix(path, "/preview"))
		return
	}
	if strings.HasSuffix(path, "/versions") {
		h.handleTagRuleVersions(w, r, strings.TrimSuffix(path, "/versions"))
		return
	}
	if strings.HasSuffix(path, "/audit") {
		h.handleTagRuleAudit(w, r, strings.TrimSuffix(path, "/audit"))
		return
	}
	if strings.HasSuffix(path, "/submit") {
		h.handleSubmitTagRule(w, r, strings.TrimSuffix(path, "/submit"))
		return
	}
	if strings.HasSuffix(path, "/approve") {
		h.handleReviewTagRule(w, r, strings.TrimSuffix(path, "/approve"), "approve")
		return
	}
	if strings.HasSuffix(path, "/reject") {
		h.handleReviewTagRule(w, r, strings.TrimSuffix(path, "/reject"), "reject")
		return
	}
	if strings.HasSuffix(path, "/archive") {
		h.handleReviewTagRule(w, r, strings.TrimSuffix(path, "/archive"), "archive")
		return
	}
	if strings.HasSuffix(path, "/restore") {
		h.handleRestoreTagRule(w, r, strings.TrimSuffix(path, "/restore"))
		return
	}

	id, err := strconv.ParseInt(path, 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid rule id")
		return
	}

	switch r.Method {
	case http.MethodGet:
		rule, err := h.service.GetTagRule(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		if rule == nil {
			httpx.WriteError(w, http.StatusNotFound, "tag rule not found")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, rule)
	case http.MethodPut:
		var request domain.TagRuleUpsertRequest
		if err := httpx.DecodeJSON(r, &request); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid json")
			return
		}

		rule, err := h.service.UpdateTagRule(r.Context(), id, request, actorFromHeader(r))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		if rule == nil {
			httpx.WriteError(w, http.StatusNotFound, "tag rule not found")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, rule)
	default:
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) handleTagRulePreview(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var request domain.TagRulePreviewRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	response, err := h.service.PreviewAdhocTagRule(r.Context(), request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleTagRuleReplay(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var request domain.TagRuleReplayRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	response, err := h.service.ReplayAdhocTagRule(r.Context(), request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleTagRuleConflicts(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var request domain.TagRuleConflictRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	response, err := h.service.DetectAdhocTagRuleConflicts(r.Context(), request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleStoredTagRulePreview(w http.ResponseWriter, r *http.Request, raw string) {
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(raw), "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid rule id")
		return
	}

	var request domain.TagRulePreviewRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	response, err := h.service.PreviewStoredTagRule(r.Context(), id, request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if response == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag rule not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleStoredTagRuleReplay(w http.ResponseWriter, r *http.Request, raw string) {
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(raw), "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid rule id")
		return
	}

	var request domain.TagRuleReplayRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	response, err := h.service.ReplayStoredTagRule(r.Context(), id, request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if response == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag rule not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleStoredTagRuleConflicts(w http.ResponseWriter, r *http.Request, raw string) {
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(raw), "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid rule id")
		return
	}

	var request domain.TagRuleConflictRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	response, err := h.service.DetectStoredTagRuleConflicts(r.Context(), id, request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if response == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag rule not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleTagRuleVersions(w http.ResponseWriter, r *http.Request, raw string) {
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(raw), "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid rule id")
		return
	}

	items, err := h.service.ListTagRuleVersions(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) handleRollbackTagRuleVersion(w http.ResponseWriter, r *http.Request, path string) {
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) != 4 || parts[1] != "versions" || parts[3] != "rollback" {
		httpx.WriteError(w, http.StatusBadRequest, "invalid rollback path")
		return
	}

	ruleID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid rule id")
		return
	}
	version, err := strconv.Atoi(parts[2])
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid version")
		return
	}

	var request domain.TagRuleRollbackRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &request); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid json")
			return
		}
	}

	rule, err := h.service.RollbackTagRuleVersion(r.Context(), ruleID, version, actorFromHeader(r), request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if rule == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag rule version not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rule)
}

func (h *Handler) handleTagRuleAuditList(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	request, err := buildTagRuleAuditListRequest(r, 0)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	response, err := h.service.ListTagRuleAuditLogs(r.Context(), request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleTagRuleAudit(w http.ResponseWriter, r *http.Request, raw string) {
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(raw), "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid rule id")
		return
	}

	request, err := buildTagRuleAuditListRequest(r, id)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	response, err := h.service.ListTagRuleAuditLogs(r.Context(), request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleSubmitTagRule(w http.ResponseWriter, r *http.Request, raw string) {
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(raw), "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid rule id")
		return
	}

	rule, err := h.service.SubmitTagRule(r.Context(), id, actorFromHeader(r))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if rule == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag rule not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rule)
}

func (h *Handler) handleRestoreTagRule(w http.ResponseWriter, r *http.Request, raw string) {
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(raw), "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid rule id")
		return
	}

	var request domain.TagRuleRestoreRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &request); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid json")
			return
		}
	}

	rule, err := h.service.RestoreTagRule(r.Context(), id, actorFromHeader(r), request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if rule == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag rule not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rule)
}

func (h *Handler) handleReviewTagRule(w http.ResponseWriter, r *http.Request, raw, action string) {
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(raw), "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid rule id")
		return
	}

	var request domain.TagRuleReviewRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &request); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid json")
			return
		}
	}

	var rule *domain.TagRule
	switch action {
	case "approve":
		rule, err = h.service.ApproveTagRule(r.Context(), id, actorFromHeader(r), request)
	case "reject":
		rule, err = h.service.RejectTagRule(r.Context(), id, actorFromHeader(r), request)
	case "archive":
		rule, err = h.service.ArchiveTagRule(r.Context(), id, actorFromHeader(r), request)
	default:
		httpx.WriteError(w, http.StatusBadRequest, "unsupported action")
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if rule == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag rule not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rule)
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

func (h *Handler) handleBatchRebuildTags(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var request domain.TagRebuildBatchRequest
	if err := httpx.DecodeJSON(r, &request); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}

	actor := r.Header.Get("X-Actor")
	if actor == "" {
		actor = "anonymous"
	}

	response, err := h.service.RebuildTagsBatch(r.Context(), request, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleListTagRebuildTasks(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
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

	request := domain.TagRebuildTaskListRequest{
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

	response, err := h.service.ListTagRebuildTasks(r.Context(), request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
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

func (h *Handler) handleGetTagRebuildTask(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	actor := r.Header.Get("X-Actor")
	if actor == "" {
		actor = "anonymous"
	}

	path := strings.TrimPrefix(r.URL.Path, "/tags/rebuild/tasks/")
	if strings.TrimSpace(path) == "" {
		if r.Method != http.MethodGet {
			httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		h.handleListTagRebuildTasks(w, r)
		return
	}
	if strings.HasSuffix(path, "/cancel") {
		h.handleCancelTagRebuildTask(w, r, actor, strings.TrimSuffix(path, "/cancel"))
		return
	}
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if strings.HasSuffix(path, "/export.csv") {
		h.handleExportTagRebuildTask(w, r, strings.TrimSuffix(path, "/export.csv"))
		return
	}
	if strings.HasSuffix(path, "/failures") {
		h.handleGetTagRebuildTaskFailures(w, r, strings.TrimSuffix(path, "/failures"))
		return
	}
	if strings.HasSuffix(path, "/items") {
		h.handleGetTagRebuildTaskItems(w, r, strings.TrimSuffix(path, "/items"))
		return
	}

	taskID, err := strconv.ParseInt(strings.TrimSuffix(path, "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	detail, err := h.service.GetTagRebuildTask(r.Context(), taskID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if detail == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag rebuild task not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, detail)
}

func (h *Handler) handleGetTagRebuildTaskFailures(w http.ResponseWriter, r *http.Request, taskIDRaw string) {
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

	result, err := h.service.GetTagRebuildTaskFailuresPage(r.Context(), taskID, page, size)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if result == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag rebuild task not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) handleGetTagRebuildTaskStats(w http.ResponseWriter, r *http.Request) {
	h.metrics.Inc("http_requests_total")
	if r.Method != http.MethodGet {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	request := domain.TagRebuildTaskStatsRequest{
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

	response, err := h.service.GetTagRebuildTaskStats(r.Context(), request)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) handleCancelTagRebuildTask(w http.ResponseWriter, r *http.Request, actor, taskIDRaw string) {
	if r.Method != http.MethodPost {
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	taskID, err := strconv.ParseInt(strings.TrimSuffix(taskIDRaw, "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	result, err := h.service.CancelTagRebuildTask(r.Context(), taskID, actor)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if result == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag rebuild task not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) handleGetTagRebuildTaskItems(w http.ResponseWriter, r *http.Request, taskIDRaw string) {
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

	result, err := h.service.GetTagRebuildTaskItemsPage(r.Context(), taskID, page, size, r.URL.Query().Get("status"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if result == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag rebuild task not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) handleExportTagRebuildTask(w http.ResponseWriter, r *http.Request, taskIDRaw string) {
	taskID, err := strconv.ParseInt(strings.TrimSuffix(taskIDRaw, "/"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	export, err := h.service.ExportTagRebuildTaskCSV(r.Context(), taskID, r.URL.Query().Get("status"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if export == nil {
		httpx.WriteError(w, http.StatusNotFound, "tag rebuild task not found")
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+export.Filename+"\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(export.Content)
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

func buildTagRuleAuditListRequest(r *http.Request, ruleID int64) (domain.TagRuleAuditListRequest, error) {
	page, err := parsePositiveInt(r.URL.Query().Get("page"), 1)
	if err != nil {
		return domain.TagRuleAuditListRequest{}, errors.New("invalid page")
	}
	size, err := parsePositiveInt(r.URL.Query().Get("size"), 20)
	if err != nil {
		return domain.TagRuleAuditListRequest{}, errors.New("invalid size")
	}

	request := domain.TagRuleAuditListRequest{
		RuleID: ruleID,
		Actor:  r.URL.Query().Get("actor"),
		Action: r.URL.Query().Get("action"),
		Page:   page,
		Size:   size,
	}
	if ruleID == 0 {
		if rawRuleID := strings.TrimSpace(r.URL.Query().Get("rule_id")); rawRuleID != "" {
			parsed, err := strconv.ParseInt(rawRuleID, 10, 64)
			if err != nil {
				return domain.TagRuleAuditListRequest{}, errors.New("invalid rule_id")
			}
			request.RuleID = parsed
		}
	}
	createdFrom, err := parseOptionalTime(r.URL.Query().Get("created_from"), false)
	if err != nil {
		return domain.TagRuleAuditListRequest{}, errors.New("invalid created_from")
	}
	createdTo, err := parseOptionalTime(r.URL.Query().Get("created_to"), true)
	if err != nil {
		return domain.TagRuleAuditListRequest{}, errors.New("invalid created_to")
	}
	request.CreatedFrom = createdFrom
	request.CreatedTo = createdTo
	return request, nil
}

func actorFromHeader(r *http.Request) string {
	actor := strings.TrimSpace(r.Header.Get("X-Actor"))
	if actor == "" {
		return "anonymous"
	}
	return actor
}
