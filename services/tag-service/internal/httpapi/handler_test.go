package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"user_persona/internal/platform/metrics"
	"user_persona/services/tag-service/internal/domain"
)

type stubTagService struct{}

func (stubTagService) ListTagRules(_ context.Context, request domain.TagRuleListRequest) ([]domain.TagRule, error) {
	rule := domain.TagRule{
		ID:              21,
		Name:            "register-keyword",
		Enabled:         true,
		Status:          "approved",
		Priority:        120,
		MatchMode:       "any",
		Keywords:        []string{"注册"},
		TagCode:         "intent_register",
		TagValue:        "true",
		Score:           0.91,
		Confidence:      0.83,
		Source:          "rule_center",
		TTLHours:        168,
		CurrentVersion:  2,
		ApprovedVersion: 2,
	}
	if request.Enabled != nil {
		rule.Enabled = *request.Enabled
	}
	if request.TagCode != "" {
		rule.TagCode = request.TagCode
	}
	if request.Status != "" {
		rule.Status = request.Status
	}
	return []domain.TagRule{rule}, nil
}

func (stubTagService) GetTagRule(context.Context, int64) (*domain.TagRule, error) {
	return &domain.TagRule{
		ID:              21,
		Name:            "register-keyword",
		Enabled:         true,
		Status:          "approved",
		Priority:        120,
		MatchMode:       "any",
		Keywords:        []string{"注册"},
		TagCode:         "intent_register",
		TagValue:        "true",
		Score:           0.91,
		Confidence:      0.83,
		Source:          "rule_center",
		TTLHours:        168,
		CurrentVersion:  2,
		ApprovedVersion: 2,
	}, nil
}

func (stubTagService) CreateTagRule(_ context.Context, request domain.TagRuleUpsertRequest, actor string) (*domain.TagRule, error) {
	enabled := true
	if request.Enabled != nil {
		enabled = *request.Enabled
	}
	return &domain.TagRule{
		ID:              21,
		Name:            request.Name,
		Enabled:         enabled,
		Status:          "draft",
		MatchMode:       "any",
		Keywords:        request.Keywords,
		TagCode:         request.TagCode,
		TagValue:        request.TagValue,
		Score:           0.9,
		Confidence:      0.8,
		Source:          "rule_center",
		TTLHours:        720,
		CurrentVersion:  1,
		ApprovedVersion: 0,
		CreatedBy:       actor,
		UpdatedBy:       actor,
	}, nil
}

func (stubTagService) UpdateTagRule(_ context.Context, id int64, request domain.TagRuleUpsertRequest, actor string) (*domain.TagRule, error) {
	rule, _ := stubTagService{}.CreateTagRule(context.Background(), request, actor)
	rule.ID = id
	if request.TagCode == "" {
		rule.TagCode = "intent_register"
	}
	if request.TagValue == "" {
		rule.TagValue = "true"
	}
	if request.Name == "" {
		rule.Name = "register-keyword"
	}
	rule.CurrentVersion = 3
	rule.ApprovedVersion = 2
	return rule, nil
}

func (stubTagService) PreviewAdhocTagRule(_ context.Context, request domain.TagRulePreviewRequest) (*domain.TagRulePreviewResponse, error) {
	return &domain.TagRulePreviewResponse{
		Matched:        true,
		IncludeBuiltIn: request.IncludeBuiltIn,
		Status:         "preview_only",
		Preview: domain.TagRulePreviewResult{
			Platform: "某平台",
			TimeSlot: "morning",
			Tags: []domain.UserTag{
				{TagCode: "intent_register", TagValue: "true", Source: "rule_center"},
			},
		},
	}, nil
}

func (stubTagService) PreviewStoredTagRule(_ context.Context, id int64, request domain.TagRulePreviewRequest) (*domain.TagRulePreviewResponse, error) {
	return &domain.TagRulePreviewResponse{
		RuleID:         id,
		Version:        max(1, request.Version),
		Status:         "draft",
		Matched:        true,
		IncludeBuiltIn: request.IncludeBuiltIn,
		Preview: domain.TagRulePreviewResult{
			Platform: "某平台",
			TimeSlot: "morning",
			Tags: []domain.UserTag{
				{TagCode: "intent_register", TagValue: "true", Source: "rule_center"},
			},
		},
	}, nil
}

