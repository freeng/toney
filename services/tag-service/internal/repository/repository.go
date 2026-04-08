package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"

	"user_persona/internal/contracts/events"
	"user_persona/internal/platform/hashing"
	"user_persona/services/tag-service/internal/domain"
)

type Repository struct {
	db *sql.DB
}

const (
	tagServiceUserTagTable         = "tag_service_user_tag"
	tagServiceTagEvidenceTable     = "tag_service_tag_evidence"
	tagServiceUserMessageStatTable = "tag_service_user_message_daily_stat"
	tagServiceMessageEventTable    = "tag_service_message_event"
	tagServiceTagRuleTable         = "tag_service_tag_rule"
	tagServiceTagRuleVersionTable  = "tag_service_tag_rule_version"
	tagServiceTagRuleAuditTable    = "tag_service_tag_rule_audit_log"
	tagRebuildTaskTable            = "tag_rebuild_task"
	tagRebuildTaskItemTable        = "tag_rebuild_task_item"
)

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) ProcessMessage(ctx context.Context, event events.SmsMessageCreated, result domain.RuleResult) (bool, error) {
	return r.applyMessage(ctx, event, result, true)
}

func (r *Repository) ReplayMessage(ctx context.Context, event events.SmsMessageCreated, result domain.RuleResult) error {
	_, err := r.applyMessage(ctx, event, result, false)
	return err
}

func (r *Repository) applyMessage(ctx context.Context, event events.SmsMessageCreated, result domain.RuleResult, storeMessage bool) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	if storeMessage {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
INSERT INTO %s(message_id, user_id, phone, content, platform, content_hash, sent_at, is_auth, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, tagServiceMessageEventTable),
			event.MessageID,
			event.UserID,
			event.Phone,
			event.Content,
			result.Platform,
			hashing.SHA256(event.Content),
			event.SentAt,
			boolToInt(result.IsAuth),
			time.Now(),
		); err != nil {
			if isDuplicate(err) {
				return true, nil
			}
			return false, err
		}
	}

	if err := r.upsertDailyStats(ctx, tx, event.UserID, event.SentAt, result.TimeSlot, result.IsAuth); err != nil {
		return false, err
	}

	for _, evidence := range result.Evidences {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
INSERT INTO %s(user_id, tag_code, message_id, evidence_excerpt, evidence_hash, evidence_time, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE evidence_time = VALUES(evidence_time), evidence_excerpt = VALUES(evidence_excerpt)`, tagServiceTagEvidenceTable),
			evidence.UserID,
			evidence.TagCode,
			evidence.MessageID,
			evidence.EvidenceExcerpt,
			evidence.EvidenceHash,
			evidence.EvidenceTime,
			time.Now(),
		); err != nil {
			return false, err
		}
	}

	for _, tag := range result.Tags {
		if isSingleValueTag(tag.TagCode) {
			if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE user_id = ? AND tag_code = ? AND tag_value <> ?`, tagServiceUserTagTable), tag.UserID, tag.TagCode, tag.TagValue); err != nil {
				return false, err
			}
		}
		if err := upsertTagTx(ctx, tx, tag); err != nil {
			return false, err
		}
	}

	return false, tx.Commit()
}

