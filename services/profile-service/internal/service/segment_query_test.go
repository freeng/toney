package service

import (
	"strings"
	"testing"
	"time"

	"user_persona/services/profile-service/internal/domain"
)

func TestNormalizeSegmentQuery(t *testing.T) {
	t.Parallel()

	request, err := normalizeSegmentQuery(domain.SegmentQueryRequest{
		Conditions: []domain.SegmentCondition{
			{TagCode: " journey_stage ", Op: " EQ ", Value: " register "},
		},
		MatchType: " ANY ",
		Async:     true,
		Fields:    []string{" journey_stage ", "updated_at"},
		SortBy:    " updated_at ",
		SortOrder: " DESC ",
	})
	if err != nil {
		t.Fatalf("expected valid query, got %v", err)
	}
	if request.Page != 1 || request.Size != 100 {
		t.Fatalf("expected defaults page=1 size=100, got page=%d size=%d", request.Page, request.Size)
	}
	if request.Conditions[0].TagCode != "journey_stage" || request.Conditions[0].Op != "eq" || request.Conditions[0].Value != "register" {
		t.Fatalf("unexpected normalized condition: %+v", request.Conditions[0])
	}
	if request.SortBy != "updated_at" || request.SortOrder != "desc" {
		t.Fatalf("unexpected sort normalization: %+v", request)
	}
	if request.MatchType != "any" || !request.Async {
		t.Fatalf("unexpected query flags: %+v", request)
	}
	if len(request.Fields) != 2 || request.Fields[0] != "journey_stage" {
		t.Fatalf("unexpected fields normalization: %+v", request.Fields)
	}
}

func TestNormalizeSegmentQueryRejectsUnsupportedOp(t *testing.T) {
	t.Parallel()

	_, err := normalizeSegmentQuery(domain.SegmentQueryRequest{
		Conditions: []domain.SegmentCondition{{TagCode: "journey_stage", Op: "between", Value: "register"}},
		Page:       1,
		Size:       10,
	})
	if err == nil {
		t.Fatal("expected error for unsupported op")
	}
}

func TestNormalizeSegmentQueryAllowsNumericOp(t *testing.T) {
	t.Parallel()

	request, err := normalizeSegmentQuery(domain.SegmentQueryRequest{
		Conditions: []domain.SegmentCondition{{TagCode: "last_message_gap_days", Op: "GTE", Value: "7"}},
		Page:       1,
		Size:       10,
	})
	if err != nil {
		t.Fatalf("expected numeric op to be valid, got %v", err)
	}
	if request.Conditions[0].Op != "gte" {
		t.Fatalf("expected gte, got %s", request.Conditions[0].Op)
	}
}

func TestNormalizeSegmentQueryAllowsProfileScope(t *testing.T) {
	t.Parallel()

	request, err := normalizeSegmentQuery(domain.SegmentQueryRequest{
		Conditions: []domain.SegmentCondition{{Scope: "PROFILE", TagCode: "journey_stage", Op: "EQ", Value: "register"}},
	})
	if err != nil {
		t.Fatalf("expected profile scope to be valid, got %v", err)
	}
	if request.Conditions[0].Scope != "profile" {
		t.Fatalf("expected profile scope, got %+v", request.Conditions[0])
	}
}

func TestNormalizeSegmentQueryAllowsExpandedProfileFields(t *testing.T) {
	t.Parallel()

	request, err := normalizeSegmentQuery(domain.SegmentQueryRequest{
		Conditions: []domain.SegmentCondition{{Scope: "profile", TagCode: "msg_count_30d", Op: "gte", Value: "5"}},
		Fields:     []string{"msg_count_7d", "message_days_30d", "night_message_ratio_high"},
		SortBy:     "msg_count_30d",
	})
	if err != nil {
		t.Fatalf("expected expanded profile fields to be valid, got %v", err)
	}
	if request.SortBy != "msg_count_30d" {
		t.Fatalf("unexpected sortBy: %s", request.SortBy)
	}
	if len(request.Fields) != 3 {
		t.Fatalf("unexpected fields: %+v", request.Fields)
	}
}

