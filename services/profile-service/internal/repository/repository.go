package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"user_persona/internal/platform/phone"
	"user_persona/services/profile-service/internal/domain"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) SaveProfileSnapshot(ctx context.Context, profile *domain.Profile) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `UPDATE user_profile_snapshot SET is_latest = 0 WHERE user_id = ? AND is_latest = 1`, profile.UserID); err != nil {
		return err
	}

	var currentVersion int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(profile_version), 0) FROM user_profile_snapshot WHERE user_id = ?`, profile.UserID).Scan(&currentVersion); err != nil {
		return err
	}

	payload, err := json.Marshal(profile)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO user_profile_snapshot(user_id, profile_json, profile_version, is_latest, created_at)
VALUES (?, ?, ?, 1, ?)`,
		profile.UserID,
		payload,
		currentVersion+1,
		time.Now(),
	)
	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *Repository) GetLatestProfile(ctx context.Context, userID int64) (*domain.Profile, error) {
	var payload []byte
	err := r.db.QueryRowContext(ctx, `SELECT profile_json FROM user_profile_snapshot WHERE user_id = ? AND is_latest = 1 LIMIT 1`, userID).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var profile domain.Profile
	if err := json.Unmarshal(payload, &profile); err != nil {
		return nil, err
	}

	return &profile, nil
}

func (r *Repository) RecordAuditLog(ctx context.Context, actor, queryType string, userID int64, phoneValue string) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO profile_query_audit_log(actor, query_type, user_id, phone, created_at)
VALUES (?, ?, ?, ?, ?)`, actor, queryType, userID, phoneValue, time.Now())
	return err
}

func (r *Repository) CreateProfileRebuildTask(ctx context.Context, actor, scope string, request domain.ProfileRebuildBatchRequest, userIDs []int64, status string) (int64, error) {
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
	status = normalizeProfileRebuildTaskStatus(status)
	startedAt := nullableTimeForStatus(status, now)
	result, err := tx.ExecContext(ctx, `
INSERT INTO profile_rebuild_task(actor, scope, status, error_message, retry_count, request_json, user_ids_json, requested_count, succeeded_count, failed_count, cancelled_count, started_at, created_at, completed_at, updated_at)
VALUES (?, ?, ?, NULL, ?, ?, ?, ?, 0, 0, 0, ?, ?, NULL, ?)`,
		actor,
		normalizeProfileRebuildScope(scope),
		status,
		initialRetryCountForStatus(status),
		requestPayload,
		userIDsPayload,
		len(userIDs),
		startedAt,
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

func (r *Repository) CompleteProfileRebuildTask(ctx context.Context, taskID int64, response domain.ProfileRebuildBatchResponse) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	status := normalizeProfileRebuildTaskStatus(response.Status)
	now := time.Now()
	if _, err := tx.ExecContext(ctx, `
UPDATE profile_rebuild_task
SET status = ?, error_message = NULL, requested_count = ?, succeeded_count = ?, failed_count = ?, cancelled_count = ?, completed_at = ?, updated_at = ?
WHERE id = ?`,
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

	if _, err := tx.ExecContext(ctx, `DELETE FROM profile_rebuild_task_item WHERE task_id = ?`, taskID); err != nil {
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
		} else if failureMessage, ok := failuresByUserID[userID]; ok {
			itemStatus = "failed"
			errorMessage = failureMessage
		}

		if _, err := tx.ExecContext(ctx, `