func (r *Repository) ListActiveTags(ctx context.Context, userID int64) ([]domain.UserTag, error) {
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT user_id, tag_code, tag_value, score, confidence, source, is_primary, updated_at, expires_at
FROM %s
WHERE user_id = ? AND (expires_at IS NULL OR expires_at > ?)
ORDER BY updated_at DESC`, tagServiceUserTagTable), userID, time.Now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tags []domain.UserTag
	for rows.Next() {
		var tag domain.UserTag
		var isPrimary int
		if err := rows.Scan(&tag.UserID, &tag.TagCode, &tag.TagValue, &tag.Score, &tag.Confidence, &tag.Source, &isPrimary, &tag.UpdatedAt, &tag.ExpiresAt); err != nil {
			return nil, err
		}
		tag.IsPrimary = isPrimary == 1
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

func (r *Repository) CleanupExpiredTags(ctx context.Context, limit int) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT DISTINCT user_id FROM %s
WHERE expires_at IS NOT NULL AND expires_at <= ?
LIMIT ?`, tagServiceUserTagTable), time.Now(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var userIDs []int64
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			return nil, err
		}
		userIDs = append(userIDs, userID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(userIDs) == 0 {
		return nil, nil
	}

	_, err = r.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE expires_at IS NOT NULL AND expires_at <= ?`, tagServiceUserTagTable), time.Now())
	return userIDs, err
}

func (r *Repository) LoadStats(ctx context.Context, userID int64) (*domain.MessageDailyStats, error) {
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT stat_date, message_count, morning_count, afternoon_count, evening_count, night_count, auth_message_count, last_message_at
FROM %s
WHERE user_id = ? AND stat_date >= ?
ORDER BY stat_date DESC`, tagServiceUserMessageStatTable), userID, time.Now().AddDate(0, 0, -30).Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stats := &domain.MessageDailyStats{DominantSlot: "morning"}
	slotCounter := map[string]int{"morning": 0, "afternoon": 0, "evening": 0, "night": 0}
	var found bool
	var latestMessage time.Time

	for rows.Next() {
		found = true
		var statDate time.Time
		var messageCount, morningCount, afternoonCount, eveningCount, nightCount, authCount int
		var lastMessageAt time.Time
		if err := rows.Scan(&statDate, &messageCount, &morningCount, &afternoonCount, &eveningCount, &nightCount, &authCount, &lastMessageAt); err != nil {
			return nil, err
		}

		daysAgo := int(time.Since(statDate).Hours() / 24)
		if daysAgo <= 7 {
			stats.MsgCount7D += messageCount
		}
		stats.MsgCount30D += messageCount
		stats.MessageDays30D++
		stats.NightMessageCount30D += nightCount
		slotCounter["morning"] += morningCount
		slotCounter["afternoon"] += afternoonCount
		slotCounter["evening"] += eveningCount
		slotCounter["night"] += nightCount
		if statDate.After(time.Now().Add(-72 * time.Hour)) {
			stats.RecentAuthCount += authCount
		}
		if lastMessageAt.After(latestMessage) {
			latestMessage = lastMessageAt
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	stats.RecentAuthPlatformCount, err = r.loadRecentAuthPlatformCount(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !found {
		return r.loadHistoricalStatsFallback(ctx, userID)
	}

	stats.LastMessageAt = latestMessage
	stats.DominantSlot = dominantSlot(slotCounter)
	return stats, nil
}

func (r *Repository) loadHistoricalStatsFallback(ctx context.Context, userID int64) (*domain.MessageDailyStats, error) {
	row := r.db.QueryRowContext(ctx, fmt.Sprintf(`
SELECT
    COALESCE(SUM(morning_count), 0),
    COALESCE(SUM(afternoon_count), 0),
    COALESCE(SUM(evening_count), 0),
    COALESCE(SUM(night_count), 0),
    MAX(last_message_at)
FROM %s
WHERE user_id = ?`, tagServiceUserMessageStatTable), userID)

	var morningCount, afternoonCount, eveningCount, nightCount int
	var latestMessage sql.NullTime
	if err := row.Scan(&morningCount, &afternoonCount, &eveningCount, &nightCount, &latestMessage); err != nil {
		return nil, err
	}
	if !latestMessage.Valid {
		return nil, nil
	}

	recentAuthPlatformCount, err := r.loadRecentAuthPlatformCount(ctx, userID)
	if err != nil {
		return nil, err
	}

	return &domain.MessageDailyStats{
		DominantSlot: dominantSlot(map[string]int{
			"morning":   morningCount,
			"afternoon": afternoonCount,
			"evening":   eveningCount,
			"night":     nightCount,
		}),
		LastMessageAt:           latestMessage.Time,
		RecentAuthPlatformCount: recentAuthPlatformCount,
	}, nil
}

func (r *Repository) loadRecentAuthPlatformCount(ctx context.Context, userID int64) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, fmt.Sprintf(`
SELECT COUNT(DISTINCT platform)
FROM %s
WHERE user_id = ? AND is_auth = 1 AND sent_at >= ?`, tagServiceMessageEventTable), userID, time.Now().Add(-72*time.Hour)).Scan(&count)
	return count, err
}

func (r *Repository) ReplaceSingleTag(ctx context.Context, tag domain.UserTag) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE user_id = ? AND tag_code = ? AND tag_value <> ?`, tagServiceUserTagTable), tag.UserID, tag.TagCode, tag.TagValue); err != nil {
		return err
	}
	if err := upsertTagTx(ctx, tx, tag); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *Repository) DeleteTagCode(ctx context.Context, userID int64, tagCode string) error {
	_, err := r.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE user_id = ? AND tag_code = ?`, tagServiceUserTagTable), userID, tagCode)
	return err
}

func (r *Repository) GetLatestPhone(ctx context.Context, userID int64) (string, error) {
	var phoneValue string
	err := r.db.QueryRowContext(ctx, fmt.Sprintf(`
SELECT phone FROM %s
WHERE user_id = ?
ORDER BY sent_at DESC
LIMIT 1`, tagServiceMessageEventTable), userID).Scan(&phoneValue)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return phoneValue, err
}

func (r *Repository) GetTagState(ctx context.Context, userID int64) (*domain.TagState, error) {
	tags, err := r.ListActiveTags(ctx, userID)
	if err != nil {
		return nil, err
	}
	stats, err := r.LoadStats(ctx, userID)
	if err != nil {
		return nil, err
	}
	phoneValue, err := r.GetLatestPhone(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(tags) == 0 && stats == nil && phoneValue == "" {
		return nil, nil
	}

	return &domain.TagState{
		UserID: userID,
		Phone:  phoneValue,
		Stats:  stats,
		Tags:   tags,
	}, nil
}

func (r *Repository) QueryUserIDs(ctx context.Context, request domain.TagUserQueryRequest) ([]int64, int, error) {
	whereSQL, args, err := buildTagQueryWhere(request.Conditions, request.MatchType, time.Now())
	if err != nil {
		return nil, 0, err
	}

	countQuery := fmt.Sprintf(`SELECT COUNT(1) FROM (SELECT DISTINCT user_id FROM %s) uu WHERE 1 = 1`, tagServiceUserTagTable) + whereSQL
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	queryArgs := append(append([]any{}, args...), request.Limit)
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT uu.user_id
FROM (SELECT DISTINCT user_id FROM %s) uu
WHERE 1 = 1`+whereSQL+`
ORDER BY uu.user_id ASC
LIMIT ?`, tagServiceUserTagTable), queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	userIDs := make([]int64, 0)
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			return nil, 0, err
		}
		userIDs = append(userIDs, userID)
	}

	return userIDs, total, rows.Err()
}

func (r *Repository) ListRecentActiveUserIDs(ctx context.Context, limit int) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT user_id
FROM %s
GROUP BY user_id
ORDER BY MAX(sent_at) DESC, user_id ASC
LIMIT ?`, tagServiceMessageEventTable), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	userIDs := make([]int64, 0)
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			return nil, err
		}
		userIDs = append(userIDs, userID)
	}

	return userIDs, rows.Err()
}