func TestNormalizeSegmentQueryRejectsUnsupportedField(t *testing.T) {
	t.Parallel()

	_, err := normalizeSegmentQuery(domain.SegmentQueryRequest{
		Conditions: []domain.SegmentCondition{{TagCode: "journey_stage", Op: "eq", Value: "register"}},
		Fields:     []string{"phone"},
	})
	if err == nil {
		t.Fatal("expected unsupported field to fail")
	}
}

func TestNormalizeSegmentQueryRejectsUnsupportedMatchType(t *testing.T) {
	t.Parallel()

	_, err := normalizeSegmentQuery(domain.SegmentQueryRequest{
		Conditions: []domain.SegmentCondition{{TagCode: "journey_stage", Op: "eq", Value: "register"}},
		MatchType:  "xor",
	})
	if err == nil {
		t.Fatal("expected unsupported match_type to fail")
	}
}

func TestNormalizeSegmentPageRejectsOutsideWindow(t *testing.T) {
	t.Parallel()

	_, _, err := normalizeSegmentPage(21, 100)
	if err == nil {
		t.Fatal("expected page outside snapshot window to fail")
	}
}

func TestPaginateSegmentItems(t *testing.T) {
	t.Parallel()

	items := []domain.SegmentResultItem{
		{UserID: 1},
		{UserID: 2},
		{UserID: 3},
	}

	page := paginateSegmentItems(items, 2, 2)
	if len(page) != 1 || page[0].UserID != 3 {
		t.Fatalf("unexpected page data: %+v", page)
	}
}

func TestApplySegmentFieldSelection(t *testing.T) {
	t.Parallel()

	items := []domain.SegmentResultItem{
		{
			UserID:      1,
			PhoneMasked: "138****8000",
			Profile: &domain.Profile{
				JourneyStage: "register",
				UpdatedAt:    time.Date(2026, 4, 7, 10, 0, 0, 0, time.UTC),
			},
		},
	}

	projected := applySegmentFieldSelection(items, []string{"journey_stage", "updated_at"})
	if projected[0].Profile != nil {
		t.Fatal("expected projected response to hide full profile")
	}
	if projected[0].SelectedProfile["journey_stage"] != "register" {
		t.Fatalf("unexpected selected profile: %+v", projected[0].SelectedProfile)
	}
}

