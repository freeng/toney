package repository

import (
	"strings"
	"testing"
	"time"

	"user_persona/services/tag-service/internal/domain"
)

func TestBuildSingleTagQueryConditionUsesDedicatedTable(t *testing.T) {
	t.Parallel()

	clause, args, err := buildSingleTagQueryCondition(0, domain.TagSegmentCondition{
		TagCode: "journey_stage",
		Op:      "eq",
		Value:   "register",
	}, time.Now())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !strings.Contains(clause, tagServiceUserTagTable) {
		t.Fatalf("expected dedicated tag table in clause, got %s", clause)
	}
	if len(args) != 3 {
		t.Fatalf("expected 3 args, got %d", len(args))
	}
}

func TestBuildTagQueryWhereUsesAnyJoiner(t *testing.T) {
	t.Parallel()

	where, args, err := buildTagQueryWhere([]domain.TagSegmentCondition{
		{TagCode: "journey_stage", Op: "eq", Value: "register"},
		{TagCode: "journey_stage", Op: "eq", Value: "active"},
	}, "any", time.Now())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !strings.Contains(where, " OR ") {
		t.Fatalf("expected OR joiner, got %s", where)
	}
	if !strings.Contains(where, tagServiceUserTagTable) {
		t.Fatalf("expected dedicated tag table in clause, got %s", where)
	}
	if len(args) != 6 {
		t.Fatalf("expected 6 args, got %d", len(args))
	}
}

func TestBuildTagRebuildTaskItemFilter(t *testing.T) {
	t.Parallel()

	whereSQL, args := buildTagRebuildTaskItemFilter(7, "failed")
	if !strings.Contains(whereSQL, "status = ?") {
		t.Fatalf("expected status filter, got %s", whereSQL)
	}
	if len(args) != 2 || args[0] != int64(7) || args[1] != "failed" {
		t.Fatalf("unexpected args: %+v", args)
	}
}

func TestBuildTagRebuildTaskItemFilterSupportsCancelled(t *testing.T) {
	t.Parallel()

	whereSQL, args := buildTagRebuildTaskItemFilter(7, "cancelled")
	if !strings.Contains(whereSQL, "status = ?") {
		t.Fatalf("expected status filter, got %s", whereSQL)
	}
	if len(args) != 2 || args[0] != int64(7) || args[1] != "cancelled" {
		t.Fatalf("unexpected args: %+v", args)
	}
}

func TestNormalizeTagRebuildTaskStatus(t *testing.T) {
	t.Parallel()

	if status := normalizeTagRebuildTaskStatus(" pending "); status != "pending" {
		t.Fatalf("expected pending, got %s", status)
	}
	if status := normalizeTagRebuildTaskStatus(" running "); status != "running" {
		t.Fatalf("expected running, got %s", status)
	}
	if status := normalizeTagRebuildTaskStatus(" failed "); status != "failed" {
		t.Fatalf("expected failed, got %s", status)
	}
	if status := normalizeTagRebuildTaskStatus(" cancelled "); status != "cancelled" {
		t.Fatalf("expected cancelled, got %s", status)
	}
	if status := normalizeTagRebuildTaskStatus("something-else"); status != "completed" {
		t.Fatalf("expected completed fallback, got %s", status)
	}
}
