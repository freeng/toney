package rules

import (
	"regexp"
	"strings"
	"time"

	"user_persona/internal/contracts/events"
	"user_persona/internal/platform/hashing"
	"user_persona/services/tag-service/internal/domain"
)

var (
	codePattern     = regexp.MustCompile(`\d{4,8}`)
	platformPattern = regexp.MustCompile(`【([^】]{1,20})】`)
)

type Engine struct{}

func NewEngine() *Engine {
	return &Engine{}
}

func (e *Engine) Evaluate(event events.SmsMessageCreated) domain.RuleResult {
	content := normalizeText(event.Content)
	now := event.SentAt
	result := domain.RuleResult{
		TimeSlot: detectTimeSlot(now),
		Platform: detectPlatform(event.Content),
	}
	seen := make(map[string]struct{})

	appendTag := func(tag domain.UserTag) {
		key := tag.TagCode + "\x00" + tag.TagValue
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		result.Tags = append(result.Tags, tag)
		result.Evidences = append(result.Evidences, domain.TagEvidence{
			UserID:          event.UserID,
			TagCode:         tag.TagCode,
			MessageID:       event.MessageID,
			EvidenceExcerpt: evidenceExcerpt(event.Content),
			EvidenceHash:    hashing.SHA256(event.Content),
			EvidenceTime:    event.SentAt,
		})
	}

	if isAuthMessage(content) {
		result.IsAuth = true
		intent := "intent_login"
		stage := "active"
		if hasAny(content, "注册", "开户") {
			intent = "intent_register"
			stage = "register"
		}
		appendTag(intentTag(event.UserID, intent, now, 0.95, 7*24*time.Hour))
		appendTag(singleStageTag(event.UserID, stage, now, 0.7))
	}

	if hasAny(content, "支付成功", "扣款", "账单", "分期", "付款", "缴费") && !hasAny(content, "退款", "退款到账", "退回") {
		appendTag(themeTag(event.UserID, "biz_theme_finance", now, 0.85))
		appendTag(intentTag(event.UserID, "intent_payment", now, 0.9, 30*24*time.Hour))
		appendTag(singleStageTag(event.UserID, "transaction", now, 0.75))
	}

	if hasAny(content, "退款", "退款到账", "退回", "售后") {
		appendTag(themeTag(event.UserID, "biz_theme_finance", now, 0.8))
		appendTag(intentTag(event.UserID, "intent_refund", now, 0.88, 30*24*time.Hour))
		appendTag(singleStageTag(event.UserID, "after_sale", now, 0.7))
	}

	if hasAny(content, "发货", "快递", "签收", "运单", "取件") {
		appendTag(themeTag(event.UserID, "biz_theme_logistics", now, 0.95))
		appendTag(intentTag(event.UserID, "intent_delivery", now, 0.92, 30*24*time.Hour))
		appendTag(singleStageTag(event.UserID, "delivery", now, 0.85))
	}

	if hasAny(content, "订单", "商品", "购物", "下单", "发货", "电商") {
		appendTag(themeTag(event.UserID, "biz_theme_ecommerce", now, 0.9))
	}

	if hasAny(content, "机票", "航班", "酒店", "民宿", "出行", "行程", "车票", "火车票") {
		appendTag(themeTag(event.UserID, "biz_theme_travel", now, 0.88))
	}

	if hasAny(content, "课程", "上课", "学费", "培训", "考试", "作业", "老师", "课堂", "教育") {
		appendTag(themeTag(event.UserID, "biz_theme_education", now, 0.88))
	}

	if hasAny(content, "续费", "会员到期", "自动续费", "包月", "年卡到期", "会员续费") {
		appendTag(intentTag(event.UserID, "intent_membership_renew", now, 0.85, 30*24*time.Hour))
	}

	if hasAny(content, "司法", "仲裁", "冻结", "黑名单", "逾期", "失信", "法院") {
		appendTag(riskTag(event.UserID, "risk_sensitive_keywords", now, 0.92, 30*24*time.Hour))
	}

	return result
}

func singleStageTag(userID int64, stage string, at time.Time, confidence float64) domain.UserTag {
	return domain.UserTag{
		UserID:     userID,
		TagCode:    "journey_stage",
		TagValue:   stage,
		Score:      0.8,
		Confidence: confidence,
		Source:     "rule_engine",
		IsPrimary:  true,
		UpdatedAt:  at,
		ExpiresAt:  ptrTime(at.Add(30 * 24 * time.Hour)),
	}
}

func themeTag(userID int64, code string, at time.Time, confidence float64) domain.UserTag {
	return domain.UserTag{
		UserID:     userID,
		TagCode:    code,
		TagValue:   "high",
		Score:      0.85,
		Confidence: confidence,
		Source:     "rule_engine",
		UpdatedAt:  at,
		ExpiresAt:  ptrTime(at.Add(90 * 24 * time.Hour)),
	}
}

func intentTag(userID int64, code string, at time.Time, confidence float64, ttl time.Duration) domain.UserTag {
	return domain.UserTag{
		UserID:     userID,
		TagCode:    code,
		TagValue:   "true",
		Score:      0.9,
		Confidence: confidence,
		Source:     "rule_engine",
		UpdatedAt:  at,
		ExpiresAt:  ptrTime(at.Add(ttl)),
	}
}

func riskTag(userID int64, code string, at time.Time, confidence float64, ttl time.Duration) domain.UserTag {
	return domain.UserTag{
		UserID:     userID,
		TagCode:    code,
		TagValue:   "true",
		Score:      0.92,
		Confidence: confidence,
		Source:     "rule_engine",
		IsPrimary:  true,
		UpdatedAt:  at,
		ExpiresAt:  ptrTime(at.Add(ttl)),
	}
}

func isAuthMessage(content string) bool {
	return hasAny(content, "验证码", "校验码", "动态码") && codePattern.MatchString(content)
}

func detectTimeSlot(at time.Time) string {
	hour := at.Hour()
	switch {
	case hour >= 6 && hour < 12:
		return "morning"
	case hour >= 12 && hour < 18:
		return "afternoon"
	case hour >= 18 && hour < 24:
		return "evening"
	default:
		return "night"
	}
}

func detectPlatform(content string) string {
	matches := platformPattern.FindStringSubmatch(content)
	if len(matches) > 1 {
		return matches[1]
	}
	return "unknown"
}

func evidenceExcerpt(content string) string {
	excerpt := content
	if len([]rune(excerpt)) > 60 {
		excerpt = string([]rune(excerpt)[:60])
	}
	excerpt = codePattern.ReplaceAllString(excerpt, "****")
	return excerpt
}

func normalizeText(content string) string {
	return strings.ToLower(strings.TrimSpace(content))
}

func hasAny(content string, keywords ...string) bool {
	for _, keyword := range keywords {
		if strings.Contains(content, strings.ToLower(keyword)) {
			return true
		}
	}
	return false
}

func ptrTime(value time.Time) *time.Time {
	return &value
}
