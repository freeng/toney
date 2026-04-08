package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"user_persona/internal/platform/metrics"
	"user_persona/services/profile-service/internal/domain"
)

type fakeProfileService struct{}

func (f fakeProfileService) GetProfileByPhone(_ context.Context, phoneValue, _ string) (*domain.Profile, error) {
	return &domain.Profile{UserID: 1, Phone: phoneValue, PhoneMasked: "138****8000", UpdatedAt: time.Now()}, nil
}

func (f fakeProfileService) RebuildProfile(_ context.Context, userID int64) (*domain.Profile, error) {
	return &domain.Profile{UserID: userID, Phone: "13800138000", PhoneMasked: "138****8000", UpdatedAt: time.Now()}, nil
}

func (f fakeProfileService) RebuildProfilesBatch(_ context.Context, request domain.ProfileRebuildBatchRequest, _ string) (*domain.ProfileRebuildBatchResponse, error) {
	userIDs := request.UserIDs
	if len(userIDs) == 0 {
		userIDs = []int64{1, 2}
	}
	status := "completed"
	succeeded := len(userIDs)
	if request.Async {
		status = "pending"
		succeeded = 0
	}
	return &domain.ProfileRebuildBatchResponse{
		TaskID:    1,
		Status:    status,
		Scope:     "explicit_user_ids",
		Requested: len(userIDs),
		Succeeded: succeeded,
		Cancelled: 0,
		UserIDs:   userIDs,
	}, nil
}

func (f fakeProfileService) GetProfileRebuildTaskStats(_ context.Context, _ domain.ProfileRebuildTaskStatsRequest, _ string) (*domain.ProfileRebuildTaskStatsResponse, error) {
	return &domain.ProfileRebuildTaskStatsResponse{
		TotalTasks:     2,
		PendingTasks:   0,
		RunningTasks:   0,
		CompletedTasks: 1,
		FailedTasks:    0,
		CancelledTasks: 1,
		TotalRequested: 3,
		TotalSucceeded: 1,
		TotalFailed:    1,
		TotalCancelled: 1,
		SuccessRate:    0.3333,
	}, nil
}

func (f fakeProfileService) ListProfileRebuildTasks(_ context.Context, request domain.ProfileRebuildTaskListRequest, _ string) (*domain.ProfileRebuildTaskListResponse, error) {
	return &domain.ProfileRebuildTaskListResponse{
		Total: 1,
		Page:  request.Page,
		Size:  request.Size,
		Items: []domain.ProfileRebuildTaskSummary{
			{
				TaskID:     1,
				Actor:      "ops-console",
				Scope:      "explicit_user_ids",
				Status:     "completed",
				RetryCount: 1,
				Requested:  2,
				Succeeded:  1,
				Failed:     1,
				Cancelled:  0,
				StartedAt:  timePtr(time.Now()),
				UpdatedAt:  time.Now(),
				CreatedAt:  time.Now(),
			},
		},
	}, nil
}

func (f fakeProfileService) GetProfileRebuildTask(_ context.Context, taskID int64, _ string) (*domain.ProfileRebuildTaskDetail, error) {
	return &domain.ProfileRebuildTaskDetail{
		TaskID:     taskID,
		Actor:      "ops-console",
		Scope:      "explicit_user_ids",
		Status:     "completed",
		RetryCount: 1,
		Requested:  2,
		Succeeded:  1,
		Failed:     1,
		Cancelled:  0,
		Request:    domain.ProfileRebuildBatchRequest{UserIDs: []int64{1, 2}, Limit: 10},
		UserIDs:    []int64{1, 2},
		StartedAt:  timePtr(time.Now()),
		UpdatedAt:  time.Now(),
		CreatedAt:  time.Now(),
	}, nil
}

func (f fakeProfileService) GetProfileRebuildTaskFailuresPage(_ context.Context, taskID int64, page, size int, _ string) (*domain.ProfileRebuildTaskFailurePage, error) {
	return &domain.ProfileRebuildTaskFailurePage{
		TaskID: taskID,
		Status: "completed",
		Total:  1,
		Page:   page,
		Size:   size,
		Items: []domain.ProfileRebuildTaskFailureItem{
			{
				UserID:    2,
				Error:     "profile not found",
				UpdatedAt: time.Now(),
			},
		},
	}, nil
}