func (stubTagService) ReplayAdhocTagRule(_ context.Context, request domain.TagRuleReplayRequest) (*domain.TagRuleReplayResponse, error) {
	return &domain.TagRuleReplayResponse{
		Matched:        2,
		Scanned:        10,
		MatchedUsers:   2,
		MatchRate:      0.2,
		IncludeBuiltIn: request.IncludeBuiltIn,
		Samples: []domain.TagRuleReplaySample{
			{MessageID: 1, UserID: 7, PhoneMasked: "138****8000", Platform: "某平台", TimeSlot: "morning", Excerpt: "预览短信", Tags: []domain.UserTag{{TagCode: "intent_register", TagValue: "true"}}},
		},
	}, nil
}

func (stubTagService) ReplayStoredTagRule(_ context.Context, id int64, request domain.TagRuleReplayRequest) (*domain.TagRuleReplayResponse, error) {
	return &domain.TagRuleReplayResponse{
		RuleID:         id,
		Version:        max(1, request.Version),
		Status:         "draft",
		Matched:        3,
		Scanned:        12,
		MatchedUsers:   3,
		MatchRate:      0.25,
		IncludeBuiltIn: request.IncludeBuiltIn,
		Samples: []domain.TagRuleReplaySample{
			{MessageID: 2, UserID: 8, PhoneMasked: "139****1234", Platform: "某平台", TimeSlot: "evening", Excerpt: "回放短信", Tags: []domain.UserTag{{TagCode: "biz_theme_finance", TagValue: "high"}}},
		},
	}, nil
}

func (stubTagService) DetectAdhocTagRuleConflicts(_ context.Context, request domain.TagRuleConflictRequest) (*domain.TagRuleConflictResponse, error) {
	return &domain.TagRuleConflictResponse{
		Status: "preview_only",
		Total:  1,
		Items: []domain.TagRuleConflictItem{
			{
				RuleID:         22,
				Name:           "register-overlap",
				Status:         "approved",
				TagCode:        "intent_register",
				TagValue:       "true",
				Severity:       "high",
				OverlapScore:   0.9,
				Reasons:        []string{"same tag_code", "shared keywords"},
				SharedKeywords: []string{"注册"},
			},
		},
	}, nil
}

func (stubTagService) DetectStoredTagRuleConflicts(_ context.Context, id int64, request domain.TagRuleConflictRequest) (*domain.TagRuleConflictResponse, error) {
	return &domain.TagRuleConflictResponse{
		RuleID:  id,
		Version: max(1, request.Version),
		Status:  "draft",
		Total:   1,
		Items: []domain.TagRuleConflictItem{
			{
				RuleID:         22,
				Name:           "register-overlap",
				Status:         "approved",
				TagCode:        "intent_register",
				TagValue:       "true",
				Severity:       "high",
				OverlapScore:   0.9,
				Reasons:        []string{"same tag_code", "shared keywords"},
				SharedKeywords: []string{"注册"},
			},
		},
	}, nil
}

func (stubTagService) SubmitTagRule(context.Context, int64, string) (*domain.TagRule, error) {
	rule, _ := stubTagService{}.GetTagRule(context.Background(), 21)
	rule.Status = "pending_review"
	return rule, nil
}

func (stubTagService) ApproveTagRule(context.Context, int64, string, domain.TagRuleReviewRequest) (*domain.TagRule, error) {
	rule, _ := stubTagService{}.GetTagRule(context.Background(), 21)
	rule.Status = "approved"
	rule.CurrentVersion = 3
	rule.ApprovedVersion = 3
	return rule, nil
}

func (stubTagService) RejectTagRule(context.Context, int64, string, domain.TagRuleReviewRequest) (*domain.TagRule, error) {
	rule, _ := stubTagService{}.GetTagRule(context.Background(), 21)
	rule.Status = "rejected"
	rule.CurrentVersion = 3
	rule.ApprovedVersion = 2
	return rule, nil
}

func (stubTagService) ArchiveTagRule(context.Context, int64, string, domain.TagRuleReviewRequest) (*domain.TagRule, error) {
	rule, _ := stubTagService{}.GetTagRule(context.Background(), 21)
	rule.Status = "archived"
	rule.Enabled = false
	rule.ApprovedVersion = 0
	return rule, nil
}

