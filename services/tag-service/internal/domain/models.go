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

type TagRebuildBatchRequest struct {
	UserIDs []int64 `json:"user_ids,omitempty"`
	Limit   int     `json:"limit,omitempty"`
	Async   bool    `json:"async,omitempty"`
}

type TagRebuildBatchFailure struct {
	UserID int64  `json:"user_id"`
	Error  string `json:"error"`
}

type TagRebuildBatchResponse struct {
	TaskID           int64                    `json:"task_id"`
	Status           string                   `json:"status"`
	Scope            string                   `json:"scope"`
	Requested        int                      `json:"requested"`
	Succeeded        int                      `json:"succeeded"`
	Failed           int                      `json:"failed"`
	Cancelled        int                      `json:"cancelled"`
	UserIDs          []int64                  `json:"user_ids"`
	CancelledUserIDs []int64                  `json:"cancelled_user_ids,omitempty"`
	Failures         []TagRebuildBatchFailure `json:"failures,omitempty"`
}

type TagRebuildTaskStatsRequest struct {
	Actor       string     `json:"actor,omitempty"`
	Status      string     `json:"status,omitempty"`
	Scope       string     `json:"scope,omitempty"`
	CreatedFrom *time.Time `json:"created_from,omitempty"`
	CreatedTo   *time.Time `json:"created_to,omitempty"`
}

type TagRebuildTaskStatsResponse struct {
	TotalTasks     int     `json:"total_tasks"`
	PendingTasks   int     `json:"pending_tasks"`
	RunningTasks   int     `json:"running_tasks"`
	CompletedTasks int     `json:"completed_tasks"`
	FailedTasks    int     `json:"failed_tasks"`
	CancelledTasks int     `json:"cancelled_tasks"`
	TotalRequested int     `json:"total_requested"`
	TotalSucceeded int     `json:"total_succeeded"`
	TotalFailed    int     `json:"total_failed"`
	TotalCancelled int     `json:"total_cancelled"`
	SuccessRate    float64 `json:"success_rate"`
}

type TagRebuildTaskListRequest struct {
	Actor       string     `json:"actor,omitempty"`
	Status      string     `json:"status,omitempty"`
	Scope       string     `json:"scope,omitempty"`
	CreatedFrom *time.Time `json:"created_from,omitempty"`
	CreatedTo   *time.Time `json:"created_to,omitempty"`
	Page        int        `json:"page"`
	Size        int        `json:"size"`
}

