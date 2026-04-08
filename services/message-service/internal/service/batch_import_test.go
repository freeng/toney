package service

import (
	"strings"
	"testing"
	"time"
)

func TestValidateBatchImportRequest(t *testing.T) {
	t.Parallel()

	err := validateBatchImportRequest(ImportBatchRequest{
		Items: []ImportRequest{{Phone: "13800138000", Content: "test", SentAt: time.Now()}},
	})
	if err != nil {
		t.Fatalf("expected request to be valid, got %v", err)
	}

	if err := validateBatchImportRequest(ImportBatchRequest{}); err == nil {
		t.Fatal("expected empty batch to be invalid")
	}
}

func TestNormalizeImportFileFormat(t *testing.T) {
	t.Parallel()

	format, err := normalizeImportFileFormat("", "messages.csv")
	if err != nil {
		t.Fatalf("expected csv format to be detected, got %v", err)
	}
	if format != "csv" {
		t.Fatalf("expected csv, got %s", format)
	}

	format, err = normalizeImportFileFormat("json", "messages.txt")
	if err != nil {
		t.Fatalf("expected explicit json format to be accepted, got %v", err)
	}
	if format != "json" {
		t.Fatalf("expected json, got %s", format)
	}
}

func TestParseJSONImportRequests(t *testing.T) {
	t.Parallel()

	items, err := parseJSONImportRequests([]byte(`{"items":[{"phone":"13800138000","content":"hello","sent_at":"2026-04-07T10:30:00+08:00"}]}`))
	if err != nil {
		t.Fatalf("expected wrapped json to parse, got %v", err)
	}
	if len(items) != 1 || items[0].Phone != "13800138000" {
		t.Fatalf("unexpected items: %+v", items)
	}

	items, err = parseJSONImportRequests([]byte(`[{"phone":"13800138001","content":"hello","sent_at":"2026-04-07T10:30:00+08:00"}]`))
	if err != nil {
		t.Fatalf("expected array json to parse, got %v", err)
	}
	if len(items) != 1 || items[0].Phone != "13800138001" {
		t.Fatalf("unexpected items: %+v", items)
	}

	items, err = parseJSONImportRequests([]byte("\xef\xbb\xbf[{\"phone\":\"13800138002\",\"content\":\"hello\",\"sent_at\":\"2026-04-07T10:30:00+08:00\"}]"))
	if err != nil {
		t.Fatalf("expected bom json to parse, got %v", err)
	}
	if len(items) != 1 || items[0].Phone != "13800138002" {
		t.Fatalf("unexpected bom items: %+v", items)
	}

	items, err = parseJSONImportRequests([]byte(`{"phone":"13800138003","content":"hello","sent_at":"2026-04-07T10:30:00+08:00"}`))
	if err != nil {
		t.Fatalf("expected single object json to parse, got %v", err)
	}
	if len(items) != 1 || items[0].Phone != "13800138003" {
		t.Fatalf("unexpected single object items: %+v", items)
	}
}

func TestParseCSVImportRequests(t *testing.T) {
	t.Parallel()

	items, err := parseCSVImportRequests([]byte("phone,content,sent_at\n13800138000,hello,2026-04-07T10:30:00+08:00\n"))
	if err != nil {
		t.Fatalf("expected csv to parse, got %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].Phone != "13800138000" || items[0].Content != "hello" {
		t.Fatalf("unexpected item: %+v", items[0])
	}
}

func TestParseCSVImportRequestsRejectsBadHeader(t *testing.T) {
	t.Parallel()

	_, err := parseCSVImportRequests([]byte("phone,content\n13800138000,hello\n"))
	if err == nil {
		t.Fatal("expected csv without sent_at to fail")
	}
	if !strings.Contains(err.Error(), "csv header") {
		t.Fatalf("unexpected error: %v", err)
	}
}