func (r *Repository) ListMessageEventsByUserID(ctx context.Context, userID int64) ([]events.SmsMessageCreated, error) {
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT message_id, user_id, phone, content, sent_at, created_at
FROM %s
WHERE user_id = ?
ORDER BY sent_at ASC, message_id ASC`, tagServiceMessageEventTable), userID)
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

func (r *Repository) ResetUserDerivedState(ctx context.Context, userID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE user_id = ?`, tagServiceUserTagTable), userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE user_id = ?`, tagServiceTagEvidenceTable), userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE user_id = ?`, tagServiceUserMessageStatTable), userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) CreateTagRebuildTask(ctx context.Context, actor, scope string, request domain.TagRebuildBatchRequest, userIDs []int64, status string) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	requestPayload, err := json.Marshal(request)
	if err != nil {
		return 0, err
	}
	userIDsPayload, err := json.Marshal(userIDs)
	if err != nil {
		return 0, err
	}

	now := time.Now()
	status = normalizeTagRebuildTaskStatus(status)
	result, err := tx.ExecContext(ctx, fmt.Sprintf(`
INSERT INTO %s(actor, scope, status, error_message, retry_count, request_json, user_ids_json, requested_count, succeeded_count, failed_count, started_at, created_at, completed_at, updated_at)
VALUES (?, ?, ?, NULL, ?, ?, ?, ?, 0, 0, ?, ?, NULL, ?)`, tagRebuildTaskTable),
		trimToLength(strings.TrimSpace(actor), 64),
		normalizeTagRebuildScope(scope),
		status,
		initialRetryCountForStatus(status),
		requestPayload,
		userIDsPayload,
		len(userIDs),
		nullableTimeForStatus(status, now),
		now,
		now,
	)
	if err != nil {
		return 0, err
	}

	taskID, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	return taskID, tx.Commit()
}

func (r *Repository) CompleteTagRebuildTask(ctx context.Context, taskID int64, response domain.TagRebuildBatchResponse) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := time.Now()
	status := normalizeTagRebuildTaskStatus(response.Status)
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET status = ?, error_message = NULL, requested_count = ?, succeeded_count = ?, failed_count = ?, cancelled_count = ?, completed_at = ?, updated_at = ?
WHERE id = ?`, tagRebuildTaskTable),
		status,
		response.Requested,
		response.Succeeded,
		response.Failed,
		response.Cancelled,
		now,
		now,
		taskID,
	); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE task_id = ?`, tagRebuildTaskItemTable), taskID); err != nil {
		return err
	}

	failuresByUserID := make(map[int64]string, len(response.Failures))
	for _, failure := range response.Failures {
		failuresByUserID[failure.UserID] = trimToLength(strings.TrimSpace(failure.Error), 255)
	}
	cancelledByUserID := make(map[int64]struct{}, len(response.CancelledUserIDs))
	for _, userID := range response.CancelledUserIDs {
		cancelledByUserID[userID] = struct{}{}
	}

	for index, userID := range response.UserIDs {
		itemStatus := "success"
		var errorMessage any
		if _, ok := cancelledByUserID[userID]; ok {
			itemStatus = "cancelled"
			errorMessage = "task cancelled before execution"
		} else if failure, ok := failuresByUserID[userID]; ok {
			itemStatus = "failed"
			errorMessage = failure
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
INSERT INTO %s(task_id, row_no, user_id, status, error_message, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`, tagRebuildTaskItemTable),
			taskID,
			index+1,
			userID,
			itemStatus,
			errorMessage,
			now,
			now,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *Repository) FailTagRebuildTask(ctx context.Context, taskID int64, message string) error {
	_, err := r.db.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET status = 'failed', error_message = ?, completed_at = ?, updated_at = ?
WHERE id = ?`, tagRebuildTaskTable),
		trimToLength(strings.TrimSpace(message), 255),
		time.Now(),
		time.Now(),
		taskID,
	)
	return err
}