INSERT INTO profile_rebuild_task_item(task_id, row_no, user_id, status, error_message, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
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

func (r *Repository) FailProfileRebuildTask(ctx context.Context, taskID int64, message string) error {
	_, err := r.db.ExecContext(ctx, `
UPDATE profile_rebuild_task
SET status = 'failed', error_message = ?, completed_at = ?, updated_at = ?
WHERE id = ?`,
		trimToLength(strings.TrimSpace(message), 255),
		time.Now(),
		time.Now(),
		taskID,
	)
	return err
}

func (r *Repository) MarkProfileRebuildTaskCancelled(ctx context.Context, taskID int64, fromStatus, actor string) (bool, error) {
	now := time.Now()
	message := trimToLength(fmt.Sprintf("cancelled by %s", strings.TrimSpace(actor)), 255)
	result, err := r.db.ExecContext(ctx, `
UPDATE profile_rebuild_task
SET status = 'cancelled', error_message = ?, updated_at = ?
WHERE id = ? AND status = ?`,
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

func (r *Repository) UpdateProfileRebuildTaskStatus(ctx context.Context, taskID int64, fromStatus, toStatus string) (bool, error) {
	now := time.Now()
	startedAt := nullableTimeForStatus(toStatus, now)
	result, err := r.db.ExecContext(ctx, `
UPDATE profile_rebuild_task
SET status = ?, error_message = NULL,
    retry_count = CASE WHEN ? = 'running' THEN retry_count + 1 ELSE retry_count END,
    started_at = CASE WHEN ? = 'running' THEN ? WHEN ? = 'pending' THEN NULL ELSE started_at END,
    completed_at = CASE WHEN ? IN ('pending', 'running') THEN NULL ELSE completed_at END,
    updated_at = ?
WHERE id = ? AND status = ?`,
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

func (r *Repository) ListProfileRebuildTaskIDsByStatus(ctx context.Context, status string, limit int) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT id
FROM profile_rebuild_task
WHERE status = ?
ORDER BY updated_at ASC, id ASC
LIMIT ?`, status, limit)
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

func (r *Repository) RecoverStaleProfileRebuildTasks(ctx context.Context, timeout time.Duration, maxRetries, limit int) (int, int, error) {
	if limit <= 0 {
		return 0, 0, nil
	}

	rows, err := r.db.QueryContext(ctx, `
SELECT id, retry_count
FROM profile_rebuild_task
WHERE status = 'running' AND started_at IS NOT NULL AND started_at <= ?
ORDER BY started_at ASC, id ASC
LIMIT ?`, time.Now().Add(-timeout), limit)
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
			if err := r.FailProfileRebuildTask(ctx, task.id, fmt.Sprintf("profile rebuild task timed out after %d attempts", task.retryCount)); err != nil {
				return requeued, failed, err
			}
			failed++
			continue
		}

		result, err := r.db.ExecContext(ctx, `
UPDATE profile_rebuild_task
SET status = 'pending',
    error_message = ?,
    started_at = NULL,
    completed_at = NULL,
    updated_at = ?
WHERE id = ? AND status = 'running'`,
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

func (r *Repository) GetProfileRebuildTaskExecution(ctx context.Context, taskID int64) (domain.ProfileRebuildBatchRequest, []int64, string, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT scope, request_json, user_ids_json
FROM profile_rebuild_task
WHERE id = ?`, taskID)

	var scope string
	var requestPayload []byte
	var userIDsPayload []byte
	if err := row.Scan(&scope, &requestPayload, &userIDsPayload); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ProfileRebuildBatchRequest{}, nil, "", nil
		}
		return domain.ProfileRebuildBatchRequest{}, nil, "", err
	}

	request, err := parseProfileRebuildBatchRequest(requestPayload)
	if err != nil {
		return domain.ProfileRebuildBatchRequest{}, nil, "", err
	}
	userIDs, err := parseInt64Slice(userIDsPayload)
	if err != nil {
		return domain.ProfileRebuildBatchRequest{}, nil, "", err
	}
	return request, userIDs, normalizeProfileRebuildScope(scope), nil
}

func (r *Repository) GetProfileRebuildTaskStatus(ctx context.Context, taskID int64) (string, error) {
	return r.getProfileRebuildTaskStatus(ctx, taskID)
}

func (r *Repository) GetProfileRebuildTask(ctx context.Context, taskID int64) (*domain.ProfileRebuildTaskDetail, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, actor, scope, status, error_message, retry_count, requested_count, succeeded_count, failed_count, cancelled_count, started_at, created_at, completed_at, updated_at, request_json, user_ids_json
FROM profile_rebuild_task
WHERE id = ?`, taskID)

	detail := &domain.ProfileRebuildTaskDetail{}
	var startedAt sql.NullTime
	var completedAt sql.NullTime
	var errorMessage sql.NullString
	var updatedAt time.Time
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
		&updatedAt,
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
	detail.UpdatedAt = updatedAt

	request, err := parseProfileRebuildBatchRequest(requestPayload)
	if err != nil {
		return nil, err
	}
	detail.Request = request

	userIDs, err := parseInt64Slice(userIDsPayload)
	if err != nil {
		return nil, err
	}
	detail.UserIDs = userIDs

	return detail, nil
}

func (r *Repository) ListProfileRebuildTasks(ctx context.Context, request domain.ProfileRebuildTaskListRequest) (*domain.ProfileRebuildTaskListResponse, error) {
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
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM profile_rebuild_task`+whereSQL, args...).Scan(&total); err != nil {
		return nil, err
	}

	queryArgs := append(append([]any{}, args...), request.Size, (request.Page-1)*request.Size)
	rows, err := r.db.QueryContext(ctx, `
SELECT id, actor, scope, status, error_message, retry_count, requested_count, succeeded_count, failed_count, cancelled_count, started_at, created_at, completed_at, updated_at
FROM profile_rebuild_task`+whereSQL+`
ORDER BY created_at DESC, id DESC
LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.ProfileRebuildTaskSummary, 0)
	for rows.Next() {
		var item domain.ProfileRebuildTaskSummary
		var startedAt sql.NullTime
		var completedAt sql.NullTime
		var errorMessage sql.NullString
		var updatedAt time.Time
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
			&updatedAt,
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
		item.UpdatedAt = updatedAt
		items = append(items, item)
	}

	return &domain.ProfileRebuildTaskListResponse{
		Total: total,
		Page:  request.Page,
		Size:  request.Size,
		Items: items,
	}, rows.Err()
}

func (r *Repository) GetProfileRebuildTaskStats(ctx context.Context, request domain.ProfileRebuildTaskStatsRequest) (*domain.ProfileRebuildTaskStatsResponse, error) {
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

	response := &domain.ProfileRebuildTaskStatsResponse{}
	err := r.db.QueryRowContext(ctx, `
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
FROM profile_rebuild_task`+whereSQL, args...).Scan(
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

func (r *Repository) GetProfileRebuildTaskFailuresPage(ctx context.Context, taskID int64, page, size int) (*domain.ProfileRebuildTaskFailurePage, error) {
	var status string
	if err := r.db.QueryRowContext(ctx, `SELECT status FROM profile_rebuild_task WHERE id = ?`, taskID).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	var total int
	if err := r.db.QueryRowContext(ctx, `
SELECT COUNT(1)
FROM profile_rebuild_task_item
WHERE task_id = ? AND status = 'failed'`, taskID).Scan(&total); err != nil {
		return nil, err
	}

	rows, err := r.db.QueryContext(ctx, `
SELECT user_id, error_message, updated_at
FROM profile_rebuild_task_item
WHERE task_id = ? AND status = 'failed'
ORDER BY row_no ASC
LIMIT ? OFFSET ?`, taskID, size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.ProfileRebuildTaskFailureItem, 0)
	for rows.Next() {
		var item domain.ProfileRebuildTaskFailureItem
		var errorMessage sql.NullString
		if err := rows.Scan(&item.UserID, &errorMessage, &item.UpdatedAt); err != nil {
			return nil, err
		}
		if errorMessage.Valid {
			item.Error = errorMessage.String
		}
		items = append(items, item)
	}

	return &domain.ProfileRebuildTaskFailurePage{
		TaskID: taskID,
		Status: status,
		Total:  total,
		Page:   page,
		Size:   size,
		Items:  items,
	}, rows.Err()
}

func (r *Repository) GetProfileRebuildTaskItemsPage(ctx context.Context, taskID int64, page, size int, statusFilter string) (*domain.ProfileRebuildTaskItemPage, error) {
	taskStatus, err := r.getProfileRebuildTaskStatus(ctx, taskID)
	if err != nil || taskStatus == "" {
		if err != nil {
			return nil, err
		}
		return nil, nil
	}

	whereSQL, args := buildProfileRebuildTaskItemFilter(taskID, statusFilter)

	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM profile_rebuild_task_item`+whereSQL, args...).Scan(&total); err != nil {
		return nil, err
	}

	queryArgs := append(append([]any{}, args...), size, (page-1)*size)
	rows, err := r.db.QueryContext(ctx, `
SELECT user_id, status, error_message, updated_at
FROM profile_rebuild_task_item`+whereSQL+`
ORDER BY row_no ASC
LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.ProfileRebuildTaskItem, 0)
	for rows.Next() {
		var item domain.ProfileRebuildTaskItem
		var errorMessage sql.NullString
		if err := rows.Scan(&item.UserID, &item.Status, &errorMessage, &item.UpdatedAt); err != nil {
			return nil, err
		}
		if errorMessage.Valid {
			item.Error = errorMessage.String
		}
		items = append(items, item)
	}

	return &domain.ProfileRebuildTaskItemPage{
		TaskID: taskID,
		Status: taskStatus,
		Filter: normalizeProfileRebuildItemStatus(statusFilter),
		Total:  total,
		Page:   page,
		Size:   size,
		Items:  items,
	}, rows.Err()
}

func (r *Repository) ListProfileRebuildTaskItems(ctx context.Context, taskID int64, statusFilter string) ([]domain.ProfileRebuildTaskItem, error) {
	whereSQL, args := buildProfileRebuildTaskItemFilter(taskID, statusFilter)

	rows, err := r.db.QueryContext(ctx, `
SELECT user_id, status, error_message, updated_at
FROM profile_rebuild_task_item`+whereSQL+`
ORDER BY row_no ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.ProfileRebuildTaskItem, 0)
	for rows.Next() {
		var item domain.ProfileRebuildTaskItem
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

func (r *Repository) ExecuteSegmentQuery(ctx context.Context, request domain.SegmentQueryRequest) ([]domain.SegmentResultItem, int, error) {
	whereSQL, args, err := buildSegmentWhere(request.Conditions, request.MatchType)
	if err != nil {
		return nil, 0, err
	}
	orderBySQL, err := buildSegmentOrderBy(request.SortBy, request.SortOrder)
	if err != nil {
		return nil, 0, err
	}

	countQuery := `SELECT COUNT(1) FROM user_profile_snapshot ups WHERE ups.is_latest = 1` + whereSQL
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	dataQuery := `SELECT ups.user_id, ups.profile_json FROM user_profile_snapshot ups WHERE ups.is_latest = 1` + whereSQL + orderBySQL + ` LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), request.Size, (request.Page-1)*request.Size)
	rows, err := r.db.QueryContext(ctx, dataQuery, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]domain.SegmentResultItem, 0)
	for rows.Next() {
		var userID int64
		var payload []byte
		if err := rows.Scan(&userID, &payload); err != nil {
			return nil, 0, err
		}

		var profile domain.Profile
		if err := json.Unmarshal(payload, &profile); err != nil {
			return nil, 0, err
		}
		if profile.PhoneMasked == "" {
			profile.PhoneMasked = phone.Mask(profile.Phone)
		}

		items = append(items, domain.SegmentResultItem{
			UserID:      userID,
			PhoneMasked: profile.PhoneMasked,
			Profile:     &profile,
		})
	}

	return items, total, rows.Err()
}

func (r *Repository) ExecuteSegmentSnapshot(ctx context.Context, request domain.SegmentQueryRequest, limit int) ([]domain.SegmentResultItem, int, error) {
	whereSQL, args, err := buildSegmentWhere(request.Conditions, request.MatchType)
	if err != nil {
		return nil, 0, err
	}
	orderBySQL, err := buildSegmentOrderBy(request.SortBy, request.SortOrder)
	if err != nil {
		return nil, 0, err
	}

	countQuery := `SELECT COUNT(1) FROM user_profile_snapshot ups WHERE ups.is_latest = 1` + whereSQL
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	dataQuery := `SELECT ups.user_id, ups.profile_json FROM user_profile_snapshot ups WHERE ups.is_latest = 1` + whereSQL + orderBySQL + ` LIMIT ?`
	queryArgs := append(append([]any{}, args...), limit)
	rows, err := r.db.QueryContext(ctx, dataQuery, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]domain.SegmentResultItem, 0)
	for rows.Next() {
		var userID int64
		var payload []byte
		if err := rows.Scan(&userID, &payload); err != nil {
			return nil, 0, err
		}

		var profile domain.Profile
		if err := json.Unmarshal(payload, &profile); err != nil {
			return nil, 0, err
		}
		if profile.PhoneMasked == "" {
			profile.PhoneMasked = phone.Mask(profile.Phone)
		}

		items = append(items, domain.SegmentResultItem{
			UserID:      userID,
			PhoneMasked: profile.PhoneMasked,
			Profile:     &profile,
		})
	}

	return items, total, rows.Err()
}

func (r *Repository) ExecuteSegmentSnapshotWithUserIDs(ctx context.Context, request domain.SegmentQueryRequest, userIDs []int64, limit int) ([]domain.SegmentResultItem, int, error) {
	if len(userIDs) == 0 {
		return []domain.SegmentResultItem{}, 0, nil
	}

	whereSQL, args, err := buildSegmentWhere(request.Conditions, request.MatchType)
	if err != nil {
		return nil, 0, err
	}
	idFilterSQL, idArgs := buildUserIDFilter("ups", userIDs)
	orderBySQL, err := buildSegmentOrderBy(request.SortBy, request.SortOrder)
	if err != nil {
		return nil, 0, err
	}

	countArgs := append(append([]any{}, args...), idArgs...)
	countQuery := `SELECT COUNT(1) FROM user_profile_snapshot ups WHERE ups.is_latest = 1` + whereSQL + idFilterSQL
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	queryArgs := append(append(append([]any{}, args...), idArgs...), limit)
	dataQuery := `SELECT ups.user_id, ups.profile_json FROM user_profile_snapshot ups WHERE ups.is_latest = 1` + whereSQL + idFilterSQL + orderBySQL + ` LIMIT ?`
	rows, err := r.db.QueryContext(ctx, dataQuery, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]domain.SegmentResultItem, 0)
	for rows.Next() {
		var userID int64
		var payload []byte
		if err := rows.Scan(&userID, &payload); err != nil {
			return nil, 0, err
		}

		var profile domain.Profile
		if err := json.Unmarshal(payload, &profile); err != nil {
			return nil, 0, err
		}
		if profile.PhoneMasked == "" {
			profile.PhoneMasked = phone.Mask(profile.Phone)
		}

		items = append(items, domain.SegmentResultItem{
			UserID:      userID,
			PhoneMasked: profile.PhoneMasked,
			Profile:     &profile,
		})
	}

	return items, total, rows.Err()
}

func (r *Repository) ListSegmentUserIDs(ctx context.Context, request domain.SegmentQueryRequest, limit int) ([]int64, int, error) {
	whereSQL, args, err := buildSegmentWhere(request.Conditions, request.MatchType)
	if err != nil {
		return nil, 0, err
	}
	orderBySQL, err := buildSegmentOrderBy(request.SortBy, request.SortOrder)
	if err != nil {
		return nil, 0, err
	}

	countQuery := `SELECT COUNT(1) FROM user_profile_snapshot ups WHERE ups.is_latest = 1` + whereSQL
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	queryArgs := append(append([]any{}, args...), limit)
	rows, err := r.db.QueryContext(ctx, `SELECT ups.user_id FROM user_profile_snapshot ups WHERE ups.is_latest = 1`+whereSQL+orderBySQL+` LIMIT ?`, queryArgs...)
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

func (r *Repository) SaveSegmentQuery(ctx context.Context, actor string, request domain.SegmentQueryRequest, response domain.SegmentQueryResponse) (int64, error) {
	taskID, err := r.CreateSegmentTask(ctx, actor, request, "running")
	if err != nil {
		return 0, err
	}
	if err := r.CompleteSegmentTask(ctx, taskID, response); err != nil {
		return 0, err
	}
	return taskID, nil
}

func (r *Repository) CreateSegmentTask(ctx context.Context, actor string, request domain.SegmentQueryRequest, status string) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	queryPayload, err := json.Marshal(request)
	if err != nil {
		return 0, err
	}

	now := time.Now()
	startedAt := nullableTimeForStatus(status, now)
	result, err := tx.ExecContext(ctx, `
INSERT INTO segment_task(actor, status, match_type, error_message, retry_count, query_json, total_hits, returned_hits, page_no, page_size, started_at, created_at, completed_at, updated_at)
VALUES (?, ?, ?, NULL, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?)`,
		actor,
		status,
		normalizedSegmentMatchType(request.MatchType),
		initialRetryCountForStatus(status),
		queryPayload,
		0,
		0,
		request.Page,
		request.Size,
		startedAt,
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

	for index, condition := range request.Conditions {
		var valuesPayload any
		if len(condition.Values) > 0 {
			encoded, err := json.Marshal(condition.Values)
			if err != nil {
				return 0, err
			}
			valuesPayload = encoded
		}

		if _, err := tx.ExecContext(ctx, `
INSERT INTO segment_task_condition(task_id, seq_no, scope, tag_code, op, value_text, values_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			taskID,
			index+1,
			defaultSegmentScope(condition.Scope),
			condition.TagCode,
			condition.Op,
			nullableString(condition.Value),
			valuesPayload,
			time.Now(),
		); err != nil {
			return 0, err
		}
	}

	return taskID, tx.Commit()
}

func (r *Repository) CompleteSegmentTask(ctx context.Context, taskID int64, response domain.SegmentQueryResponse) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
UPDATE segment_task
SET status = ?, error_message = NULL, match_type = ?, total_hits = ?, returned_hits = ?, page_no = ?, page_size = ?, completed_at = ?, updated_at = ?
WHERE id = ?`,
		response.Status,
		normalizedSegmentMatchType(response.MatchType),
		response.Total,
		len(response.Items),
		response.Page,
		response.Size,
		time.Now(),
		time.Now(),
		taskID,
	); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM segment_result WHERE task_id = ?`, taskID); err != nil {
		return err
	}

	for index, item := range response.Items {
		profilePayload, err := json.Marshal(item.Profile)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO segment_result(task_id, row_no, user_id, phone_masked, profile_json, created_at)
VALUES (?, ?, ?, ?, ?, ?)`,
			taskID,
			index+1,
			item.UserID,
			item.PhoneMasked,
			profilePayload,
			time.Now(),
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *Repository) UpdateSegmentTaskStatus(ctx context.Context, taskID int64, fromStatus, toStatus string) (bool, error) {
	now := time.Now()
	startedAt := nullableTimeForStatus(toStatus, now)
	result, err := r.db.ExecContext(ctx, `
UPDATE segment_task
SET status = ?, error_message = NULL,
    retry_count = CASE WHEN ? = 'running' THEN retry_count + 1 ELSE retry_count END,
    started_at = CASE WHEN ? = 'running' THEN ? WHEN ? = 'pending' THEN NULL ELSE started_at END,
    updated_at = ?
WHERE id = ? AND status = ?`, toStatus, toStatus, toStatus, startedAt, toStatus, now, taskID, fromStatus)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) FailSegmentTask(ctx context.Context, taskID int64, message string) error {
	_, err := r.db.ExecContext(ctx, `
UPDATE segment_task
SET status = 'failed', error_message = ?, completed_at = ?, updated_at = ?
WHERE id = ?`,
		trimToLength(strings.TrimSpace(message), 255),
		time.Now(),
		time.Now(),
		taskID,
	)
	return err
}

func (r *Repository) ListSegmentTaskIDsByStatus(ctx context.Context, status string, limit int) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT id
FROM segment_task
WHERE status = ?
ORDER BY updated_at ASC, id ASC
LIMIT ?`, status, limit)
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