func (stubTagService) RestoreTagRule(context.Context, int64, string, domain.TagRuleRestoreRequest) (*domain.TagRule, error) {
	rule, _ := stubTagService{}.GetTagRule(context.Background(), 21)
	rule.Status = "draft"
	rule.Enabled = true
	rule.CurrentVersion = 4
	rule.ApprovedVersion = 0
	return rule, nil
}

func (stubTagService) RollbackTagRuleVersion(context.Context, int64, int, string, domain.TagRuleRollbackRequest) (*domain.TagRule, error) {
	rule, _ := stubTagService{}.GetTagRule(context.Background(), 21)
	rule.Status = "draft"
	rule.CurrentVersion = 5
	return rule, nil
}

func (stubTagService) ListTagRuleVersions(context.Context, int64) ([]domain.TagRuleVersion, error) {
	return []domain.TagRuleVersion{
		{
			RuleID:     21,
			Version:    3,
			Name:       "register-keyword",
			Enabled:    true,
			Status:     "pending_review",
			TagCode:    "intent_register",
			TagValue:   "true",
			Score:      0.9,
			Confidence: 0.8,
			Source:     "rule_center",
			Actor:      "ops-console",
		},
		{
			RuleID:     21,
			Version:    2,
			Name:       "register-keyword",
			Enabled:    true,
			Status:     "approved",
			TagCode:    "intent_register",
			TagValue:   "true",
			Score:      0.9,
			Confidence: 0.8,
			Source:     "rule_center",
			Actor:      "ops-console",
		},
	}, nil
}

func (stubTagService) ListTagRuleAuditLogs(_ context.Context, request domain.TagRuleAuditListRequest) (*domain.TagRuleAuditListResponse, error) {
	return &domain.TagRuleAuditListResponse{
		Total: 1,
		Page:  request.Page,
		Size:  request.Size,
		Items: []domain.TagRuleAuditLog{
			{
				ID:         7,
				RuleID:     21,
				Version:    3,
				Action:     "approve",
				Actor:      "reviewer-a",
				FromStatus: "pending_review",
				ToStatus:   "approved",
				Comment:    "looks good",
			},
		},
	}, nil
}

func (stubTagService) GetTagsByUserID(context.Context, int64) ([]domain.UserTag, error) {
	return nil, nil
}

func (stubTagService) GetTagState(context.Context, int64) (*domain.TagState, error) {
	return nil, nil
}

func (stubTagService) RebuildTags(context.Context, int64) (*domain.TagState, error) {
	return nil, nil
}

func (stubTagService) RebuildTagsBatch(_ context.Context, request domain.TagRebuildBatchRequest, actor string) (*domain.TagRebuildBatchResponse, error) {
	return &domain.TagRebuildBatchResponse{
		TaskID:    11,
		Status:    "pending",
		Scope:     "explicit_user_ids",
		Requested: len(request.UserIDs),
		Succeeded: 0,
		Failed:    0,
		Cancelled: 0,
		UserIDs:   request.UserIDs,
	}, nil
}

func (stubTagService) GetTagRebuildTaskStats(context.Context, domain.TagRebuildTaskStatsRequest) (*domain.TagRebuildTaskStatsResponse, error) {
	return &domain.TagRebuildTaskStatsResponse{
		TotalTasks:     2,
		PendingTasks:   0,
		RunningTasks:   0,
		CompletedTasks: 1,
		FailedTasks:    0,
		CancelledTasks: 1,
		TotalRequested: 4,
		TotalSucceeded: 2,
		TotalFailed:    0,
		TotalCancelled: 2,
		SuccessRate:    0.5,
	}, nil
}

func (stubTagService) ListTagRebuildTasks(context.Context, domain.TagRebuildTaskListRequest) (*domain.TagRebuildTaskListResponse, error) {
	return &domain.TagRebuildTaskListResponse{
		Total: 1,
		Page:  1,
		Size:  20,
		Items: []domain.TagRebuildTaskSummary{{TaskID: 11, Status: "completed", Scope: "explicit_user_ids", Actor: "ops", Cancelled: 0}},
	}, nil
}

func (stubTagService) GetTagRebuildTask(context.Context, int64) (*domain.TagRebuildTaskDetail, error) {
	return &domain.TagRebuildTaskDetail{TaskID: 11, Status: "completed", Scope: "explicit_user_ids", Cancelled: 0}, nil
}

