package domain

import "time"

type UserTag struct {
	UserID     int64      `json:"user_id"`
	TagCode    string     `json:"tag_code"`
	TagValue   string     `json:"tag_value"`
	Score      float64    `json:"score"`
	Confidence float64    `json:"confidence"`
	Source     string     `json:"source"`
	IsPrimary  bool       `json:"is_primary"`
	UpdatedAt  time.Time  `json:"updated_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
}

type TagEvidence struct {
	UserID          int64     `json:"user_id"`
	TagCode         string    `json:"tag_code"`
	MessageID       int64     `json:"message_id"`
	EvidenceExcerpt string    `json:"evidence_excerpt"`
	EvidenceHash    string    `json:"evidence_hash"`
	EvidenceTime    time.Time `json:"evidence_time"`
}

type RuleResult struct {
	Tags      []UserTag
	Evidences []TagEvidence
	IsAuth    bool
	Platform  string
	TimeSlot  string
}

type MessageDailyStats struct {
	MsgCount7D              int       `json:"msg_count_7d"`
	MsgCount30D             int       `json:"msg_count_30d"`
	MessageDays30D          int       `json:"message_days_30d"`
	NightMessageCount30D    int       `json:"night_message_count_30d"`
	DominantSlot            string    `json:"dominant_time_slot"`
	LastMessageAt           time.Time `json:"last_message_at"`
	RecentAuthCount         int       `json:"recent_auth_count"`
	RecentAuthPlatformCount int       `json:"recent_auth_platform_count"`
}

type TagState struct {
	UserID int64              `json:"user_id"`
	Phone  string             `json:"phone"`
	Stats  *MessageDailyStats `json:"stats,omitempty"`
	Tags   []UserTag          `json:"tags"`
}

type TagSegmentCondition struct {
	TagCode string   `json:"tag_code"`
	Op      string   `json:"op"`
	Value   string   `json:"value,omitempty"`
	Values  []string `json:"values,omitempty"`
}

type TagUserQueryRequest struct {
	Conditions []TagSegmentCondition `json:"conditions"`
	MatchType  string                `json:"match_type,omitempty"`
	Limit      int                   `json:"limit,omitempty"`
}

type TagUserQueryResponse struct {
	Total   int     `json:"total"`
	UserIDs []int64 `json:"user_ids"`
}

type RecentActiveUsersResponse struct {
	Limit   int     `json:"limit"`
	UserIDs []int64 `json:"user_ids"`
}