func (r *Repository) MarkTagRebuildTaskCancelled(ctx context.Context, taskID int64, fromStatus, actor string) (bool, error) {
	now := time.Now()
	message := trimToLength(fmt.Sprintf("cancelled by %s", strings.TrimSpace(actor)), 255)
	result, err := r.db.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET status = 'cancelled', error_message = ?, updated_at = ?
WHERE id = ? AND status = ?`, tagRebuildTaskTable),
		message,
		now,
		taskID,
		fromStatus,
	)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) UpdateTagRebuildTaskStatus(ctx context.Context, taskID int64, fromStatus, toStatus string) (bool, error) {
	now := time.Now()
	startedAt := nullableTimeForStatus(toStatus, now)
	result, err := r.db.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET status = ?, error_message = NULL,
    retry_count = CASE WHEN ? = 'running' THEN retry_count + 1 ELSE retry_count END,
    started_at = CASE WHEN ? = 'running' THEN ? WHEN ? = 'pending' THEN NULL ELSE started_at END,
    completed_at = CASE WHEN ? IN ('pending', 'running') THEN NULL ELSE completed_at END,
    updated_at = ?
WHERE id = ? AND status = ?`, tagRebuildTaskTable),
		toStatus,
		toStatus,
		toStatus,
		startedAt,
		toStatus,
		toStatus,
		now,
		taskID,
		fromStatus,
	)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) ListTagRebuildTaskIDsByStatus(ctx context.Context, status string, limit int) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT id
