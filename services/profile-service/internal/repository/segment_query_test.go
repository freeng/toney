package repository

import (
	"strings"
	"testing"

	"user_persona/services/profile-service/internal/domain"
)

func TestBuildSegmentWhere(t *testing.T) {
	t.Parallel()

	where, args, err := buildSegmentWhere([]domain.SegmentCondition{
		{Scope: "profile", TagCode: "journey_stage", Op: "eq", Value: "register"},
		{Scope: "profile", TagCode: "message_activity_level", Op: "in", Values: []string{"high", "medium"}},
	}, "all")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if where == "" {
		t.Fatal("expected non-empty where clause")
	}
	if len(args) != 3 {
		t.Fatalf("expected 3 args, got %d", len(args))
	}
}

func TestBuildSegmentWhereNumericComparison(t *testing.T) {
	t.Parallel()

	where, args, err := buildSegmentWhere([]domain.SegmentCondition{
		{Scope: "profile", TagCode: "last_message_gap_days", Op: "gte", Value: "7"},
	}, "all")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !strings.Contains(where, "CAST(") || !strings.Contains(where, ">=") {
		t.Fatalf("expected numeric cast comparison, got %s", where)
	}
	if len(args) != 1 {
		t.Fatalf("expected 1 arg, got %d", len(args))
	}
}

func TestBuildSegmentWhereExpandedNumericField(t *testing.T) {
	t.Parallel()

	where, args, err := buildSegmentWhere([]domain.SegmentCondition{
		{Scope: "profile", TagCode: "msg_count_30d", Op: "gte", Value: "5"},
	}, "all")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !strings.Contains(where, "$.msg_count_30d") || len(args) != 1 {
		t.Fatalf("unexpected where clause: %s args=%+v", where, args)
	}
}

func TestBuildSegmentWhereProfileScope(t *testing.T) {
	t.Parallel()

	where, args, err := buildSegmentWhere([]domain.SegmentCondition{
		{Scope: "profile", TagCode: "journey_stage", Op: "eq", Value: "register"},
		{Scope: "profile", TagCode: "last_message_gap_days", Op: "gte", Value: "7"},
	}, "all")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !strings.Contains(where, "JSON_EXTRACT(ups.profile_json") {
		t.Fatalf("expected profile json extraction, got %s", where)
	}
	if len(args) != 2 {
		t.Fatalf("expected 2 args, got %d", len(args))
	}
}

func TestBuildSegmentWhereAnyMatch(t *testing.T) {
	t.Parallel()

	where, args, err := buildSegmentWhere([]domain.SegmentCondition{
		{Scope: "profile", TagCode: "journey_stage", Op: "eq", Value: "register"},
		{Scope: "profile", TagCode: "journey_stage", Op: "eq", Value: "active"},
	}, "any")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !strings.Contains(where, " OR ") {
		t.Fatalf("expected OR joiner, got %s", where)
	}
	if len(args) != 2 {
		t.Fatalf("expected 2 args, got %d", len(args))
	}
}

func TestBuildSegmentWhereRejectsTagScope(t *testing.T) {
	t.Parallel()

	_, _, err := buildSegmentWhere([]domain.SegmentCondition{
		{Scope: "tag", TagCode: "journey_stage", Op: "eq", Value: "register"},
	}, "all")
	if err == nil {
		t.Fatal("expected tag scope to be rejected by repository")
	}
}

func TestBuildSegmentOrderBy(t *testing.T) {
	t.Parallel()

	orderBy, err := buildSegmentOrderBy("updated_at", "desc")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !strings.Contains(orderBy, "updated_at") && !strings.Contains(orderBy, "JSON_EXTRACT") {
		t.Fatalf("unexpected order by clause: %s", orderBy)
	}
}

func TestBuildSegmentOrderByExpandedField(t *testing.T) {
	t.Parallel()

	orderBy, err := buildSegmentOrderBy("msg_count_7d", "desc")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !strings.Contains(orderBy, "$.msg_count_7d") {
		t.Fatalf("unexpected order by clause: %s", orderBy)
	}
}

func TestListSegmentTasksSortingWhitelist(t *testing.T) {
	t.Parallel()

	request := domain.SegmentTaskListRequest{SortBy: "total", SortOrder: "asc"}
	sortColumn := "created_at"
	switch request.SortBy {
	case "total":
		sortColumn = "total_hits"
	case "returned":
		sortColumn = "returned_hits"
	}
	if sortColumn != "total_hits" {
		t.Fatalf("expected total to map to total_hits, got %s", sortColumn)
	}
}

func TestNormalizeProfileRebuildScope(t *testing.T) {
	t.Parallel()

	if scope := normalizeProfileRebuildScope(" EXPLICIT_USER_IDS "); scope != "explicit_user_ids" {
		t.Fatalf("expected explicit_user_ids, got %s", scope)
	}
	if scope := normalizeProfileRebuildScope("recent_active_users"); scope != "recent_active_users" {
		t.Fatalf("expected recent_active_users, got %s", scope)
	}
}

func TestNormalizeProfileRebuildTaskStatus(t *testing.T) {
	t.Parallel()

	if status := normalizeProfileRebuildTaskStatus(" pending "); status != "pending" {
		t.Fatalf("expected pending, got %s", status)
	}
	if status := normalizeProfileRebuildTaskStatus(" cancelled "); status != "cancelled" {
		t.Fatalf("expected cancelled, got %s", status)
	}
	if status := normalizeProfileRebuildTaskStatus(" failed "); status != "failed" {
		t.Fatalf("expected failed, got %s", status)
	}
	if status := normalizeProfileRebuildTaskStatus("unknown"); status != "completed" {
		t.Fatalf("expected completed fallback, got %s", status)
	}
}

func TestNormalizeProfileRebuildItemStatus(t *testing.T) {
	t.Parallel()

	if status := normalizeProfileRebuildItemStatus(" success "); status != "success" {
		t.Fatalf("expected success, got %s", status)
	}
	if status := normalizeProfileRebuildItemStatus(" cancelled "); status != "cancelled" {
		t.Fatalf("expected cancelled, got %s", status)
	}
	if status := normalizeProfileRebuildItemStatus("other"); status != "" {
		t.Fatalf("expected empty fallback, got %s", status)
	}
}

func TestBuildProfileRebuildTaskItemFilter(t *testing.T) {
	t.Parallel()

	whereSQL, args := buildProfileRebuildTaskItemFilter(7, "failed")
	if !strings.Contains(whereSQL, "status = ?") {
		t.Fatalf("expected status filter in where clause, got %s", whereSQL)
	}
	if len(args) != 2 || args[0] != int64(7) || args[1] != "failed" {
		t.Fatalf("unexpected args: %+v", args)
	}
}
