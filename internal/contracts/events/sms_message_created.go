package events

import "time"

const SmsMessageCreatedRoutingKey = "sms.message.created"

type SmsMessageCreated struct {
	MessageID int64     `json:"message_id"`
	UserID    int64     `json:"user_id"`
	Phone     string    `json:"phone"`
	Content   string    `json:"content"`
	SentAt    time.Time `json:"sent_at"`
	CreatedAt time.Time `json:"created_at"`
}