FROM %s
WHERE status = ?
ORDER BY updated_at ASC, id ASC
LIMIT ?`, tagRebuildTaskTable), normalizeTagRebuildTaskStatus(status), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *Repository) RecoverStaleTagRebuildTasks(ctx context.Context, timeout time.Duration, maxRetries, limit int) (int, int, error) {
	if limit <= 0 {
		return 0, 0, nil
	}

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT id, retry_count
FROM %s
WHERE status = 'running' AND started_at IS NOT NULL AND started_at <= ?
ORDER BY started_at ASC, id ASC
LIMIT ?`, tagRebuildTaskTable), time.Now().Add(-timeout), limit)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	type staleTask struct {
		id         int64
		retryCount int
	}
	tasks := make([]staleTask, 0)
	for rows.Next() {
		var task staleTask
		if err := rows.Scan(&task.id, &task.retryCount); err != nil {
			return 0, 0, err
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}

	requeued := 0
	failed := 0
	for _, task := range tasks {
		if task.retryCount >= maxRetries {
			if err := r.FailTagRebuildTask(ctx, task.id, fmt.Sprintf("tag rebuild task timed out after %d attempts", task.retryCount)); err != nil {
				return requeued, failed, err
			}
			failed++
			continue
		}
		result, err := r.db.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET status = 'pending', error_message = ?, started_at = NULL, updated_at = ?
WHERE id = ? AND status = 'running'`, tagRebuildTaskTable),
			fmt.Sprintf("recovered after timeout on attempt %d", task.retryCount),
			time.Now(),
			task.id,
		)
		if err != nil {
			return requeued, failed, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return requeued, failed, err
		}
		if affected > 0 {
			requeued++
		}
	}

	return requeued, failed, nil
}

func (r *Repository) GetTagRebuildTaskExecution(ctx context.Context, taskID int64) (domain.TagRebuildBatchRequest, []int64, string, error) {
	row := r.db.QueryRowContext(ctx, fmt.Sprintf(`
SELECT scope, request_json, user_ids_json
FROM %s
WHERE id = ?`, tagRebuildTaskTable), taskID)

	var scope string
	var requestPayload []byte
	var userIDsPayload []byte
	if err := row.Scan(&scope, &requestPayload, &userIDsPayload); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.TagRebuildBatchRequest{}, nil, "", nil
		}
		return domain.TagRebuildBatchRequest{}, nil, "", err
	}

	request, err := parseTagRebuildBatchRequest(requestPayload)
	if err != nil {
		return domain.TagRebuildBatchRequest{}, nil, "", err
	}
	userIDs, err := parseInt64Slice(userIDsPayload)
	if err != nil {
		return domain.TagRebuildBatchRequest{}, nil, "", err
	}
	return request, userIDs, normalizeTagRebuildScope(scope), nil
}

func (r *Repository) GetTagRebuildTaskStatus(ctx context.Context, taskID int64) (string, error) {
	return r.getTagRebuildTaskStatus(ctx, taskID)
}

func (r *Repository) GetTagRebuildTask(ctx context.Context, taskID int64) (*domain.TagRebuildTaskDetail, error) {
	row := r.db.QueryRowContext(ctx, fmt.Sprintf(`
SELECT id, actor, scope, status, error_message, retry_count, requested_count, succeeded_count, failed_count, cancelled_count, started_at, created_at, completed_at, updated_at, request_json, user_ids_json
FROM %s
WHERE id = ?`, tagRebuildTaskTable), taskID)

	detail := &domain.TagRebuildTaskDetail{}
	var startedAt sql.NullTime
	var completedAt sql.NullTime
	var errorMessage sql.NullString
	var requestPayload []byte
	var userIDsPayload []byte
	if err := row.Scan(
		&detail.TaskID,
		&detail.Actor,
		&detail.Scope,
		&detail.Status,
		&errorMessage,
		&detail.RetryCount,
		&detail.Requested,
		&detail.Succeeded,
		&detail.Failed,
		&detail.Cancelled,
		&startedAt,
		&detail.CreatedAt,
		&completedAt,
		&detail.UpdatedAt,
		&requestPayload,
		&userIDsPayload,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	if errorMessage.Valid {
		detail.ErrorMessage = errorMessage.String
	}
	if startedAt.Valid {
		detail.StartedAt = &startedAt.Time
	}
	if completedAt.Valid {
		detail.CompletedAt = &completedAt.Time
	}

	request, err := parseTagRebuildBatchRequest(requestPayload)
	if err != nil {
		return nil, err
	}
	userIDs, err := parseInt64Slice(userIDsPayload)
	if err != nil {
		return nil, err
	}
	detail.Request = request
	detail.UserIDs = userIDs
	return detail, nil
}

func (r *Repository) ListTagRebuildTasks(ctx context.Context, request domain.TagRebuildTaskListRequest) (*domain.TagRebuildTaskListResponse, error) {
	filters := make([]string, 0, 5)
	args := make([]any, 0, 6)
	if request.Actor != "" {
		filters = append(filters, "actor = ?")
		args = append(args, request.Actor)
	}
	if request.Status != "" {
		filters = append(filters, "status = ?")
		args = append(args, request.Status)
	}
	if request.Scope != "" {
		filters = append(filters, "scope = ?")
		args = append(args, request.Scope)
	}
	if request.CreatedFrom != nil {
		filters = append(filters, "created_at >= ?")
		args = append(args, *request.CreatedFrom)
	}
	if request.CreatedTo != nil {
		filters = append(filters, "created_at <= ?")
		args = append(args, *request.CreatedTo)
	}

	whereSQL := ""
	if len(filters) > 0 {
		whereSQL = " WHERE " + strings.Join(filters, " AND ")
	}

	var total int
	if err := r.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT COUNT(1) FROM %s`, tagRebuildTaskTable)+whereSQL, args...).Scan(&total); err != nil {
		return nil, err
	}

	queryArgs := append(append([]any{}, args...), request.Size, (request.Page-1)*request.Size)
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT id, actor, scope, status, error_message, retry_count, requested_count, succeeded_count, failed_count, cancelled_count, started_at, created_at, completed_at, updated_at
FROM %s`+whereSQL+`
ORDER BY created_at DESC, id DESC
LIMIT ? OFFSET ?`, tagRebuildTaskTable), queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.TagRebuildTaskSummary, 0)
	for rows.Next() {
		var item domain.TagRebuildTaskSummary
		var startedAt sql.NullTime
		var completedAt sql.NullTime
		var errorMessage sql.NullString
		if err := rows.Scan(
			&item.TaskID,
			&item.Actor,
			&item.Scope,
			&item.Status,
			&errorMessage,
			&item.RetryCount,
			&item.Requested,
			&item.Succeeded,
			&item.Failed,
			&item.Cancelled,
			&startedAt,
			&item.CreatedAt,
			&completedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if errorMessage.Valid {
			item.ErrorMessage = errorMessage.String
		}
		if startedAt.Valid {
			item.StartedAt = &startedAt.Time
		}
		if completedAt.Valid {
			item.CompletedAt = &completedAt.Time
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &domain.TagRebuildTaskListResponse{
		Total: total,
		Page:  request.Page,
		Size:  request.Size,
		Items: items,
	}, nil
}

func (r *Repository) GetTagRebuildTaskStats(ctx context.Context, request domain.TagRebuildTaskStatsRequest) (*domain.TagRebuildTaskStatsResponse, error) {
	filters := make([]string, 0, 5)
	args := make([]any, 0, 6)
	if request.Actor != "" {
		filters = append(filters, "actor = ?")
		args = append(args, request.Actor)
	}
	if request.Status != "" {
		filters = append(filters, "status = ?")
		args = append(args, request.Status)
	}
	if request.Scope != "" {
		filters = append(filters, "scope = ?")
		args = append(args, request.Scope)
	}
	if request.CreatedFrom != nil {
		filters = append(filters, "created_at >= ?")
		args = append(args, *request.CreatedFrom)
	}
	if request.CreatedTo != nil {
		filters = append(filters, "created_at <= ?")
		args = append(args, *request.CreatedTo)
	}

	whereSQL := ""
	if len(filters) > 0 {
		whereSQL = " WHERE " + strings.Join(filters, " AND ")
	}

	response := &domain.TagRebuildTaskStatsResponse{}
	err := r.db.QueryRowContext(ctx, fmt.Sprintf(`
SELECT
    COUNT(1) AS total_tasks,
    COALESCE(SUM(CASE WHEN status = 'pending' THEN 1 ELSE 0 END), 0) AS pending_tasks,
    COALESCE(SUM(CASE WHEN status = 'running' THEN 1 ELSE 0 END), 0) AS running_tasks,
    COALESCE(SUM(CASE WHEN status = 'completed' THEN 1 ELSE 0 END), 0) AS completed_tasks,
    COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0) AS failed_tasks,
    COALESCE(SUM(CASE WHEN status = 'cancelled' THEN 1 ELSE 0 END), 0) AS cancelled_tasks,
    COALESCE(SUM(requested_count), 0) AS total_requested,
    COALESCE(SUM(succeeded_count), 0) AS total_succeeded,
    COALESCE(SUM(failed_count), 0) AS total_failed,
    COALESCE(SUM(cancelled_count), 0) AS total_cancelled