func (f fakeProfileService) GetProfileRebuildTaskItemsPage(_ context.Context, taskID int64, page, size int, statusFilter, _ string) (*domain.ProfileRebuildTaskItemPage, error) {
	return &domain.ProfileRebuildTaskItemPage{
		TaskID: taskID,
		Status: "completed",
		Filter: statusFilter,
		Total:  2,
		Page:   page,
		Size:   size,
		Items: []domain.ProfileRebuildTaskItem{
			{UserID: 1, Status: "success", UpdatedAt: time.Now()},
			{UserID: 2, Status: "failed", Error: "profile not found", UpdatedAt: time.Now()},
		},
	}, nil
}

func (f fakeProfileService) ExportProfileRebuildTaskCSV(_ context.Context, taskID int64, statusFilter, _ string) (*domain.ProfileRebuildExport, error) {
	filename := "profile-rebuild-task-1.csv"
	if statusFilter == "failed" {
		filename = "profile-rebuild-task-1-failed.csv"
	}
	return &domain.ProfileRebuildExport{
		Filename: filename,
		Content:  []byte("user_id,status,error,updated_at\r\n2,failed,profile not found,2026-04-08T00:00:00Z\r\n"),
	}, nil
}

func (f fakeProfileService) CancelProfileRebuildTask(_ context.Context, taskID int64, _ string) (*domain.ProfileRebuildTaskDetail, error) {
	return &domain.ProfileRebuildTaskDetail{
		TaskID:      taskID,
		Actor:       "ops-console",
		Scope:       "explicit_user_ids",
		Status:      "cancelled",
		RetryCount:  1,
		Requested:   2,
		Succeeded:   1,
		Failed:      0,
		Cancelled:   1,
		Request:     domain.ProfileRebuildBatchRequest{UserIDs: []int64{1, 2}, Limit: 10, Async: true},
		UserIDs:     []int64{1, 2},
		UpdatedAt:   time.Now(),
		CreatedAt:   time.Now(),
		CompletedAt: timePtr(time.Now()),
	}, nil
}

func (f fakeProfileService) GetProfileByUserID(_ context.Context, userID int64, _ string) (*domain.Profile, error) {
	return &domain.Profile{UserID: userID, Phone: "13800138000", PhoneMasked: "138****8000", UpdatedAt: time.Now()}, nil
}

func (f fakeProfileService) GetTagsByUserID(_ context.Context, userID int64) ([]domain.UserTag, error) {
	return []domain.UserTag{{UserID: userID, TagCode: "message_activity_level", TagValue: "medium", UpdatedAt: time.Now()}}, nil
}

func (f fakeProfileService) QuerySegments(_ context.Context, request domain.SegmentQueryRequest, _ string) (*domain.SegmentQueryResponse, error) {
	return &domain.SegmentQueryResponse{
		TaskID:    1,
		Status:    statusForAsync(request.Async),
		MatchType: request.MatchType,
		SortBy:    request.SortBy,
		SortOrder: request.SortOrder,
		Fields:    request.Fields,
		Total:     1,
		Page:      request.Page,
		Size:      request.Size,
		Items: []domain.SegmentResultItem{
			{
				UserID:      1,
				PhoneMasked: "138****8000",
				Profile:     &domain.Profile{UserID: 1, PhoneMasked: "138****8000", UpdatedAt: time.Now()},
			},
		},
	}, nil
}

func (f fakeProfileService) ListSegmentTasks(_ context.Context, request domain.SegmentTaskListRequest, _ string) (*domain.SegmentTaskListResponse, error) {
	return &domain.SegmentTaskListResponse{
		Total: 1,
		Page:  request.Page,
		Size:  request.Size,
		Items: []domain.SegmentTaskSummary{
			{
				TaskID:     1,
				Actor:      "ops-console",
				Status:     "completed",
				MatchType:  "all",
				RetryCount: 1,
				Total:      1,
				Returned:   1,
				Page:       1,
				Size:       10,
				StartedAt:  timePtr(time.Now()),
				UpdatedAt:  time.Now(),
				CreatedAt:  time.Now(),
			},
		},
	}, nil
}

func (f fakeProfileService) GetSegmentTask(_ context.Context, taskID int64, _ string) (*domain.SegmentTaskDetail, error) {
	return &domain.SegmentTaskDetail{
		TaskID:     taskID,
		Actor:      "ops-console",
		Status:     "completed",
		MatchType:  "all",
		RetryCount: 1,
		StartedAt:  timePtr(time.Now()),
		UpdatedAt:  time.Now(),
		SortBy:     "updated_at",
		SortOrder:  "desc",
		Fields:     []string{"journey_stage"},
		Total:      1,
		Page:       1,
		Size:       10,
		Items: []domain.SegmentResultItem{
			{
				UserID:      1,
				PhoneMasked: "138****8000",
				Profile:     &domain.Profile{UserID: 1, PhoneMasked: "138****8000", UpdatedAt: time.Now()},
			},
		},
		CreatedAt: time.Now(),
	}, nil
}

