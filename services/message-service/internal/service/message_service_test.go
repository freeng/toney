package service

import (
	"testing"
	"time"
)

func TestBuildDedupKeyStable(t *testing.T) {
	t.Parallel()

	sentAt := time.Date(2026, 4, 7, 10, 30, 0, 0, time.FixedZone("CST", 8*3600))
	left := BuildDedupKey("13800138000", "hello", sentAt)
	right := BuildDedupKey("13800138000", "hello", sentAt)
	if left != right {
		t.Fatalf("expected same dedup key, got %s and %s", left, right)
	}
}

func TestValidateImportRequest(t *testing.T) {
	t.Parallel()

	err := validateImportRequest(ImportRequest{
		Phone:   "13800138000",
		Content: "test",
		SentAt:  time.Now(),
	})
	if err != nil {
		t.Fatalf("expected request to be valid, got %v", err)
	}

	if err := validateImportRequest(ImportRequest{}); err == nil {
		t.Fatal("expected empty request to be invalid")
	}
}
