package rules

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"user_persona/internal/contracts/events"
	"user_persona/internal/platform/hashing"
	"user_persona/services/tag-service/internal/domain"
)

func (e *Engine) EvaluateDynamic(event events.SmsMessageCreated, ruleSet []domain.TagRule) domain.RuleResult {
	content := normalizeText(event.Content)
	now := event.SentAt
	platform := detectPlatform(event.Content)
	timeSlot := detectTimeSlot(now)

	result := domain.RuleResult{
		Platform: platform,
		TimeSlot: timeSlot,
	}

	seenTags := make(map[string]struct{})
	seenEvidence := make(map[string]struct{})
	for _, rule := range ruleSet {
		if !rule.Enabled || !matchDynamicRule(rule, content, event.Content, platform, timeSlot) {
			continue
		}

		tag := domain.UserTag{
			UserID:     event.UserID,
			TagCode:    rule.TagCode,
			TagValue:   rule.TagValue,
			Score:      rule.Score,
			Confidence: rule.Confidence,
			Source:     rule.Source,
			IsPrimary:  rule.IsPrimary,
			UpdatedAt:  now,
		}
		if rule.TTLHours > 0 {
			expiresAt := now.Add(time.Duration(rule.TTLHours) * time.Hour)
			tag.ExpiresAt = &expiresAt
		}

		tagKey := tag.TagCode + "\x00" + tag.TagValue
		if _, ok := seenTags[tagKey]; !ok {
			seenTags[tagKey] = struct{}{}
			result.Tags = append(result.Tags, tag)
		}

		evidenceKey := tag.TagCode + "\x00" + fmt.Sprintf("%d", event.MessageID)
		if _, ok := seenEvidence[evidenceKey]; !ok {
			seenEvidence[evidenceKey] = struct{}{}
			result.Evidences = append(result.Evidences, domain.TagEvidence{
				UserID:          event.UserID,
				TagCode:         tag.TagCode,
				MessageID:       event.MessageID,
				EvidenceExcerpt: evidenceExcerpt(event.Content),
				EvidenceHash:    hashing.SHA256(event.Content),
				EvidenceTime:    event.SentAt,
			})
		}

		if rule.MarkAsAuth {
			result.IsAuth = true
		}
	}

	return result
}

func matchDynamicRule(rule domain.TagRule, normalizedContent, rawContent, platform, timeSlot string) bool {
	if len(rule.ExcludeKeywords) > 0 && matchTextGroup(normalizedContent, rule.ExcludeKeywords, "any") {
		return false
	}
	if len(rule.Keywords) > 0 && !matchTextGroup(normalizedContent, rule.Keywords, rule.MatchMode) {
		return false
	}
	if len(rule.RegexPatterns) > 0 && !matchRegexGroup(rawContent, rule.RegexPatterns, rule.MatchMode) {
		return false
	}
	if len(rule.Platforms) > 0 && !matchExactGroup(platform, rule.Platforms) {
		return false
	}
	if len(rule.TimeSlots) > 0 && !matchExactGroup(timeSlot, rule.TimeSlots) {
		return false
	}
	if rule.RequiresCode && !codePattern.MatchString(rawContent) {
		return false
	}
	return true
}

func matchTextGroup(content string, keywords []string, matchMode string) bool {
	if len(keywords) == 0 {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(matchMode), "all") {
		for _, keyword := range keywords {
			if !strings.Contains(content, strings.ToLower(strings.TrimSpace(keyword))) {
				return false
			}
		}
		return true
	}
	for _, keyword := range keywords {
		if strings.Contains(content, strings.ToLower(strings.TrimSpace(keyword))) {
			return true
		}
	}
	return false
}

func matchRegexGroup(content string, patterns []string, matchMode string) bool {
	if len(patterns) == 0 {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(matchMode), "all") {
		for _, pattern := range patterns {
			matched, err := regexp.MatchString(pattern, content)
			if err != nil || !matched {
				return false
			}
		}
		return true
	}
	for _, pattern := range patterns {
		matched, err := regexp.MatchString(pattern, content)
		if err == nil && matched {
			return true
		}
	}
	return false
}

func matchExactGroup(actual string, values []string) bool {
	actual = strings.ToLower(strings.TrimSpace(actual))
	for _, value := range values {
		if actual == strings.ToLower(strings.TrimSpace(value)) {
			return true
		}
	}
	return false
}
