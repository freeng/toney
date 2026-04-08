package service

import (
	"testing"
	"time"

	"user_persona/services/tag-service/internal/domain"
)

func TestIsNightMessageRatioHigh(t *testing.T) {
	t.Parallel()

	if !isNightMessageRatioHigh(3, 4) {
		t.Fatal("expected high night message ratio")
	}
	if isNightMessageRatioHigh(1, 3) {
		t.Fatal("expected low night message ratio when sample size is too small")
	}
	if isNightMessageRatioHigh(1, 4) {
		t.Fatal("expected low night message ratio")
	}
}

func TestNormalizeBatchRebuildRequest(t *testing.T) {
	t.Parallel()

	request, err := normalizeBatchRebuildRequest(domain.TagRebuildBatchRequest{
		UserIDs: []int64{7, 7, 0, 9},
	}, 50)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(request.UserIDs) != 2 || request.UserIDs[0] != 7 || request.UserIDs[1] != 9 {
		t.Fatalf("expected deduped user ids, got %+v", request.UserIDs)
	}
	if request.Limit != 50 {
		t.Fatalf("expected fallback limit, got %d", request.Limit)
	}
}

func TestNormalizeTagRebuildTaskListRequest(t *testing.T) {
	t.Parallel()

	from := time.Date(2026, 4, 1, 0, 0, 0, 0, time.Local)
	to := time.Date(2026, 4, 8, 0, 0, 0, 0, time.Local)
	request, err := normalizeTagRebuildTaskListRequest(domain.TagRebuildTaskListRequest{
		Actor:       " ops ",
		Status:      " RUNNING ",
		Scope:       " RECENT_ACTIVE_USERS ",
		Page:        0,
		Size:        0,
		CreatedFrom: &from,
		CreatedTo:   &to,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if request.Actor != "ops" || request.Status != "running" || request.Scope != "recent_active_users" {
		t.Fatalf("expected normalized request, got %+v", request)
	}
	if request.Page != 1 || request.Size != 20 {
		t.Fatalf("expected default paging, got page=%d size=%d", request.Page, request.Size)
	}
}
