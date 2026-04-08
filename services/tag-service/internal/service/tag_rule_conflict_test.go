package service

import (
	"testing"

	"user_persona/services/tag-service/internal/domain"
)

func TestCompareRuleConflictDetectsHighOverlap(t *testing.T) {
	t.Parallel()

	target := domain.TagRule{
		Name:          "register-a",
		TagCode:       "intent_register",
		TagValue:      "true",
		Keywords:      []string{"注册", "开户"},
		RegexPatterns: []string{`\d{6}`},
		Platforms:     []string{"某平台"},
		TimeSlots:     []string{"morning"},
		RequiresCode:  true,
	}
	candidate := domain.TagRule{
		ID:            22,
		Name:          "register-b",
		Status:        "approved",
		TagCode:       "intent_register",
		TagValue:      "true",
		Keywords:      []string{"注册", "新人"},
		RegexPatterns: []string{`\d{6}`},
		Platforms:     []string{"某平台"},
		TimeSlots:     []string{"morning"},
		RequiresCode:  true,
	}

	item, ok := compareRuleConflict(target, candidate)
	if !ok {
		t.Fatalf("expected conflict to be detected")
	}
	if item.Severity != "high" {
		t.Fatalf("expected high severity, got %s", item.Severity)
	}
	if item.RuleID != 22 {
		t.Fatalf("expected candidate rule id 22, got %d", item.RuleID)
	}
	if len(item.SharedKeywords) == 0 || item.SharedKeywords[0] != "注册" {
		t.Fatalf("expected shared keyword registration, got %+v", item.SharedKeywords)
	}
}

func TestCompareRuleConflictSkipsWeakOverlap(t *testing.T) {
	t.Parallel()

	target := domain.TagRule{
		Name:      "register-a",
		TagCode:   "intent_register",
		TagValue:  "true",
		Keywords:  []string{"注册"},
		Platforms: []string{"某平台"},
	}
	candidate := domain.TagRule{
		ID:        23,
		Name:      "payment-b",
		Status:    "approved",
		TagCode:   "intent_payment",
		TagValue:  "true",
		Keywords:  []string{"支付"},
		Platforms: []string{"另一平台"},
	}

	_, ok := compareRuleConflict(target, candidate)
	if ok {
		t.Fatalf("expected weak overlap to be ignored")
	}
}