func TestBuildSegmentCSV(t *testing.T) {
	t.Parallel()

	payload, err := buildSegmentCSV(&domain.SegmentTaskDetail{
		TaskID: 1,
		Status: "completed",
		Fields: []string{"journey_stage", "risk_level"},
		Items: []domain.SegmentResultItem{
			{
				UserID:      1,
				PhoneMasked: "138****8000",
				Profile: &domain.Profile{
					JourneyStage: "register",
					RiskLevel:    "low",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("expected csv build to succeed, got %v", err)
	}
	if !strings.Contains(string(payload), "journey_stage") || !strings.Contains(string(payload), "register") {
		t.Fatalf("unexpected csv payload: %s", string(payload))
	}
}

func TestBuildProfileFromTagStateExpandedFields(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 8, 10, 0, 0, 0, time.UTC)
	profile := buildProfileFromTagState(7, &domain.TagState{
		UserID: 7,
		Phone:  "13800138000",
		Stats: &domain.MessageDailyStats{
			MsgCount7D:           4,
			MsgCount30D:          8,
			MessageDays30D:       6,
			NightMessageCount30D: 5,
			DominantSlot:         "night",
			LastMessageAt:        now.Add(-2 * time.Hour),
		},
		Tags: []domain.UserTag{
			{TagCode: "message_activity_level", TagValue: "medium"},
			{TagCode: "risk_abnormal_night", TagValue: "true"},
			{TagCode: "biz_theme_travel", TagValue: "high"},
			{TagCode: "intent_membership_renew", TagValue: "true"},
		},
	}, now)

	if profile == nil {
		t.Fatal("expected profile to be built")
	}
	if profile.MsgCount7D != 4 || profile.MsgCount30D != 8 || profile.MessageDays30D != 6 {
		t.Fatalf("unexpected count fields: %+v", profile)
	}
	if !profile.NightMessageRatioHigh {
		t.Fatalf("expected night message ratio to be high: %+v", profile)
	}
	if profile.RiskLevel != "medium" {
		t.Fatalf("expected medium risk, got %+v", profile)
	}
	if len(profile.TopBizThemes) != 1 || profile.TopBizThemes[0] != "travel" {
		t.Fatalf("unexpected biz themes: %+v", profile.TopBizThemes)
	}
	if len(profile.Intents) != 1 || profile.Intents[0] != "membership_renew" {
		t.Fatalf("unexpected intents: %+v", profile.Intents)
	}
}

func TestNormalizeSegmentTaskListRequest(t *testing.T) {
	t.Parallel()

	request, err := normalizeSegmentTaskListRequest(domain.SegmentTaskListRequest{
		Actor:     " ops-console ",
		Status:    " COMPLETED ",
		SortBy:    " CREATED_AT ",
		SortOrder: " DESC ",
	})
	if err != nil {
		t.Fatalf("expected valid task list request, got %v", err)
	}
	if request.Actor != "ops-console" || request.Status != "completed" {
		t.Fatalf("unexpected normalized task list request: %+v", request)
	}
	if request.SortBy != "created_at" || request.SortOrder != "desc" {
		t.Fatalf("unexpected sort normalization: %+v", request)
	}
	if request.Page != 1 || request.Size != 20 {
		t.Fatalf("unexpected default pagination: %+v", request)
	}
}

func TestNormalizeSegmentTaskListRequestRejectsUnsupportedStatus(t *testing.T) {
	t.Parallel()

	_, err := normalizeSegmentTaskListRequest(domain.SegmentTaskListRequest{
		Status: "paused",
	})
	if err == nil {
		t.Fatal("expected unsupported status to fail")
	}
}

func TestNormalizeSegmentTaskListRequestRejectsInvalidTimeRange(t *testing.T) {
	t.Parallel()

	from := time.Date(2026, 4, 8, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 4, 7, 0, 0, 0, 0, time.UTC)
	_, err := normalizeSegmentTaskListRequest(domain.SegmentTaskListRequest{
		CreatedFrom: &from,
		CreatedTo:   &to,
	})
	if err == nil {
		t.Fatal("expected invalid time range to fail")
	}
}

func TestNormalizeBatchRebuildRequest(t *testing.T) {
	t.Parallel()

	request, err := normalizeBatchRebuildRequest(domain.ProfileRebuildBatchRequest{
		UserIDs: []int64{1, 2, 2, -1},
		Async:   true,
	}, 50)
	if err != nil {
		t.Fatalf("expected valid batch rebuild request, got %v", err)
	}
	if len(request.UserIDs) != 2 || request.UserIDs[0] != 1 || request.Limit != 50 || !request.Async {
		t.Fatalf("unexpected normalized batch rebuild request: %+v", request)
	}
}

func TestNormalizeBatchRebuildRequestRejectsLargeLimit(t *testing.T) {
	t.Parallel()

	_, err := normalizeBatchRebuildRequest(domain.ProfileRebuildBatchRequest{Limit: 1001}, 100)
	if err == nil {
		t.Fatal("expected large limit to fail")
	}
}

func TestNormalizeProfileRebuildTaskListRequest(t *testing.T) {
	t.Parallel()

	request, err := normalizeProfileRebuildTaskListRequest(domain.ProfileRebuildTaskListRequest{
		Actor:  " ops-console ",
		Status: " PENDING ",
		Scope:  " EXPLICIT_USER_IDS ",
	})
	if err != nil {
		t.Fatalf("expected valid rebuild task list request, got %v", err)
	}
	if request.Actor != "ops-console" || request.Status != "pending" || request.Scope != "explicit_user_ids" {
		t.Fatalf("unexpected normalized rebuild task list request: %+v", request)
	}
	if request.Page != 1 || request.Size != 20 {
		t.Fatalf("unexpected default pagination: %+v", request)
	}
}

func TestNormalizeProfileRebuildTaskStatsRequest(t *testing.T) {
	t.Parallel()

	request, err := normalizeProfileRebuildTaskStatsRequest(domain.ProfileRebuildTaskStatsRequest{
		Actor:  " ops-console ",
		Status: " CANCELLED ",
		Scope:  " RECENT_ACTIVE_USERS ",
	})
	if err != nil {
		t.Fatalf("expected valid rebuild task stats request, got %v", err)
	}
	if request.Actor != "ops-console" || request.Status != "cancelled" || request.Scope != "recent_active_users" {
		t.Fatalf("unexpected normalized rebuild task stats request: %+v", request)
	}
}

func TestNormalizeProfileRebuildTaskListRequestRejectsUnsupportedScope(t *testing.T) {
	t.Parallel()

	_, err := normalizeProfileRebuildTaskListRequest(domain.ProfileRebuildTaskListRequest{
		Scope: "manual",
	})
	if err == nil {
		t.Fatal("expected unsupported scope to fail")
	}
}

func TestNormalizeProfileRebuildFailurePage(t *testing.T) {
	t.Parallel()

	page, size, err := normalizeProfileRebuildFailurePage(0, 0)
	if err != nil {
		t.Fatalf("expected failure page normalization to succeed, got %v", err)
	}
	if page != 1 || size != 50 {
		t.Fatalf("unexpected pagination defaults: page=%d size=%d", page, size)
	}
}

func TestNormalizeProfileRebuildItemPage(t *testing.T) {
	t.Parallel()

	page, size, err := normalizeProfileRebuildItemPage(0, 0)
	if err != nil {
		t.Fatalf("expected item page normalization to succeed, got %v", err)
	}
	if page != 1 || size != 100 {
		t.Fatalf("unexpected pagination defaults: page=%d size=%d", page, size)
	}
}

func TestNormalizeProfileRebuildItemStatusFilter(t *testing.T) {
	t.Parallel()

	status, err := normalizeProfileRebuildItemStatusFilter(" failed ")
	if err != nil {
		t.Fatalf("expected status filter normalization to succeed, got %v", err)
	}
	if status != "failed" {
		t.Fatalf("unexpected normalized status: %s", status)
	}
}

func TestNormalizeProfileRebuildItemStatusFilterAllowsCancelled(t *testing.T) {
	t.Parallel()

	status, err := normalizeProfileRebuildItemStatusFilter(" cancelled ")
	if err != nil {
		t.Fatalf("expected cancelled status filter normalization to succeed, got %v", err)
	}
	if status != "cancelled" {
		t.Fatalf("unexpected normalized status: %s", status)
	}
}

func TestBuildProfileRebuildCSV(t *testing.T) {
	t.Parallel()

	payload, err := buildProfileRebuildCSV([]domain.ProfileRebuildTaskItem{
		{
			UserID:    1,
			Status:    "failed",
			Error:     "profile not found",
			UpdatedAt: time.Date(2026, 4, 8, 10, 0, 0, 0, time.UTC),
		},
	})
	if err != nil {
		t.Fatalf("expected rebuild csv build to succeed, got %v", err)
	}
	if !strings.Contains(string(payload), "user_id,status,error,updated_at") || !strings.Contains(string(payload), "profile not found") {
		t.Fatalf("unexpected csv payload: %s", string(payload))
	}
}
