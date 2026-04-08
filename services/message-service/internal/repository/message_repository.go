package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"

	"user_persona/services/message-service/internal/domain"
)

var ErrDuplicateMessage = errors.New("duplicate message")

type MessageRepository struct {
	db *sql.DB
}

func NewMessageRepository(db *sql.DB) *MessageRepository {
	return &MessageRepository{db: db}
}

func (r *MessageRepository) ExistsByDedupKey(ctx context.Context, dedupKey string) (bool, error) {
	var count int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM sms_message WHERE dedup_key = ?`, dedupKey).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *MessageRepository) GetByDedupKey(ctx context.Context, dedupKey string) (*domain.SmsMessage, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, user_id, phone, content, sent_at, biz_type, dedup_key, created_at
FROM sms_message WHERE dedup_key = ?`, dedupKey)
	return scanMessage(row)
}

func (r *MessageRepository) Save(ctx context.Context, message *domain.SmsMessage) error {
	result, err := r.db.ExecContext(ctx, `
INSERT INTO sms_message(user_id, phone, content, sent_at, biz_type, dedup_key, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
		message.UserID, message.Phone, message.Content, message.SentAt, nullable(message.BizType), message.DedupKey, time.Now(),
	)
	if err != nil {
		var mysqlErr *mysqlDriver.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return ErrDuplicateMessage
		}
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			return ErrDuplicateMessage
		}
		return err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	message.ID = id
	message.CreatedAt = time.Now()
	return nil
}

func (r *MessageRepository) GetByID(ctx context.Context, messageID int64) (*domain.SmsMessage, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, user_id, phone, content, sent_at, biz_type, dedup_key, created_at
FROM sms_message WHERE id = ?`, messageID)
	return scanMessage(row)
}

func (r *MessageRepository) ListByPhone(ctx context.Context, phone string, limit int) ([]domain.SmsMessage, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT id, user_id, phone, content, sent_at, biz_type, dedup_key, created_at
FROM sms_message WHERE phone = ?
ORDER BY sent_at DESC LIMIT ?`, phone, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := make([]domain.SmsMessage, 0)
	for rows.Next() {
		var message domain.SmsMessage
		var bizType sql.NullString
		if err := rows.Scan(&message.ID, &message.UserID, &message.Phone, &message.Content, &message.SentAt, &bizType, &message.DedupKey, &message.CreatedAt); err != nil {
			return nil, err
		}
		if bizType.Valid {
			message.BizType = bizType.String
		}
		messages = append(messages, message)
	}

	return messages, rows.Err()
}

func (r *MessageRepository) SaveImportLog(ctx context.Context, dedupKey, phoneValue, status, errorMessage string) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO sms_message_import_log(dedup_key, phone, status, error_message, created_at)
VALUES (?, ?, ?, ?, ?)`,
		dedupKey,
		phoneValue,
		status,
		nullable(errorMessage),
		time.Now(),
	)
	return err
}

func scanMessage(row *sql.Row) (*domain.SmsMessage, error) {
	var message domain.SmsMessage
	var bizType sql.NullString
	err := row.Scan(&message.ID, &message.UserID, &message.Phone, &message.Content, &message.SentAt, &bizType, &message.DedupKey, &message.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if bizType.Valid {
		message.BizType = bizType.String
	}

	return &message, nil
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}