func (r *Repository) RecoverStaleSegmentTasks(ctx context.Context, timeout time.Duration, maxRetries, limit int) (int, int, error) {
	if limit <= 0 {
		return 0, 0, nil
	}

	rows, err := r.db.QueryContext(ctx, `
SELECT id, retry_count
FROM segment_task
WHERE status = 'running' AND started_at IS NOT NULL AND started_at <= ?
ORDER BY started_at ASC, id ASC
LIMIT ?`, time.Now().Add(-timeout), limit)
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
			if err := r.FailSegmentTask(ctx, task.id, fmt.Sprintf("segment task timed out after %d attempts", task.retryCount)); err != nil {
				return requeued, failed, err
			}
			failed++
			continue
		}

		result, err := r.db.ExecContext(ctx, `
UPDATE segment_task
SET status = 'pending',
    error_message = ?,
    started_at = NULL,
    updated_at = ?
WHERE id = ? AND status = 'running'`,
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

func (r *Repository) GetSegmentTaskRequest(ctx context.Context, taskID int64) (domain.SegmentQueryRequest, error) {
	return r.getSegmentQueryRequest(ctx, taskID)
}

func (r *Repository) GetSegmentTask(ctx context.Context, taskID int64) (*domain.SegmentTaskDetail, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, actor, status, match_type, error_message, retry_count, total_hits, returned_hits, page_no, page_size, started_at, created_at, completed_at, updated_at, query_json
FROM segment_task
WHERE id = ?`, taskID)

	detail := &domain.SegmentTaskDetail{}
	var startedAt sql.NullTime
	var completedAt sql.NullTime
	var errorMessage sql.NullString
	var updatedAt time.Time
	var queryPayload []byte
	if err := row.Scan(
		&detail.TaskID,
		&detail.Actor,
		&detail.Status,
		&detail.MatchType,
		&errorMessage,
		&detail.RetryCount,
		&detail.Total,
		&detail.Returned,
		&detail.Page,
		&detail.Size,
		&startedAt,
		&detail.CreatedAt,
		&completedAt,
		&updatedAt,
		&queryPayload,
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
	detail.UpdatedAt = updatedAt

	request, err := parseSegmentQueryRequest(queryPayload)
	if err == nil && request != nil {
		detail.MatchType = normalizedSegmentMatchType(request.MatchType)
		detail.SortBy = request.SortBy
		detail.SortOrder = request.SortOrder
		detail.Fields = append([]string{}, request.Fields...)
		detail.Conditions = taskConditionsFromRequest(request.Conditions)
	} else {
		conditions, err := r.listSegmentConditions(ctx, taskID)
		if err != nil {
			return nil, err
		}
		detail.Conditions = conditions
	}
	items, err := r.listSegmentResults(ctx, taskID)
	if err != nil {
		return nil, err
	}
	detail.Items = items

	return detail, nil
}

func (r *Repository) GetSegmentResultsPage(ctx context.Context, taskID int64, page, size int) (*domain.SegmentResultPage, error) {
	request, err := r.getSegmentQueryRequest(ctx, taskID)
	if err != nil {
		return nil, err
	}

	var status string
	var total int
	if err := r.db.QueryRowContext(ctx, `
SELECT st.status, COUNT(sr.id)
FROM segment_task st
LEFT JOIN segment_result sr ON sr.task_id = st.id
WHERE st.id = ?
GROUP BY st.id, st.status`, taskID).Scan(&status, &total); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	rows, err := r.db.QueryContext(ctx, `
SELECT user_id, phone_masked, profile_json
FROM segment_result
WHERE task_id = ?
ORDER BY row_no ASC
LIMIT ? OFFSET ?`, taskID, size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.SegmentResultItem, 0)
	for rows.Next() {
		var item domain.SegmentResultItem
		var payload []byte
		if err := rows.Scan(&item.UserID, &item.PhoneMasked, &payload); err != nil {
			return nil, err
		}
		var profile domain.Profile
		if err := json.Unmarshal(payload, &profile); err != nil {
			return nil, err
		}
		item.Profile = &profile
		items = append(items, item)
	}

	return &domain.SegmentResultPage{
		TaskID:    taskID,
		Status:    status,
		MatchType: normalizedSegmentMatchType(request.MatchType),
		SortBy:    request.SortBy,
		SortOrder: request.SortOrder,
		Fields:    append([]string{}, request.Fields...),
		Total:     total,
		Page:      page,
		Size:      size,
		Items:     items,
	}, rows.Err()
}

func (r *Repository) ListSegmentTasks(ctx context.Context, request domain.SegmentTaskListRequest) (*domain.SegmentTaskListResponse, error) {
	filters := make([]string, 0, 4)
	args := make([]any, 0, 6)
	if request.Actor != "" {
		filters = append(filters, "actor = ?")
		args = append(args, request.Actor)
	}
	if request.Status != "" {
		filters = append(filters, "status = ?")
		args = append(args, request.Status)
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

	sortColumn := "created_at"
	switch request.SortBy {
	case "total":
		sortColumn = "total_hits"
	case "returned":
		sortColumn = "returned_hits"
	}

	sortDirection := "DESC"
	if request.SortOrder == "asc" {
		sortDirection = "ASC"
	}

	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM segment_task`+whereSQL, args...).Scan(&total); err != nil {
		return nil, err
	}

	queryArgs := append(append([]any{}, args...), request.Size, (request.Page-1)*request.Size)
	rows, err := r.db.QueryContext(ctx, `
SELECT id, actor, status, match_type, error_message, retry_count, total_hits, returned_hits, page_no, page_size, started_at, created_at, completed_at, updated_at
FROM segment_task`+whereSQL+`
ORDER BY `+sortColumn+` `+sortDirection+`, id `+sortDirection+`
LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.SegmentTaskSummary, 0)
	for rows.Next() {
		var item domain.SegmentTaskSummary
		var startedAt sql.NullTime
		var completedAt sql.NullTime
		var errorMessage sql.NullString
		var updatedAt time.Time
		if err := rows.Scan(
			&item.TaskID,
			&item.Actor,
			&item.Status,
			&item.MatchType,
			&errorMessage,
			&item.RetryCount,
			&item.Total,
			&item.Returned,
			&item.Page,
			&item.Size,
			&startedAt,
			&item.CreatedAt,
			&completedAt,
			&updatedAt,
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
		item.UpdatedAt = updatedAt
		items = append(items, item)
	}

	return &domain.SegmentTaskListResponse{
		Total: total,
		Page:  request.Page,
		Size:  request.Size,
		Items: items,
	}, rows.Err()
}

func buildSegmentWhere(conditions []domain.SegmentCondition, matchType string) (string, []any, error) {
	clauses := make([]string, 0, len(conditions))
	args := make([]any, 0)

	for _, condition := range conditions {
		clause, clauseArgs, err := buildSingleSegmentCondition(condition)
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
	if normalizedSegmentMatchType(matchType) == "any" {
		joiner = " OR "
	}

	return " AND (" + strings.Join(clauses, joiner) + ")", args, nil
}

func buildSingleSegmentCondition(condition domain.SegmentCondition) (string, []any, error) {
	if strings.TrimSpace(condition.TagCode) == "" {
		return "", nil, errors.New("tag_code is required")
	}

	if defaultSegmentScope(condition.Scope) != "profile" {
		return "", nil, errors.New("repository only supports profile scope conditions")
	}

	return buildProfileCondition(condition)
}

func buildSegmentOrderBy(sortBy, sortOrder string) (string, error) {
	if strings.TrimSpace(sortBy) == "" {
		sortBy = "user_id"
	}
	if strings.TrimSpace(sortOrder) == "" {
		sortOrder = "asc"
	}

	fieldExpressions := map[string]string{
		"user_id":                  "ups.user_id",
		"msg_count_7d":             "CAST(JSON_UNQUOTE(JSON_EXTRACT(ups.profile_json, '$.msg_count_7d')) AS SIGNED)",
		"msg_count_30d":            "CAST(JSON_UNQUOTE(JSON_EXTRACT(ups.profile_json, '$.msg_count_30d')) AS SIGNED)",
		"message_days_30d":         "CAST(JSON_UNQUOTE(JSON_EXTRACT(ups.profile_json, '$.message_days_30d')) AS SIGNED)",
		"updated_at":               "CAST(JSON_UNQUOTE(JSON_EXTRACT(ups.profile_json, '$.updated_at')) AS DATETIME)",
		"last_message_gap_days":    "CAST(JSON_UNQUOTE(JSON_EXTRACT(ups.profile_json, '$.last_message_gap_days')) AS SIGNED)",
		"last_message_at":          "CAST(JSON_UNQUOTE(JSON_EXTRACT(ups.profile_json, '$.last_message_at')) AS DATETIME)",
		"night_message_ratio_high": "JSON_UNQUOTE(JSON_EXTRACT(ups.profile_json, '$.night_message_ratio_high'))",
		"journey_stage":            "JSON_UNQUOTE(JSON_EXTRACT(ups.profile_json, '$.journey_stage'))",
		"risk_level":               "JSON_UNQUOTE(JSON_EXTRACT(ups.profile_json, '$.risk_level'))",
		"message_activity_level":   "JSON_UNQUOTE(JSON_EXTRACT(ups.profile_json, '$.message_activity_level'))",
	}

	sortBy = strings.ToLower(strings.TrimSpace(sortBy))
	expression, ok := fieldExpressions[sortBy]
	if !ok {
		return "", fmt.Errorf("unsupported sort_by: %s", sortBy)
	}

	sortOrder = strings.ToLower(strings.TrimSpace(sortOrder))
	direction := "ASC"
	if sortOrder == "desc" {
		direction = "DESC"
	} else if sortOrder != "asc" {
		return "", fmt.Errorf("unsupported sort_order: %s", sortOrder)
	}

	return " ORDER BY " + expression + " " + direction + ", ups.user_id " + direction, nil
}

func buildProfileCondition(condition domain.SegmentCondition) (string, []any, error) {
	spec, ok := profileFieldSpecFor(condition.TagCode)
	if !ok {
		return "", nil, fmt.Errorf("unsupported profile field: %s", condition.TagCode)
	}

	rawExpr := fmt.Sprintf("JSON_EXTRACT(ups.profile_json, '$.%s')", spec.path)
	switch spec.kind {
	case "string_array":
		return buildProfileArrayCondition(rawExpr, condition)
	default:
		return buildProfileScalarCondition(rawExpr, spec.kind, condition)
	}
}

func buildProfileScalarCondition(rawExpr, kind string, condition domain.SegmentCondition) (string, []any, error) {
	args := make([]any, 0)
	valueExpr := profileValueExpression(rawExpr, kind)

	switch strings.ToLower(condition.Op) {
	case "eq":
		return valueExpr + " = " + profilePlaceholderExpression(kind), []any{condition.Value}, nil
	case "in":
		values := normalizedValues(condition)
		if len(values) == 0 {
			return "", nil, errors.New("values is required for in")
		}
		return valueExpr + " IN (" + placeholders(len(values)) + ")", stringsToAny(values), nil
	case "exists":
		return rawExpr + " IS NOT NULL", nil, nil
	case "not_exists":
		return rawExpr + " IS NULL", nil, nil
	case "gt", "gte", "lt", "lte":
		if kind != "number" && kind != "datetime" {
			return "", nil, fmt.Errorf("op %s is not supported for profile field %s", condition.Op, condition.TagCode)
		}
		operator := map[string]string{
			"gt":  ">",
			"gte": ">=",
			"lt":  "<",
			"lte": "<=",
		}[strings.ToLower(condition.Op)]
		args = append(args, condition.Value)
		return valueExpr + " " + operator + " " + profilePlaceholderExpression(kind), args, nil
	default:
		return "", nil, fmt.Errorf("unsupported op: %s", condition.Op)
	}
}

func buildProfileArrayCondition(rawExpr string, condition domain.SegmentCondition) (string, []any, error) {
	switch strings.ToLower(condition.Op) {
	case "eq":
		return "JSON_CONTAINS(" + rawExpr + ", JSON_QUOTE(?))", []any{condition.Value}, nil
	case "in":
		values := normalizedValues(condition)
		if len(values) == 0 {
			return "", nil, errors.New("values is required for in")
		}
		parts := make([]string, 0, len(values))
		args := make([]any, 0, len(values))
		for _, value := range values {
			parts = append(parts, "JSON_CONTAINS("+rawExpr+", JSON_QUOTE(?))")
			args = append(args, value)
		}
		return "(" + strings.Join(parts, " OR ") + ")", args, nil
	case "exists":
		return rawExpr + " IS NOT NULL AND JSON_LENGTH(" + rawExpr + ") > 0", nil, nil
	case "not_exists":
		return rawExpr + " IS NULL OR JSON_LENGTH(" + rawExpr + ") = 0", nil, nil
	default:
		return "", nil, fmt.Errorf("unsupported op: %s", condition.Op)
	}
}

func profileValueExpression(rawExpr, kind string) string {
	switch kind {
	case "number":
		return "CAST(JSON_UNQUOTE(" + rawExpr + ") AS SIGNED)"
	case "datetime":
		return "CAST(JSON_UNQUOTE(" + rawExpr + ") AS DATETIME)"
	default:
		return "JSON_UNQUOTE(" + rawExpr + ")"
	}
}

func profilePlaceholderExpression(kind string) string {
	switch kind {
	case "number":
		return "CAST(? AS SIGNED)"
	case "datetime":
		return "CAST(? AS DATETIME)"
	default:
		return "?"
	}
}

func profileFieldSpecFor(field string) (profileFieldSpec, bool) {
	specs := map[string]profileFieldSpec{
		"msg_count_7d":             {path: "msg_count_7d", kind: "number"},
		"msg_count_30d":            {path: "msg_count_30d", kind: "number"},
		"message_days_30d":         {path: "message_days_30d", kind: "number"},
		"message_activity_level":   {path: "message_activity_level", kind: "string"},
		"last_message_gap_days":    {path: "last_message_gap_days", kind: "number"},
		"night_message_ratio_high": {path: "night_message_ratio_high", kind: "string"},
		"dominant_time_slot":       {path: "dominant_time_slot", kind: "string"},
		"journey_stage":            {path: "journey_stage", kind: "string"},
		"risk_level":               {path: "risk_level", kind: "string"},
		"last_message_at":          {path: "last_message_at", kind: "datetime"},
		"updated_at":               {path: "updated_at", kind: "datetime"},
		"top_biz_themes":           {path: "top_biz_themes", kind: "string_array"},
		"intents":                  {path: "intents", kind: "string_array"},
		"phone_masked":             {path: "phone_masked", kind: "string"},
	}
	spec, ok := specs[strings.ToLower(strings.TrimSpace(field))]
	return spec, ok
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

func buildUserIDFilter(alias string, userIDs []int64) (string, []any) {
	if len(userIDs) == 0 {
		return " AND 1 = 0", nil
	}

	args := make([]any, 0, len(userIDs))
	for _, userID := range userIDs {
		args = append(args, userID)
	}
	return " AND " + alias + ".user_id IN (" + placeholders(len(userIDs)) + ")", args
}

func normalizedValues(condition domain.SegmentCondition) []string {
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

func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func stringsToAny(values []string) []any {
	args := make([]any, 0, len(values))
	for _, value := range values {
		args = append(args, value)
	}
	return args
}

func defaultSegmentScope(scope string) string {
	if strings.EqualFold(strings.TrimSpace(scope), "profile") {
		return "profile"
	}
	return "tag"
}

func normalizedSegmentMatchType(matchType string) string {
	if strings.EqualFold(strings.TrimSpace(matchType), "any") {
		return "any"
	}
	return "all"
}

func normalizeProfileRebuildScope(scope string) string {
	if strings.EqualFold(strings.TrimSpace(scope), "explicit_user_ids") {
		return "explicit_user_ids"
	}
	return "recent_active_users"
}

func normalizeProfileRebuildTaskStatus(status string) string {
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

func normalizeProfileRebuildItemStatus(status string) string {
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

func trimToLength(value string, max int) string {
	if max <= 0 || len(value) <= max {
		return value
	}
	return value[:max]
}

func parseSegmentQueryRequest(payload []byte) (*domain.SegmentQueryRequest, error) {
	if len(payload) == 0 {
		return &domain.SegmentQueryRequest{}, nil
	}

	var request domain.SegmentQueryRequest
	if err := json.Unmarshal(payload, &request); err != nil {
		return nil, err
	}
	return &request, nil
}

func parseProfileRebuildBatchRequest(payload []byte) (domain.ProfileRebuildBatchRequest, error) {
	if len(payload) == 0 {
		return domain.ProfileRebuildBatchRequest{}, nil
	}

	var request domain.ProfileRebuildBatchRequest
	if err := json.Unmarshal(payload, &request); err != nil {
		return domain.ProfileRebuildBatchRequest{}, err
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

func (r *Repository) getProfileRebuildTaskStatus(ctx context.Context, taskID int64) (string, error) {
	var status string
	if err := r.db.QueryRowContext(ctx, `SELECT status FROM profile_rebuild_task WHERE id = ?`, taskID).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return status, nil
}

func buildProfileRebuildTaskItemFilter(taskID int64, statusFilter string) (string, []any) {
	filter := normalizeProfileRebuildItemStatus(statusFilter)
	whereSQL := " WHERE task_id = ?"
	args := []any{taskID}
	if filter != "" {
		whereSQL += " AND status = ?"
		args = append(args, filter)
	}
	return whereSQL, args
}

func taskConditionsFromRequest(conditions []domain.SegmentCondition) []domain.SegmentTaskCondition {
	items := make([]domain.SegmentTaskCondition, 0, len(conditions))
	for index, condition := range conditions {
		items = append(items, domain.SegmentTaskCondition{
			SeqNo:   index + 1,
			Scope:   defaultSegmentScope(condition.Scope),
			TagCode: condition.TagCode,
			Op:      condition.Op,
			Value:   condition.Value,
			Values:  append([]string{}, condition.Values...),
		})
	}
	return items
}

func (r *Repository) getSegmentQueryRequest(ctx context.Context, taskID int64) (domain.SegmentQueryRequest, error) {
	var payload []byte
	err := r.db.QueryRowContext(ctx, `SELECT query_json FROM segment_task WHERE id = ?`, taskID).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.SegmentQueryRequest{}, nil
	}
	if err != nil {
		return domain.SegmentQueryRequest{}, err
	}

	request, err := parseSegmentQueryRequest(payload)
	if err != nil || request == nil {
		return domain.SegmentQueryRequest{}, err
	}
	return *request, nil
}

func (r *Repository) listSegmentConditions(ctx context.Context, taskID int64) ([]domain.SegmentTaskCondition, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT seq_no, scope, tag_code, op, value_text, values_json
FROM segment_task_condition
WHERE task_id = ?
ORDER BY seq_no ASC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.SegmentTaskCondition, 0)
	for rows.Next() {
		var item domain.SegmentTaskCondition
		var valueText sql.NullString
		var valuesJSON []byte
		if err := rows.Scan(&item.SeqNo, &item.Scope, &item.TagCode, &item.Op, &valueText, &valuesJSON); err != nil {
			return nil, err
		}
		item.Scope = defaultSegmentScope(item.Scope)
		if valueText.Valid {
			item.Value = valueText.String
		}
		if len(valuesJSON) > 0 {
			if err := json.Unmarshal(valuesJSON, &item.Values); err != nil {
				return nil, err
			}
		}
		items = append(items, item)
	}

	return items, rows.Err()
}

func (r *Repository) listSegmentResults(ctx context.Context, taskID int64) ([]domain.SegmentResultItem, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT user_id, phone_masked, profile_json
FROM segment_result
WHERE task_id = ?
ORDER BY row_no ASC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.SegmentResultItem, 0)
	for rows.Next() {
		var item domain.SegmentResultItem
		var payload []byte
		if err := rows.Scan(&item.UserID, &item.PhoneMasked, &payload); err != nil {
			return nil, err
		}
		var profile domain.Profile
		if err := json.Unmarshal(payload, &profile); err != nil {
			return nil, err
		}
		item.Profile = &profile
		items = append(items, item)
	}

	return items, rows.Err()
}

type profileFieldSpec struct {
	path string
	kind string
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