func (stubTagService) GetTagRebuildTaskFailuresPage(context.Context, int64, int, int) (*domain.TagRebuildTaskFailurePage, error) {
	return &domain.TagRebuildTaskFailurePage{
		TaskID: 11,
		Status: "completed",
		Total:  1,
		Page:   1,
		Size:   50,
		Items:  []domain.TagRebuildTaskFailureItem{{UserID: 7, Error: "tag state not found"}},
	}, nil
}

func (stubTagService) CancelTagRebuildTask(context.Context, int64, string) (*domain.TagRebuildTaskDetail, error) {
	return &domain.TagRebuildTaskDetail{TaskID: 11, Status: "cancelled", Scope: "explicit_user_ids", Cancelled: 2}, nil
}

func (stubTagService) GetTagRebuildTaskItemsPage(context.Context, int64, int, int, string) (*domain.TagRebuildTaskItemPage, error) {
	return &domain.TagRebuildTaskItemPage{
		TaskID: 11,
		Status: "completed",
		Total:  1,
		Page:   1,
		Size:   100,
		Items:  []domain.TagRebuildTaskItem{{UserID: 7, Status: "success"}},
	}, nil
}

func (stubTagService) ExportTagRebuildTaskCSV(context.Context, int64, string) (*domain.TagRebuildExport, error) {
	return &domain.TagRebuildExport{
		Filename: "tag-rebuild-task-11-failed.csv",
		Content:  []byte("user_id,status,error,updated_at\n7,failed,tag state not found,2026-04-08T16:00:00+08:00\n"),
	}, nil
}

func (stubTagService) QueryUserIDs(context.Context, domain.TagUserQueryRequest) (*domain.TagUserQueryResponse, error) {
	return &domain.TagUserQueryResponse{}, nil
}

func (stubTagService) ListRecentActiveUserIDs(context.Context, int) (*domain.RecentActiveUsersResponse, error) {
	return &domain.RecentActiveUsersResponse{}, nil
}

func TestHandleBatchRebuildTags(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tags/rebuild", strings.NewReader(`{"user_ids":[7,9],"async":true}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"task_id":11`) {
		t.Fatalf("expected task response, got %s", recorder.Body.String())
	}
}

func TestHandleCreateTagRule(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tag-rules", strings.NewReader(`{"name":"register-keyword","tag_code":"intent_register","tag_value":"true","keywords":["注册"]}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"name":"register-keyword"`) {
		t.Fatalf("expected created rule, got %s", recorder.Body.String())
	}
}

func TestHandlePreviewAdhocTagRule(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tag-rules/preview", strings.NewReader(`{"content":"【某平台】注册验证码123456","sent_at":"2026-04-08T10:00:00+08:00","rule":{"name":"register-preview","tag_code":"intent_register","tag_value":"true","keywords":["注册"]}}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"status":"preview_only"`) {
		t.Fatalf("expected preview response, got %s", recorder.Body.String())
	}
}

func TestHandlePreviewStoredTagRule(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tag-rules/21/preview", strings.NewReader(`{"version":2,"content":"【某平台】注册验证码123456","sent_at":"2026-04-08T10:00:00+08:00"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"rule_id":21`) {
		t.Fatalf("expected stored preview response, got %s", recorder.Body.String())
	}
}

func TestHandleReplayAdhocTagRule(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tag-rules/replay", strings.NewReader(`{"limit":10,"content":"【某平台】注册验证码123456","sent_at":"2026-04-08T10:00:00+08:00","rule":{"name":"register-replay","tag_code":"intent_register","tag_value":"true","keywords":["注册"]}}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"matched":2`) {
		t.Fatalf("expected replay response, got %s", recorder.Body.String())
	}
}

func TestHandleReplayStoredTagRule(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tag-rules/21/replay", strings.NewReader(`{"version":2,"limit":20}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"rule_id":21`) {
		t.Fatalf("expected stored replay response, got %s", recorder.Body.String())
	}
}

func TestHandleConflictAdhocTagRule(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tag-rules/conflicts", strings.NewReader(`{"rule":{"name":"register-conflict","tag_code":"intent_register","tag_value":"true","keywords":["注册"]}}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"severity":"high"`) {
		t.Fatalf("expected conflict payload, got %s", recorder.Body.String())
	}
}

func TestHandleConflictStoredTagRule(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tag-rules/21/conflicts", strings.NewReader(`{"version":2}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"rule_id":21`) {
		t.Fatalf("expected stored conflict response, got %s", recorder.Body.String())
	}
}

