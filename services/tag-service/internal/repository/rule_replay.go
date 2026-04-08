package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"user_persona/internal/contracts/events"
)

func (r *Repository) ListMessageEventsForRuleReplay(ctx context.Context, startAt, endAt *time.Time, limit int) ([]events.SmsMessageCreated, error) {
	filters := make([]string, 0, 2)
	args := make([]any, 0, 3)
	if startAt != nil {
		filters = append(filters, "sent_at >= ?")
		args = append(args, *startAt)
	}
	if endAt != nil {
		filters = append(filters, "sent_at <= ?")
		args = append(args, *endAt)
	}

	whereSQL := ""
	if len(filters) > 0 {
		whereSQL = " WHERE " + strings.Join(filters, " AND ")
	}

	args = append(args, limit)
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT message_id, user_id, phone, content, sent_at, created_at
FROM %s`+whereSQL+`
ORDER BY sent_at DESC, message_id DESC
LIMIT ?`, tagServiceMessageEventTable), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]events.SmsMessageCreated, 0)
	for rows.Next() {
		var item events.SmsMessageCreated
		if err := rows.Scan(&item.MessageID, &item.UserID, &item.Phone, &item.Content, &item.SentAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
