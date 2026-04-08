package domain

import "time"

type SmsMessage struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Phone     string    `json:"phone"`
	Content   string    `json:"content,omitempty"`
	SentAt    time.Time `json:"sent_at"`
	BizType   string    `json:"biz_type,omitempty"`
	DedupKey  string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
}