func TestHandleListTagRules(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodGet, "/tag-rules?enabled=true&tag_code=intent_register&status=approved", nil)
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"tag_code":"intent_register"`) {
		t.Fatalf("expected listed rule, got %s", recorder.Body.String())
	}
}

func TestHandleUpdateTagRule(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPut, "/tag-rules/21", strings.NewReader(`{"name":"register-v2","enabled":false}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"id":21`) {
		t.Fatalf("expected updated rule id, got %s", recorder.Body.String())
	}
}

func TestHandleSubmitTagRule(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tag-rules/21/submit", nil)
	request.Header.Set("X-Actor", "reviewer-a")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"status":"pending_review"`) {
		t.Fatalf("expected pending review status, got %s", recorder.Body.String())
	}
}

func TestHandleApproveTagRule(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tag-rules/21/approve", strings.NewReader(`{"comment":"looks good"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Actor", "reviewer-a")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"approved_version":3`) {
		t.Fatalf("expected approved version in response, got %s", recorder.Body.String())
	}
}

func TestHandleListTagRuleVersions(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodGet, "/tag-rules/21/versions", nil)
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"version":3`) {
		t.Fatalf("expected versions payload, got %s", recorder.Body.String())
	}
}

func TestHandleArchiveTagRule(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tag-rules/21/archive", strings.NewReader(`{"comment":"offline"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Actor", "reviewer-a")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"status":"archived"`) {
		t.Fatalf("expected archived status, got %s", recorder.Body.String())
	}
}

func TestHandleRuleAuditList(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodGet, "/tag-rules/audit?rule_id=21&action=approve&page=1&size=10", nil)
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"action":"approve"`) {
		t.Fatalf("expected audit payload, got %s", recorder.Body.String())
	}
}

func TestHandleRuleAuditByRule(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodGet, "/tag-rules/21/audit?page=1&size=10", nil)
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"rule_id":21`) {
		t.Fatalf("expected rule-scoped audit payload, got %s", recorder.Body.String())
	}
}

func TestHandleRestoreTagRule(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tag-rules/21/restore", strings.NewReader(`{"comment":"bring it back"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Actor", "reviewer-a")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"current_version":4`) {
		t.Fatalf("expected restored draft version, got %s", recorder.Body.String())
	}
}

func TestHandleRollbackTagRuleVersion(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tag-rules/21/versions/2/rollback", strings.NewReader(`{"comment":"rollback to v2"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Actor", "reviewer-a")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"current_version":5`) {
		t.Fatalf("expected rollback draft version, got %s", recorder.Body.String())
	}
}

func TestHandleGetTagRebuildTaskItems(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodGet, "/tags/rebuild/tasks/11/items?page=1&size=10", nil)
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"user_id":7`) {
		t.Fatalf("expected item payload, got %s", recorder.Body.String())
	}
}

func TestHandleGetTagRebuildTaskFailures(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodGet, "/tags/rebuild/tasks/11/failures?page=1&size=10", nil)
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"error":"tag state not found"`) {
		t.Fatalf("expected failures payload, got %s", recorder.Body.String())
	}
}

func TestHandleGetTagRebuildTaskStats(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodGet, "/tags/rebuild/stats?actor=ops-console&scope=explicit_user_ids", nil)
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"cancelled_tasks":1`) {
		t.Fatalf("expected stats payload, got %s", recorder.Body.String())
	}
}

func TestHandleCancelTagRebuildTask(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodPost, "/tags/rebuild/tasks/11/cancel", nil)
	request.Header.Set("X-Actor", "ops-console")
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"status":"cancelled"`) {
		t.Fatalf("expected cancelled payload, got %s", recorder.Body.String())
	}
}

func TestHandleExportTagRebuildTask(t *testing.T) {
	t.Parallel()

	handler := NewHandler(stubTagService{}, metrics.NewRegistry())
	request := httptest.NewRequest(http.MethodGet, "/tags/rebuild/tasks/11/export.csv?status=failed", nil)
	recorder := httptest.NewRecorder()

	handler.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.Contains(contentType, "text/csv") {
		t.Fatalf("expected csv content type, got %s", contentType)
	}
	if !strings.Contains(recorder.Body.String(), "user_id,status,error,updated_at") {
		t.Fatalf("expected csv payload, got %s", recorder.Body.String())
	}
}