type TagRebuildTaskSummary struct {
	TaskID       int64      `json:"task_id"`
	Actor        string     `json:"actor"`
	Scope        string     `json:"scope"`
	Status       string     `json:"status"`
	ErrorMessage string     `json:"error_message,omitempty"`
	RetryCount   int        `json:"retry_count"`
	Requested    int        `json:"requested"`
	Succeeded    int        `json:"succeeded"`
	Failed       int        `json:"failed"`
	Cancelled    int        `json:"cancelled"`
	StartedAt    *time.Time `json:"started_at,omitempty"`
	UpdatedAt    time.Time  `json:"updated_at"`
	CreatedAt    time.Time  `json:"created_at"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
}

type TagRebuildTaskListResponse struct {
	Total int                     `json:"total"`
	Page  int                     `json:"page"`
	Size  int                     `json:"size"`
	Items []TagRebuildTaskSummary `json:"items"`
}

type TagRebuildTaskDetail struct {
	TaskID       int64                  `json:"task_id"`
	Actor        string                 `json:"actor"`
	Scope        string                 `json:"scope"`
	Status       string                 `json:"status"`
	ErrorMessage string                 `json:"error_message,omitempty"`
	RetryCount   int                    `json:"retry_count"`
	Requested    int                    `json:"requested"`
	Succeeded    int                    `json:"succeeded"`
	Failed       int                    `json:"failed"`
	Cancelled    int                    `json:"cancelled"`
	Request      TagRebuildBatchRequest `json:"request"`
	UserIDs      []int64                `json:"user_ids"`
	StartedAt    *time.Time             `json:"started_at,omitempty"`
	UpdatedAt    time.Time              `json:"updated_at"`
	CreatedAt    time.Time              `json:"created_at"`
	CompletedAt  *time.Time             `json:"completed_at,omitempty"`
}

type TagRebuildTaskFailureItem struct {
	UserID    int64     `json:"user_id"`
	Error     string    `json:"error"`
	UpdatedAt time.Time `json:"updated_at"`
}

type TagRebuildTaskFailurePage struct {
	TaskID int64                       `json:"task_id"`
	Status string                      `json:"status,omitempty"`
	Total  int                         `json:"total"`
	Page   int                         `json:"page"`
	Size   int                         `json:"size"`
	Items  []TagRebuildTaskFailureItem `json:"items"`
}

type TagRebuildTaskItem struct {
	UserID    int64     `json:"user_id"`
	Status    string    `json:"status"`
	Error     string    `json:"error,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

type TagRebuildTaskItemPage struct {
	TaskID int64                `json:"task_id"`
	Status string               `json:"status,omitempty"`
	Filter string               `json:"filter,omitempty"`
	Total  int                  `json:"total"`
	Page   int                  `json:"page"`
	Size   int                  `json:"size"`
	Items  []TagRebuildTaskItem `json:"items"`
}

type TagRebuildExport struct {
	Filename string
	Content  []byte
}

type TagRule struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Description     string     `json:"description,omitempty"`
	Enabled         bool       `json:"enabled"`
	Status          string     `json:"status"`
	Priority        int        `json:"priority"`
	MatchMode       string     `json:"match_mode"`
	Keywords        []string   `json:"keywords,omitempty"`
	ExcludeKeywords []string   `json:"exclude_keywords,omitempty"`
	RegexPatterns   []string   `json:"regex_patterns,omitempty"`
	Platforms       []string   `json:"platforms,omitempty"`
	TimeSlots       []string   `json:"time_slots,omitempty"`
	RequiresCode    bool       `json:"requires_code"`
	MarkAsAuth      bool       `json:"mark_as_auth"`
	TagCode         string     `json:"tag_code"`
	TagValue        string     `json:"tag_value"`
	Score           float64    `json:"score"`
	Confidence      float64    `json:"confidence"`
	Source          string     `json:"source"`
	IsPrimary       bool       `json:"is_primary"`
	TTLHours        int        `json:"ttl_hours"`
	CurrentVersion  int        `json:"current_version"`
	ApprovedVersion int        `json:"approved_version"`
	CreatedBy       string     `json:"created_by,omitempty"`
	UpdatedBy       string     `json:"updated_by,omitempty"`
	SubmittedBy     string     `json:"submitted_by,omitempty"`
	SubmittedAt     *time.Time `json:"submitted_at,omitempty"`
	ReviewedBy      string     `json:"reviewed_by,omitempty"`
	ReviewedAt      *time.Time `json:"reviewed_at,omitempty"`
	ReviewComment   string     `json:"review_comment,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type TagRuleUpsertRequest struct {
	Name            string   `json:"name"`
	Description     string   `json:"description,omitempty"`
	Enabled         *bool    `json:"enabled,omitempty"`
	Priority        int      `json:"priority,omitempty"`
	MatchMode       string   `json:"match_mode,omitempty"`
	Keywords        []string `json:"keywords,omitempty"`
	ExcludeKeywords []string `json:"exclude_keywords,omitempty"`
	RegexPatterns   []string `json:"regex_patterns,omitempty"`
	Platforms       []string `json:"platforms,omitempty"`
	TimeSlots       []string `json:"time_slots,omitempty"`
	RequiresCode    *bool    `json:"requires_code,omitempty"`
	MarkAsAuth      *bool    `json:"mark_as_auth,omitempty"`
	TagCode         string   `json:"tag_code"`
	TagValue        string   `json:"tag_value"`
	Score           float64  `json:"score,omitempty"`
	Confidence      float64  `json:"confidence,omitempty"`
	Source          string   `json:"source,omitempty"`
	IsPrimary       *bool    `json:"is_primary,omitempty"`
	TTLHours        int      `json:"ttl_hours,omitempty"`
}

type TagRuleListRequest struct {
	Enabled *bool  `json:"enabled,omitempty"`
	Status  string `json:"status,omitempty"`
	TagCode string `json:"tag_code,omitempty"`
}

type TagRuleReviewRequest struct {
	Comment string `json:"comment,omitempty"`
}

type TagRuleRestoreRequest struct {
	Comment string `json:"comment,omitempty"`
}

type TagRuleRollbackRequest struct {
	Comment string `json:"comment,omitempty"`
}

type TagRulePreviewRequest struct {
	Version        int                   `json:"version,omitempty"`
	Phone          string                `json:"phone,omitempty"`
	Content        string                `json:"content"`
	SentAt         time.Time             `json:"sent_at"`
	IncludeBuiltIn bool                  `json:"include_builtin,omitempty"`
	Rule           *TagRuleUpsertRequest `json:"rule,omitempty"`
}

type TagRulePreviewResult struct {
	Platform  string        `json:"platform"`
	TimeSlot  string        `json:"time_slot"`
	IsAuth    bool          `json:"is_auth"`
	Tags      []UserTag     `json:"tags"`
	Evidences []TagEvidence `json:"evidences,omitempty"`
}

type TagRulePreviewResponse struct {
	RuleID          int64                 `json:"rule_id,omitempty"`
	Version         int                   `json:"version,omitempty"`
	Status          string                `json:"status,omitempty"`
	Matched         bool                  `json:"matched"`
	IncludeBuiltIn  bool                  `json:"include_builtin"`
	Preview         TagRulePreviewResult  `json:"preview"`
	BuiltinPreview  *TagRulePreviewResult `json:"builtin_preview,omitempty"`
	CombinedPreview *TagRulePreviewResult `json:"combined_preview,omitempty"`
}

type TagRuleReplayRequest struct {
	Version        int                   `json:"version,omitempty"`
	StartAt        *time.Time            `json:"start_at,omitempty"`
	EndAt          *time.Time            `json:"end_at,omitempty"`
	Limit          int                   `json:"limit,omitempty"`
	SampleSize     int                   `json:"sample_size,omitempty"`
	IncludeBuiltIn bool                  `json:"include_builtin,omitempty"`
	Rule           *TagRuleUpsertRequest `json:"rule,omitempty"`
}

type TagRuleReplaySample struct {
	MessageID    int64     `json:"message_id"`
	UserID       int64     `json:"user_id"`
	PhoneMasked  string    `json:"phone_masked"`
	SentAt       time.Time `json:"sent_at"`
	Platform     string    `json:"platform"`
	TimeSlot     string    `json:"time_slot"`
	Excerpt      string    `json:"excerpt"`
	Tags         []UserTag `json:"tags"`
	BuiltinTags  []UserTag `json:"builtin_tags,omitempty"`
	CombinedTags []UserTag `json:"combined_tags,omitempty"`
}

type TagRuleReplayResponse struct {
	RuleID          int64                 `json:"rule_id,omitempty"`
	Version         int                   `json:"version,omitempty"`
	Status          string                `json:"status,omitempty"`
	IncludeBuiltIn  bool                  `json:"include_builtin"`
	Scanned         int                   `json:"scanned"`
	Matched         int                   `json:"matched"`
	MatchedUsers    int                   `json:"matched_users"`
	MatchRate       float64               `json:"match_rate"`
	BuiltinMatched  int                   `json:"builtin_matched,omitempty"`
	CombinedMatched int                   `json:"combined_matched,omitempty"`
	PlatformSummary map[string]int        `json:"platform_summary,omitempty"`
	TimeSlotSummary map[string]int        `json:"time_slot_summary,omitempty"`
	Samples         []TagRuleReplaySample `json:"samples"`
}

type TagRuleConflictRequest struct {
	Version         int                   `json:"version,omitempty"`
	IncludeArchived bool                  `json:"include_archived,omitempty"`
	Rule            *TagRuleUpsertRequest `json:"rule,omitempty"`
}

type TagRuleConflictItem struct {
	RuleID              int64    `json:"rule_id"`
	Name                string   `json:"name"`
	Status              string   `json:"status"`
	TagCode             string   `json:"tag_code"`
	TagValue            string   `json:"tag_value"`
	Severity            string   `json:"severity"`
	OverlapScore        float64  `json:"overlap_score"`
	Reasons             []string `json:"reasons"`
	SharedKeywords      []string `json:"shared_keywords,omitempty"`
	SharedRegexPatterns []string `json:"shared_regex_patterns,omitempty"`
	SharedPlatforms     []string `json:"shared_platforms,omitempty"`
	SharedTimeSlots     []string `json:"shared_time_slots,omitempty"`
}

type TagRuleConflictResponse struct {
	RuleID  int64                 `json:"rule_id,omitempty"`
	Version int                   `json:"version,omitempty"`
	Status  string                `json:"status,omitempty"`
	Total   int                   `json:"total"`
	Items   []TagRuleConflictItem `json:"items"`
}

type TagRuleVersion struct {
	RuleID          int64      `json:"rule_id"`
	Version         int        `json:"version"`
	Name            string     `json:"name"`
	Description     string     `json:"description,omitempty"`
	Enabled         bool       `json:"enabled"`
	Status          string     `json:"status"`
	Priority        int        `json:"priority"`
	MatchMode       string     `json:"match_mode"`
	Keywords        []string   `json:"keywords,omitempty"`
	ExcludeKeywords []string   `json:"exclude_keywords,omitempty"`
	RegexPatterns   []string   `json:"regex_patterns,omitempty"`
	Platforms       []string   `json:"platforms,omitempty"`
	TimeSlots       []string   `json:"time_slots,omitempty"`
	RequiresCode    bool       `json:"requires_code"`
	MarkAsAuth      bool       `json:"mark_as_auth"`
	TagCode         string     `json:"tag_code"`
	TagValue        string     `json:"tag_value"`
	Score           float64    `json:"score"`
	Confidence      float64    `json:"confidence"`
	Source          string     `json:"source"`
	IsPrimary       bool       `json:"is_primary"`
	TTLHours        int        `json:"ttl_hours"`
	Actor           string     `json:"actor,omitempty"`
	SubmittedBy     string     `json:"submitted_by,omitempty"`
	SubmittedAt     *time.Time `json:"submitted_at,omitempty"`
	ReviewedBy      string     `json:"reviewed_by,omitempty"`
	ReviewedAt      *time.Time `json:"reviewed_at,omitempty"`
	ReviewComment   string     `json:"review_comment,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

type TagRuleAuditLog struct {
	ID         int64     `json:"id"`
	RuleID     int64     `json:"rule_id"`
	Version    int       `json:"version"`
	Action     string    `json:"action"`
	Actor      string    `json:"actor,omitempty"`
	FromStatus string    `json:"from_status,omitempty"`
	ToStatus   string    `json:"to_status,omitempty"`
	Comment    string    `json:"comment,omitempty"`
	Payload    string    `json:"payload,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type TagRuleAuditListRequest struct {
	RuleID      int64      `json:"rule_id,omitempty"`
	Actor       string     `json:"actor,omitempty"`
	Action      string     `json:"action,omitempty"`
	CreatedFrom *time.Time `json:"created_from,omitempty"`
	CreatedTo   *time.Time `json:"created_to,omitempty"`
	Page        int        `json:"page"`
	Size        int        `json:"size"`
}

type TagRuleAuditListResponse struct {
	Total int               `json:"total"`
	Page  int               `json:"page"`
	Size  int               `json:"size"`
	Items []TagRuleAuditLog `json:"items"`
}