FROM %s`, tagRebuildTaskTable)+whereSQL, args...).Scan(
		&response.TotalTasks,
		&response.PendingTasks,
		&response.RunningTasks,
		&response.CompletedTasks,
		&response.FailedTasks,
		&response.CancelledTasks,
		&response.TotalRequested,
		&response.TotalSucceeded,
		&response.TotalFailed,
		&response.TotalCancelled,
	)
	if err != nil {
		return nil, err
	}
	if response.TotalRequested > 0 {
		response.SuccessRate = float64(response.TotalSucceeded) / float64(response.TotalRequested)
	}
	return response, nil
}

func (r *Repository) GetTagRebuildTaskFailuresPage(ctx context.Context, taskID int64, page, size int) (*domain.TagRebuildTaskFailurePage, error) {
	var status string
	if err := r.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT status FROM %s WHERE id = ?`, tagRebuildTaskTable), taskID).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	var total int
	if err := r.db.QueryRowContext(ctx, fmt.Sprintf(`
SELECT COUNT(1)
FROM %s
WHERE task_id = ? AND status = 'failed'`, tagRebuildTaskItemTable), taskID).Scan(&total); err != nil {
		return nil, err
	}

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT user_id, error_message, updated_at
FROM %s
WHERE task_id = ? AND status = 'failed'
ORDER BY row_no ASC
LIMIT ? OFFSET ?`, tagRebuildTaskItemTable), taskID, size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.TagRebuildTaskFailureItem, 0)
	for rows.Next() {
		var item domain.TagRebuildTaskFailureItem
		var errorMessage sql.NullString
		if err := rows.Scan(&item.UserID, &errorMessage, &item.UpdatedAt); err != nil {
			return nil, err
		}
		if errorMessage.Valid {
			item.Error = errorMessage.String
		}
		items = append(items, item)
	}

	return &domain.TagRebuildTaskFailurePage{
		TaskID: taskID,
		Status: status,
		Total:  total,
		Page:   page,
		Size:   size,
		Items:  items,
	}, rows.Err()
}

func (r *Repository) GetTagRebuildTaskItemsPage(ctx context.Context, taskID int64, page, size int, statusFilter string) (*domain.TagRebuildTaskItemPage, error) {
	taskStatus, err := r.getTagRebuildTaskStatus(ctx, taskID)
	if err != nil || taskStatus == "" {
		if err != nil {
			return nil, err
		}
		return nil, nil
	}

	whereSQL, args := buildTagRebuildTaskItemFilter(taskID, statusFilter)
	var total int
	if err := r.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT COUNT(1) FROM %s`, tagRebuildTaskItemTable)+whereSQL, args...).Scan(&total); err != nil {
		return nil, err
	}

	queryArgs := append(append([]any{}, args...), size, (page-1)*size)
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT user_id, status, error_message, updated_at
FROM %s`+whereSQL+`
ORDER BY row_no ASC
LIMIT ? OFFSET ?`, tagRebuildTaskItemTable), queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.TagRebuildTaskItem, 0)
	for rows.Next() {
		var item domain.TagRebuildTaskItem
		var errorMessage sql.NullString
		if err := rows.Scan(&item.UserID, &item.Status, &errorMessage, &item.UpdatedAt); err != nil {
			return nil, err
		}
		if errorMessage.Valid {
			item.Error = errorMessage.String
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &domain.TagRebuildTaskItemPage{
		TaskID: taskID,
		Status: taskStatus,
		Filter: normalizeTagRebuildItemStatus(statusFilter),
		Total:  total,
		Page:   page,
		Size:   size,
		Items:  items,
	}, nil
}

func (r *Repository) ListTagRebuildTaskItems(ctx context.Context, taskID int64, statusFilter string) ([]domain.TagRebuildTaskItem, error) {
	whereSQL, args := buildTagRebuildTaskItemFilter(taskID, statusFilter)

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT user_id, status, error_message, updated_at
FROM %s`+whereSQL+`
ORDER BY row_no ASC`, tagRebuildTaskItemTable), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.TagRebuildTaskItem, 0)
	for rows.Next() {
		var item domain.TagRebuildTaskItem
		var errorMessage sql.NullString
		if err := rows.Scan(&item.UserID, &item.Status, &errorMessage, &item.UpdatedAt); err != nil {
			return nil, err
		}
		if errorMessage.Valid {
			item.Error = errorMessage.String
		}
		items = append(items, item)
	}

	return items, rows.Err()
}