func (f fakeProfileService) GetSegmentResultsPage(_ context.Context, taskID int64, page, size int, _ string) (*domain.SegmentResultPage, error) {
	return &domain.SegmentResultPage{
		TaskID:    taskID,
		Status:    "completed",
		MatchType: "all",
		SortBy:    "updated_at",
		SortOrder: "desc",
		Fields:    []string{"journey_stage"},
		Total:     2,
		Page:      page,
		Size:      size,
		Items: []domain.SegmentResultItem{
			{
				UserID:      1,
				PhoneMasked: "138****8000",
				Profile:     &domain.Profile{UserID: 1, PhoneMasked: "138****8000", UpdatedAt: time.Now()},
			},
		},
	}, nil
}

func (f fakeProfileService) ExportSegmentResultsCSV(_ context.Context, taskID int64, _ string) (*domain.SegmentExport, error) {
	return &domain.SegmentExport{
		Filename: "segment-task-1.csv",
		Content:  []byte("user_id,phone_masked\r\n1,138****8000\r\n"),
	}, nil
}

func TestHandleGetProfileByPhone(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/profiles/by-phone/13800138000", nil)
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestHandleQuerySegments(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodPost, "/segments/query", strings.NewReader(`{"conditions":[{"scope":"profile","tag_code":"journey_stage","op":"eq","value":"register"}],"match_type":"any","async":true,"fields":["journey_stage"],"sort_by":"updated_at","sort_order":"desc","page":1,"size":10}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestHandleBatchRebuildProfiles(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodPost, "/profiles/rebuild", strings.NewReader(`{"user_ids":[1,2,2],"limit":10,"async":true}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestHandleListProfileRebuildTasks(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/profiles/rebuild/tasks?actor=ops-console&status=completed&scope=explicit_user_ids&page=1&size=10", nil)
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestHandleGetProfileRebuildTaskStats(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/profiles/rebuild/stats?actor=ops-console&scope=explicit_user_ids", nil)
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestHandleGetProfileRebuildTask(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/profiles/rebuild/tasks/1", nil)
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestHandleGetProfileRebuildTaskFailures(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/profiles/rebuild/tasks/1/failures?page=1&size=10", nil)
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestHandleGetProfileRebuildTaskItems(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/profiles/rebuild/tasks/1/items?page=1&size=10&status=failed", nil)
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestHandleExportProfileRebuildTask(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/profiles/rebuild/tasks/1/export.csv?status=failed", nil)
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if contentType := rec.Header().Get("Content-Type"); !strings.Contains(contentType, "text/csv") {
		t.Fatalf("expected csv content type, got %s", contentType)
	}
}

func TestHandleCancelProfileRebuildTask(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodPost, "/profiles/rebuild/tasks/1/cancel", nil)
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestHandleExportSegmentResults(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/segments/1/export.csv", nil)
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if contentType := rec.Header().Get("Content-Type"); !strings.Contains(contentType, "text/csv") {
		t.Fatalf("expected csv content type, got %s", contentType)
	}
}

func statusForAsync(async bool) string {
	if async {
		return "pending"
	}
	return "completed"
}

func timePtr(value time.Time) *time.Time {
	return &value
}

func TestHandleListSegments(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/segments?actor=ops-console&status=completed&created_from=2026-04-01&created_to=2026-04-07&sort_by=created_at&sort_order=desc&page=1&size=10", nil)
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestParseOptionalTimeSupportsDateOnly(t *testing.T) {
	t.Parallel()

	value, err := parseOptionalTime("2026-04-07", true)
	if err != nil {
		t.Fatalf("expected date-only parse to work, got %v", err)
	}
	if value == nil || value.Day() != 7 || value.Hour() != 23 {
		t.Fatalf("unexpected parsed time: %+v", value)
	}
}

func TestHandleGetSegmentTask(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/segments/1", nil)
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}

func TestHandleGetSegmentResults(t *testing.T) {
	t.Parallel()

	handler := NewHandler(fakeProfileService{}, metrics.NewRegistry())
	req := httptest.NewRequest(http.MethodGet, "/segments/1/results?page=1&size=10", nil)
	rec := httptest.NewRecorder()

	handler.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
}
