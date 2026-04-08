package rules

import (
	"testing"
	"time"

	"user_persona/internal/contracts/events"
	"user_persona/services/tag-service/internal/domain"
)

func TestEvaluateRefundIntent(t *testing.T) {
	t.Parallel()

	result := NewEngine().Evaluate(events.SmsMessageCreated{
		MessageID: 1,
		UserID:    7,
		Phone:     "13800138000",
		Content:   "【某平台】您的订单已退款，退款到账请注意查收。",
		SentAt:    time.Date(2026, 4, 8, 10, 0, 0, 0, time.FixedZone("CST", 8*3600)),
	})

	assertHasTag(t, result.Tags, "intent_refund")
	assertHasTag(t, result.Tags, "biz_theme_finance")
	assertHasTagValue(t, result.Tags, "journey_stage", "after_sale")
}

func TestEvaluateDeliveryIntent(t *testing.T) {
	t.Parallel()

	result := NewEngine().Evaluate(events.SmsMessageCreated{
		MessageID: 2,
		UserID:    8,
		Phone:     "13800138001",
		Content:   "【某电商】您购买的商品已发货，快递单号SF123456，请及时查收。",
		SentAt:    time.Date(2026, 4, 8, 11, 0, 0, 0, time.FixedZone("CST", 8*3600)),
	})

	assertHasTag(t, result.Tags, "intent_delivery")
	assertHasTag(t, result.Tags, "biz_theme_logistics")
	assertHasTagValue(t, result.Tags, "journey_stage", "delivery")
}

func TestEvaluateTravelRenewAndSensitiveRisk(t *testing.T) {
	t.Parallel()

	result := NewEngine().Evaluate(events.SmsMessageCreated{
		MessageID: 3,
		UserID:    9,
		Phone:     "13800138002",
		Content:   "【某出行】您的会员到期，请及时续费。若逾期未处理，账户可能进入黑名单，机票酒店权益将失效。",
		SentAt:    time.Date(2026, 4, 8, 12, 0, 0, 0, time.FixedZone("CST", 8*3600)),
	})

	assertHasTag(t, result.Tags, "biz_theme_travel")
	assertHasTag(t, result.Tags, "intent_membership_renew")
	assertHasTag(t, result.Tags, "risk_sensitive_keywords")
}

func TestEvaluateEducationTheme(t *testing.T) {
	t.Parallel()

	result := NewEngine().Evaluate(events.SmsMessageCreated{
		MessageID: 4,
		UserID:    10,
		Phone:     "13800138003",
		Content:   "【某教育】您的课程将于今晚开课，请按时参加培训并完成作业。",
		SentAt:    time.Date(2026, 4, 8, 18, 0, 0, 0, time.FixedZone("CST", 8*3600)),
	})

	assertHasTag(t, result.Tags, "biz_theme_education")
}

func assertHasTag(t *testing.T, tags []domain.UserTag, tagCode string) {
	t.Helper()
	for _, tag := range tags {
		if tag.TagCode == tagCode {
			return
		}
	}
	t.Fatalf("expected tag %s to exist, got %+v", tagCode, tags)
}

func assertHasTagValue(t *testing.T, tags []domain.UserTag, tagCode, tagValue string) {
	t.Helper()
	for _, tag := range tags {
		if tag.TagCode == tagCode && tag.TagValue == tagValue {
			return
		}
	}
	t.Fatalf("expected tag %s=%s to exist, got %+v", tagCode, tagValue, tags)
}
