package events

import "time"

const UserTagChangedRoutingKey = "tag.user.changed"

type UserTagChanged struct {
	UserID    int64     `json:"user_id"`
	MessageID int64     `json:"message_id"`
	Reason    string    `json:"reason"`
	ChangedAt time.Time `json:"changed_at"`
}
