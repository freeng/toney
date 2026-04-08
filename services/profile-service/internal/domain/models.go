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

type Profile struct {
	UserID                int64     `json:"user_id"`
	Phone                 string    `json:"phone"`
	PhoneMasked           string    `json:"phone_masked"`
	MsgCount7D            int       `json:"msg_count_7d"`
	MsgCount30D           int       `json:"msg_count_30d"`
	MessageDays30D        int       `json:"message_days_30d"`
	MessageActivityLevel  string    `json:"message_activity_level"`
	LastMessageGapDays    int       `json:"last_message_gap_days"`
	NightMessageRatioHigh bool      `json:"night_message_ratio_high"`
	DominantTimeSlot      string    `json:"dominant_time_slot"`
	TopBizThemes          []string  `json:"top_biz_themes"`
	Intents               []string  `json:"intents"`
	JourneyStage          string    `json:"journey_stage"`
	RiskLevel             string    `json:"risk_level"`
	LastMessageAt         time.Time `json:"last_message_at"`
	UpdatedAt             time.Time `json:"updated_at"`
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

type SegmentCondition struct {
	Scope   string   `json:"scope,omitempty"`
	TagCode string   `json:"tag_code"`
	Op      string   `json:"op"`
	Value   string   `json:"value,omitempty"`
	Values  []string `json:"values,omitempty"`
}

type SegmentQueryRequest struct {
	Conditions []SegmentCondition `json:"conditions"`
	MatchType  string             `json:"match_type,omitempty"`
	Async      bool               `json:"async,omitempty"`
	Fields     []string           `json:"fields,omitempty"`
	SortBy     string             `json:"sort_by,omitempty"`
	SortOrder  string             `json:"sort_order,omitempty"`
	Page       int                `json:"page"`
	Size       int                `json:"size"`
}

type SegmentResultItem struct {
	UserID          int64          `json:"user_id"`
	PhoneMasked     string         `json:"phone_masked"`
	Profile         *Profile       `json:"profile,omitempty"`
	SelectedProfile map[string]any `json:"selected_profile,omitempty"`
}

type SegmentQueryResponse struct {
	TaskID    int64               `json:"task_id"`
	Status    string              `json:"status"`
	MatchType string              `json:"match_type,omitempty"`
	SortBy    string              `json:"sort_by,omitempty"`
	SortOrder string              `json:"sort_order,omitempty"`
	Fields    []string            `json:"fields,omitempty"`
	Total     int                 `json:"total"`
	Page      int                 `json:"page"`
	Size      int                 `json:"size"`
	Items     []SegmentResultItem `json:"items"`
}

type SegmentTaskCondition struct {
	Scope   string   `json:"scope,omitempty"`
	SeqNo   int      `json:"seq_no"`
	TagCode string   `json:"tag_code"`
	Op      string   `json:"op"`
	Value   string   `json:"value,omitempty"`
	Values  []string `json:"values,omitempty"`
}

type SegmentTaskDetail struct {
	TaskID       int64                  `json:"task_id"`
	Actor        string                 `json:"actor"`
	Status       string                 `json:"status"`
	ErrorMessage string                 `json:"error_message,omitempty"`
	MatchType    string                 `json:"match_type,omitempty"`
	RetryCount   int                    `json:"retry_count"`
	StartedAt    *time.Time             `json:"started_at,omitempty"`
	UpdatedAt    time.Time              `json:"updated_at"`
	SortBy       string                 `json:"sort_by,omitempty"`
	SortOrder    string                 `json:"sort_order,omitempty"`
	Fields       []string               `json:"fields,omitempty"`
	Total        int                    `json:"total"`
	Returned     int                    `json:"returned"`
	Page         int                    `json:"page"`
	Size         int                    `json:"size"`
	Conditions   []SegmentTaskCondition `json:"conditions"`
	Items        []SegmentResultItem    `json:"items"`
	CreatedAt    time.Time              `json:"created_at"`
	CompletedAt  *time.Time             `json:"completed_at,omitempty"`
}

type SegmentResultPage struct {
	TaskID    int64               `json:"task_id"`
	Status    string              `json:"status,omitempty"`
	MatchType string              `json:"match_type,omitempty"`
	SortBy    string              `json:"sort_by,omitempty"`
	SortOrder string              `json:"sort_order,omitempty"`
	Fields    []string            `json:"fields,omitempty"`
	Total     int                 `json:"total"`
	Page      int                 `json:"page"`
	Size      int                 `json:"size"`
	Items     []SegmentResultItem `json:"items"`
}

type SegmentTaskListRequest struct {
	Actor       string     `json:"actor,omitempty"`
	Status      string     `json:"status,omitempty"`
	CreatedFrom *time.Time `json:"created_from,omitempty"`
	CreatedTo   *time.Time `json:"created_to,omitempty"`
	SortBy      string     `json:"sort_by,omitempty"`
	SortOrder   string     `json:"sort_order,omitempty"`
	Page        int        `json:"page"`
	Size        int        `json:"size"`
}

type SegmentTaskSummary struct {
	TaskID       int64      `json:"task_id"`
	Actor        string     `json:"actor"`
	Status       string     `json:"status"`
	ErrorMessage string     `json:"error_message,omitempty"`
	MatchType    string     `json:"match_type,omitempty"`
	RetryCount   int        `json:"retry_count"`
	StartedAt    *time.Time `json:"started_at,omitempty"`
	UpdatedAt    time.Time  `json:"updated_at"`
	Total        int        `json:"total"`
	Returned     int        `json:"returned"`
	Page         int        `json:"page"`
	Size         int        `json:"size"`
	CreatedAt    time.Time  `json:"created_at"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
}

type SegmentTaskListResponse struct {
	Total int                  `json:"total"`
	Page  int                  `json:"page"`
	Size  int                  `json:"size"`
	Items []SegmentTaskSummary `json:"items"`
}

type SegmentExport struct {
	Filename string
	Content  []byte
}

type ProfileRebuildBatchRequest struct {
	UserIDs []int64 `json:"user_ids,omitempty"`
	Limit   int     `json:"limit,omitempty"`
	Async   bool    `json:"async,omitempty"`
}

type ProfileRebuildBatchFailure struct {
	UserID int64  `json:"user_id"`
	Error  string `json:"error"`
}

type ProfileRebuildBatchResponse struct {
	TaskID           int64                        `json:"task_id"`
	Status           string                       `json:"status"`
	Scope            string                       `json:"scope"`
	Requested        int                          `json:"requested"`
	Succeeded        int                          `json:"succeeded"`
	Failed           int                          `json:"failed"`
	Cancelled        int                          `json:"cancelled"`
	UserIDs          []int64                      `json:"user_ids"`
	CancelledUserIDs []int64                      `json:"cancelled_user_ids,omitempty"`
	Failures         []ProfileRebuildBatchFailure `json:"failures,omitempty"`
}

type ProfileRebuildTaskStatsRequest struct {
	Actor       string     `json:"actor,omitempty"`
	Status      string     `json:"status,omitempty"`
	Scope       string     `json:"scope,omitempty"`
	CreatedFrom *time.Time `json:"created_from,omitempty"`
	CreatedTo   *time.Time `json:"created_to,omitempty"`
}

type ProfileRebuildTaskStatsResponse struct {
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

type ProfileRebuildTaskListRequest struct {
	Actor       string     `json:"actor,omitempty"`
	Status      string     `json:"status,omitempty"`
	Scope       string     `json:"scope,omitempty"`
	CreatedFrom *time.Time `json:"created_from,omitempty"`
	CreatedTo   *time.Time `json:"created_to,omitempty"`
	Page        int        `json:"page"`
	Size        int        `json:"size"`
}

type ProfileRebuildTaskSummary struct {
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

type ProfileRebuildTaskListResponse struct {
	Total int                         `json:"total"`
	Page  int                         `json:"page"`
	Size  int                         `json:"size"`
	Items []ProfileRebuildTaskSummary `json:"items"`
}

type ProfileRebuildTaskDetail struct {
	TaskID       int64                      `json:"task_id"`
	Actor        string                     `json:"actor"`
	Scope        string                     `json:"scope"`
	Status       string                     `json:"status"`
	ErrorMessage string                     `json:"error_message,omitempty"`
	RetryCount   int                        `json:"retry_count"`
	Requested    int                        `json:"requested"`
	Succeeded    int                        `json:"succeeded"`
	Failed       int                        `json:"failed"`
	Cancelled    int                        `json:"cancelled"`
	Request      ProfileRebuildBatchRequest `json:"request"`
	UserIDs      []int64                    `json:"user_ids"`
	StartedAt    *time.Time                 `json:"started_at,omitempty"`
	UpdatedAt    time.Time                  `json:"updated_at"`
	CreatedAt    time.Time                  `json:"created_at"`
	CompletedAt  *time.Time                 `json:"completed_at,omitempty"`
}

type ProfileRebuildTaskFailureItem struct {
	UserID    int64     `json:"user_id"`
	Error     string    `json:"error"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ProfileRebuildTaskFailurePage struct {
	TaskID int64                           `json:"task_id"`
	Status string                          `json:"status,omitempty"`
	Total  int                             `json:"total"`
	Page   int                             `json:"page"`
	Size   int                             `json:"size"`
	Items  []ProfileRebuildTaskFailureItem `json:"items"`
}

type ProfileRebuildTaskItem struct {
	UserID    int64     `json:"user_id"`
	Status    string    `json:"status"`
	Error     string    `json:"error,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ProfileRebuildTaskItemPage struct {
	TaskID int64                    `json:"task_id"`
	Status string                   `json:"status,omitempty"`
	Filter string                   `json:"filter,omitempty"`
	Total  int                      `json:"total"`
	Page   int                      `json:"page"`
	Size   int                      `json:"size"`
	Items  []ProfileRebuildTaskItem `json:"items"`
}

type ProfileRebuildExport struct {
	Filename string
	Content  []byte
}
