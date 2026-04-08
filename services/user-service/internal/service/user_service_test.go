package service

import "testing"

func TestNormalizePhoneAtInit(t *testing.T) {
	t.Parallel()

	if _, err := normalizeForTest(" +86 138-0013-8000 "); err != nil {
		t.Fatalf("expected valid phone, got error: %v", err)
	}
}

func normalizeForTest(raw string) (string, error) {
	return normalizePhone(raw)
}