func (r *Repository) upsertDailyStats(ctx context.Context, tx *sql.Tx, userID int64, sentAt time.Time, slot string, isAuth bool) error {
	morningCount, afternoonCount, eveningCount, nightCount := slotFlags(slot)
	_, err := tx.ExecContext(ctx, fmt.Sprintf(`
INSERT INTO %s(
	user_id, stat_date, message_count, morning_count, afternoon_count, evening_count, night_count, auth_message_count, last_message_at, created_at, updated_at
)
VALUES (?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
	message_count = message_count + 1,
	morning_count = morning_count + VALUES(morning_count),
	afternoon_count = afternoon_count + VALUES(afternoon_count),
	evening_count = evening_count + VALUES(evening_count),
	night_count = night_count + VALUES(night_count),
	auth_message_count = auth_message_count + VALUES(auth_message_count),
	last_message_at = GREATEST(last_message_at, VALUES(last_message_at)),
	updated_at = VALUES(updated_at)
`, tagServiceUserMessageStatTable),
		userID,
		sentAt.Format("2006-01-02"),
		morningCount,
		afternoonCount,
		eveningCount,
		nightCount,
		boolToInt(isAuth),
		sentAt,
		time.Now(),
		time.Now(),
	)
	return err
}

func upsertTagTx(ctx context.Context, tx *sql.Tx, tag domain.UserTag) error {
	_, err := tx.ExecContext(ctx, fmt.Sprintf(`
INSERT INTO %s(user_id, tag_code, tag_value, score, confidence, source, version, is_primary, expires_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?, ?)
ON DUPLICATE KEY UPDATE
	score = VALUES(score),
	confidence = VALUES(confidence),
	source = VALUES(source),
	is_primary = VALUES(is_primary),
	expires_at = VALUES(expires_at),
	updated_at = VALUES(updated_at),
	version = version + 1
`, tagServiceUserTagTable), tag.UserID, tag.TagCode, tag.TagValue, tag.Score, tag.Confidence, tag.Source, boolToInt(tag.IsPrimary), tag.ExpiresAt, tag.UpdatedAt)
	return err
}

func isSingleValueTag(tagCode string) bool {
	switch tagCode {
	case "message_activity_level",
		"msg_count_7d",
		"msg_count_30d",
		"message_days_30d",
		"last_message_gap_days",
		"dominant_time_slot",
		"night_message_ratio_high",
		"journey_stage",
		"risk_high_verification_code_rate",
		"risk_multi_platform_code",
		"risk_abnormal_night",
		"risk_sensitive_keywords",
		"intent_login",
		"intent_register",
		"intent_payment",
		"intent_refund",
		"intent_delivery",
		"intent_membership_renew":
		return true
	default:
		return false
	}
}

func slotFlags(slot string) (int, int, int, int) {
	switch slot {
	case "morning":
		return 1, 0, 0, 0
	case "afternoon":
		return 0, 1, 0, 0
	case "evening":
		return 0, 0, 1, 0
	default:
		return 0, 0, 0, 1
	}
}

func dominantSlot(counter map[string]int) string {
	type slot struct {
		name  string
		count int
	}
	slots := []slot{
		{name: "morning", count: counter["morning"]},
		{name: "afternoon", count: counter["afternoon"]},
		{name: "evening", count: counter["evening"]},
		{name: "night", count: counter["night"]},
	}
	best := slots[0]
	for _, candidate := range slots[1:] {
		if candidate.count > best.count {
			best = candidate
		}
	}
	return best.name
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func isDuplicate(err error) bool {
	var mysqlErr *mysqlDriver.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

func trimToLength(value string, max int) string {
	if max <= 0 || len(value) <= max {
		return value
	}
	return value[:max]
}

func parseTagRebuildBatchRequest(payload []byte) (domain.TagRebuildBatchRequest, error) {
	if len(payload) == 0 {
		return domain.TagRebuildBatchRequest{}, nil
	}

	var request domain.TagRebuildBatchRequest
	if err := json.Unmarshal(payload, &request); err != nil {
		return domain.TagRebuildBatchRequest{}, err
	}
	return request, nil
}

func parseInt64Slice(payload []byte) ([]int64, error) {
	if len(payload) == 0 {
		return nil, nil
	}

	var values []int64
	if err := json.Unmarshal(payload, &values); err != nil {
		return nil, err
	}
	return values, nil
}

func initialRetryCountForStatus(status string) int {
	if strings.EqualFold(strings.TrimSpace(status), "running") {
		return 1
	}
	return 0
}

func nullableTimeForStatus(status string, now time.Time) any {
	if strings.EqualFold(strings.TrimSpace(status), "running") {
		return now
	}
	return nil
}

func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func normalizeTagRebuildScope(scope string) string {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "recent_active_users":
		return "recent_active_users"
	default:
		return "explicit_user_ids"
	}
}

func normalizeTagRebuildTaskStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "pending":
		return "pending"
	case "running":
		return "running"
	case "failed":
		return "failed"
	case "cancelled":
		return "cancelled"
	default:
		return "completed"
	}
}

func normalizeTagRebuildItemStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "success":
		return "success"
	case "failed":
		return "failed"
	case "cancelled":
		return "cancelled"
	default:
		return ""
	}
}

func (r *Repository) getTagRebuildTaskStatus(ctx context.Context, taskID int64) (string, error) {
	var status string
	if err := r.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT status FROM %s WHERE id = ?`, tagRebuildTaskTable), taskID).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return status, nil
}

func buildTagRebuildTaskItemFilter(taskID int64, statusFilter string) (string, []any) {
	filter := normalizeTagRebuildItemStatus(statusFilter)
	whereSQL := " WHERE task_id = ?"
	args := []any{taskID}
	if filter != "" {
		whereSQL += " AND status = ?"
		args = append(args, filter)
	}
	return whereSQL, args
}

func buildTagQueryWhere(conditions []domain.TagSegmentCondition, matchType string, now time.Time) (string, []any, error) {
	clauses := make([]string, 0, len(conditions))
	args := make([]any, 0)

	for index, condition := range conditions {
		clause, clauseArgs, err := buildSingleTagQueryCondition(index, condition, now)
		if err != nil {
			return "", nil, err
		}
		clauses = append(clauses, clause)
		args = append(args, clauseArgs...)
	}

	if len(clauses) == 0 {
		return "", args, nil
	}

	joiner := " AND "
	if normalizedTagMatchType(matchType) == "any" {
		joiner = " OR "
	}

	return " AND (" + strings.Join(clauses, joiner) + ")", args, nil
}

func buildSingleTagQueryCondition(index int, condition domain.TagSegmentCondition, now time.Time) (string, []any, error) {
	if strings.TrimSpace(condition.TagCode) == "" {
		return "", nil, errors.New("tag_code is required")
	}

	alias := fmt.Sprintf("ut%d", index)
	switch strings.ToLower(strings.TrimSpace(condition.Op)) {
	case "eq":
		if strings.EqualFold(strings.TrimSpace(condition.Value), "false") {
			return fmt.Sprintf("NOT EXISTS (SELECT 1 FROM %s %s WHERE %s.user_id = uu.user_id AND %s.tag_code = ? AND (%s.expires_at IS NULL OR %s.expires_at > ?))", tagServiceUserTagTable, alias, alias, alias, alias, alias), []any{condition.TagCode, now}, nil
		}
		return fmt.Sprintf("EXISTS (SELECT 1 FROM %s %s WHERE %s.user_id = uu.user_id AND %s.tag_code = ? AND (%s.expires_at IS NULL OR %s.expires_at > ?) AND %s.tag_value = ?)", tagServiceUserTagTable, alias, alias, alias, alias, alias, alias), []any{condition.TagCode, now, condition.Value}, nil
	case "in":
		values := normalizedTagValues(condition)
		if len(values) == 0 {
			return "", nil, errors.New("values is required for in")
		}
		args := []any{condition.TagCode, now}
		for _, value := range values {
			args = append(args, value)
		}
		return fmt.Sprintf("EXISTS (SELECT 1 FROM %s %s WHERE %s.user_id = uu.user_id AND %s.tag_code = ? AND (%s.expires_at IS NULL OR %s.expires_at > ?) AND %s.tag_value IN (%s))", tagServiceUserTagTable, alias, alias, alias, alias, alias, alias, placeholders(len(values))), args, nil
	case "exists":
		return fmt.Sprintf("EXISTS (SELECT 1 FROM %s %s WHERE %s.user_id = uu.user_id AND %s.tag_code = ? AND (%s.expires_at IS NULL OR %s.expires_at > ?))", tagServiceUserTagTable, alias, alias, alias, alias, alias), []any{condition.TagCode, now}, nil
	case "not_exists":
		return fmt.Sprintf("NOT EXISTS (SELECT 1 FROM %s %s WHERE %s.user_id = uu.user_id AND %s.tag_code = ? AND (%s.expires_at IS NULL OR %s.expires_at > ?))", tagServiceUserTagTable, alias, alias, alias, alias, alias), []any{condition.TagCode, now}, nil
	case "gt", "gte", "lt", "lte":
		operator := map[string]string{
			"gt":  ">",
			"gte": ">=",
			"lt":  "<",
			"lte": "<=",
		}[strings.ToLower(strings.TrimSpace(condition.Op))]
		return fmt.Sprintf("EXISTS (SELECT 1 FROM %s %s WHERE %s.user_id = uu.user_id AND %s.tag_code = ? AND (%s.expires_at IS NULL OR %s.expires_at > ?) AND CAST(%s.tag_value AS SIGNED) %s CAST(? AS SIGNED))", tagServiceUserTagTable, alias, alias, alias, alias, alias, alias, operator), []any{condition.TagCode, now, condition.Value}, nil
	default:
		return "", nil, fmt.Errorf("unsupported op: %s", condition.Op)
	}
}

func normalizedTagValues(condition domain.TagSegmentCondition) []string {
	if len(condition.Values) > 0 {
		values := make([]string, 0, len(condition.Values))
		for _, value := range condition.Values {
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				values = append(values, trimmed)
			}
		}
		return values
	}
	if strings.TrimSpace(condition.Value) == "" {
		return nil
	}

	parts := strings.Split(condition.Value, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			values = append(values, trimmed)
		}
	}
	return values
}

func normalizedTagMatchType(matchType string) string {
	if strings.EqualFold(strings.TrimSpace(matchType), "any") {
		return "any"
	}
	return "all"
}

func placeholders(count int) string {
	if count <= 0 {
		return ""
	}
	parts := make([]string, count)
	for i := range parts {
		parts[i] = "?"
	}
	return strings.Join(parts, ",")
}
