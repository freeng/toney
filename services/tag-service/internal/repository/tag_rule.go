package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"user_persona/services/tag-service/internal/domain"
)

func (r *Repository) TagDefinitionExists(ctx context.Context, code string) (bool, error) {
	var exists int
	err := r.db.QueryRowContext(ctx, fmt.Sprintf(`
SELECT EXISTS(
    SELECT 1
    FROM %s
    WHERE code = ?
)`, tagServiceTagDefinitionTable()), code).Scan(&exists)
	return exists == 1, err
}

func (r *Repository) ListActiveTagRules(ctx context.Context) ([]domain.TagRule, error) {
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT
    r.id, v.name, v.description, v.enabled, v.status, v.priority, v.match_mode,
    v.keywords_json, v.exclude_keywords_json, v.regex_patterns_json, v.platforms_json, v.time_slots_json,
    v.requires_code, v.mark_as_auth, v.tag_code, v.tag_value, v.score, v.confidence, v.source, v.is_primary, v.ttl_hours,
    r.current_version, r.approved_version, r.created_by, r.updated_by, r.submitted_by, r.submitted_at, r.reviewed_by, r.reviewed_at, r.review_comment,
    r.created_at, r.updated_at
FROM %s r
JOIN %s v
  ON v.rule_id = r.id
 AND v.version_no = r.approved_version
WHERE r.approved_version > 0
  AND v.status = 'approved'
  AND v.enabled = 1
ORDER BY v.priority DESC, r.id DESC`, tagServiceTagRuleTable, tagServiceTagRuleVersionTable))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanTagRules(rows)
}

func (r *Repository) ListTagRules(ctx context.Context, request domain.TagRuleListRequest) ([]domain.TagRule, error) {
	filters := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if request.Enabled != nil {
		filters = append(filters, "enabled = ?")
		args = append(args, boolToInt(*request.Enabled))
	}
	if trimmed := normalizeRuleStatus(request.Status); trimmed != "" {
		filters = append(filters, "status = ?")
		args = append(args, trimmed)
	}
	if trimmed := strings.TrimSpace(request.TagCode); trimmed != "" {
		filters = append(filters, "tag_code = ?")
		args = append(args, trimmed)
	}

	whereSQL := ""
	if len(filters) > 0 {
		whereSQL = " WHERE " + strings.Join(filters, " AND ")
	}

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT
    id, name, description, enabled, status, priority, match_mode,
    keywords_json, exclude_keywords_json, regex_patterns_json, platforms_json, time_slots_json,
    requires_code, mark_as_auth, tag_code, tag_value, score, confidence, source, is_primary, ttl_hours,
    current_version, approved_version, created_by, updated_by, submitted_by, submitted_at, reviewed_by, reviewed_at, review_comment,
    created_at, updated_at
FROM %s`+whereSQL+`
ORDER BY updated_at DESC, id DESC`, tagServiceTagRuleTable), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanTagRules(rows)
}

func (r *Repository) GetTagRule(ctx context.Context, id int64) (*domain.TagRule, error) {
	row := r.db.QueryRowContext(ctx, fmt.Sprintf(`
SELECT
    id, name, description, enabled, status, priority, match_mode,
    keywords_json, exclude_keywords_json, regex_patterns_json, platforms_json, time_slots_json,
    requires_code, mark_as_auth, tag_code, tag_value, score, confidence, source, is_primary, ttl_hours,
    current_version, approved_version, created_by, updated_by, submitted_by, submitted_at, reviewed_by, reviewed_at, review_comment,
    created_at, updated_at
FROM %s
WHERE id = ?`, tagServiceTagRuleTable), id)

	rule, err := scanTagRule(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return rule, nil
}

func (r *Repository) CreateTagRule(ctx context.Context, rule domain.TagRule, actor string) (*domain.TagRule, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	now := time.Now()
	keywordsJSON, excludeKeywordsJSON, regexPatternsJSON, platformsJSON, timeSlotsJSON, err := marshalRuleSlices(rule)
	if err != nil {
		return nil, err
	}

	result, err := tx.ExecContext(ctx, fmt.Sprintf(`
INSERT INTO %s(
    name, description, enabled, status, priority, match_mode, keywords_json, exclude_keywords_json, regex_patterns_json, platforms_json, time_slots_json,
    requires_code, mark_as_auth, tag_code, tag_value, score, confidence, source, is_primary, ttl_hours,
    current_version, approved_version, created_by, updated_by, submitted_by, submitted_at, reviewed_by, reviewed_at, review_comment, created_at, updated_at
)
VALUES (?, ?, ?, 'draft', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 0, ?, ?, NULL, NULL, NULL, NULL, NULL, ?, ?)`, tagServiceTagRuleTable),
		trimToLength(strings.TrimSpace(rule.Name), 128),
		nullableString(trimToLength(strings.TrimSpace(rule.Description), 255)),
		boolToInt(rule.Enabled),
		rule.Priority,
		rule.MatchMode,
		keywordsJSON,
		excludeKeywordsJSON,
		regexPatternsJSON,
		platformsJSON,
		timeSlotsJSON,
		boolToInt(rule.RequiresCode),
		boolToInt(rule.MarkAsAuth),
		rule.TagCode,
		rule.TagValue,
		rule.Score,
		rule.Confidence,
		trimToLength(strings.TrimSpace(rule.Source), 64),
		boolToInt(rule.IsPrimary),
		rule.TTLHours,
		nullableString(trimToLength(strings.TrimSpace(actor), 64)),
		nullableString(trimToLength(strings.TrimSpace(actor), 64)),
		now,
		now,
	)
	if err != nil {
		return nil, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}
	if err := insertTagRuleVersionTx(ctx, tx, id, 1, rule, "draft", actor, nil, nil, nil); err != nil {
		return nil, err
	}
	if err := logTagRuleAuditTx(ctx, tx, id, 1, "create", actor, "", "draft", "", map[string]any{
		"name":      rule.Name,
		"tag_code":  rule.TagCode,
		"tag_value": rule.TagValue,
		"enabled":   rule.Enabled,
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetTagRule(ctx, id)
}

func (r *Repository) UpdateTagRule(ctx context.Context, id int64, rule domain.TagRule, actor string) (*domain.TagRule, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var currentVersion int
	var previousStatus string
	err = tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT current_version, status FROM %s WHERE id = ?`, tagServiceTagRuleTable), id).Scan(&currentVersion, &previousStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	keywordsJSON, excludeKeywordsJSON, regexPatternsJSON, platformsJSON, timeSlotsJSON, err := marshalRuleSlices(rule)
	if err != nil {
		return nil, err
	}

	nextVersion := currentVersion + 1
	now := time.Now()
	result, err := tx.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET name = ?, description = ?, enabled = ?, status = 'draft', priority = ?, match_mode = ?, keywords_json = ?, exclude_keywords_json = ?, regex_patterns_json = ?, platforms_json = ?, time_slots_json = ?,
    requires_code = ?, mark_as_auth = ?, tag_code = ?, tag_value = ?, score = ?, confidence = ?, source = ?, is_primary = ?, ttl_hours = ?,
    current_version = ?, updated_by = ?, submitted_by = NULL, submitted_at = NULL, reviewed_by = NULL, reviewed_at = NULL, review_comment = NULL, updated_at = ?
WHERE id = ?`, tagServiceTagRuleTable),
		trimToLength(strings.TrimSpace(rule.Name), 128),
		nullableString(trimToLength(strings.TrimSpace(rule.Description), 255)),
		boolToInt(rule.Enabled),
		rule.Priority,
		rule.MatchMode,
		keywordsJSON,
		excludeKeywordsJSON,
		regexPatternsJSON,
		platformsJSON,
		timeSlotsJSON,
		boolToInt(rule.RequiresCode),
		boolToInt(rule.MarkAsAuth),
		rule.TagCode,
		rule.TagValue,
		rule.Score,
		rule.Confidence,
		trimToLength(strings.TrimSpace(rule.Source), 64),
		boolToInt(rule.IsPrimary),
		rule.TTLHours,
		nextVersion,
		nullableString(trimToLength(strings.TrimSpace(actor), 64)),
		now,
		id,
	)
	if err != nil {
		return nil, err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, nil
	}

	if err := insertTagRuleVersionTx(ctx, tx, id, nextVersion, rule, "draft", actor, nil, nil, nil); err != nil {
		return nil, err
	}
	if err := logTagRuleAuditTx(ctx, tx, id, nextVersion, "update", actor, previousStatus, "draft", "", map[string]any{
		"name":      rule.Name,
		"tag_code":  rule.TagCode,
		"tag_value": rule.TagValue,
		"enabled":   rule.Enabled,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetTagRule(ctx, id)
}

func (r *Repository) SubmitTagRule(ctx context.Context, id int64, actor string) (*domain.TagRule, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var currentVersion int
	var approvedVersion int
	var status string
	err = tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT current_version, approved_version, status FROM %s WHERE id = ?`, tagServiceTagRuleTable), id).Scan(&currentVersion, &approvedVersion, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if currentVersion == approvedVersion && normalizeRuleStatus(status) == "approved" {
		return nil, errors.New("no draft version to submit")
	}

	now := time.Now()
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET status = 'pending_review', submitted_by = ?, submitted_at = ?, reviewed_by = NULL, reviewed_at = NULL, review_comment = NULL, updated_by = ?, updated_at = ?
WHERE id = ?`, tagServiceTagRuleTable),
		nullableString(trimToLength(strings.TrimSpace(actor), 64)),
		now,
		nullableString(trimToLength(strings.TrimSpace(actor), 64)),
		now,
		id,
	); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET status = 'pending_review', submitted_by = ?, submitted_at = ?, reviewed_by = NULL, reviewed_at = NULL, review_comment = NULL
WHERE rule_id = ? AND version_no = ?`, tagServiceTagRuleVersionTable),
		nullableString(trimToLength(strings.TrimSpace(actor), 64)),
		now,
		id,
		currentVersion,
	); err != nil {
		return nil, err
	}

	if err := logTagRuleAuditTx(ctx, tx, id, currentVersion, "submit", actor, status, "pending_review", "", map[string]any{
		"current_version":  currentVersion,
		"approved_version": approvedVersion,
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetTagRule(ctx, id)
}

func (r *Repository) ApproveTagRule(ctx context.Context, id int64, actor, comment string) (*domain.TagRule, error) {
	return r.reviewTagRule(ctx, id, "approved", actor, comment)
}

func (r *Repository) RejectTagRule(ctx context.Context, id int64, actor, comment string) (*domain.TagRule, error) {
	return r.reviewTagRule(ctx, id, "rejected", actor, comment)
}

func (r *Repository) ListTagRuleVersions(ctx context.Context, id int64) ([]domain.TagRuleVersion, error) {
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT
    rule_id, version_no, name, description, enabled, status, priority, match_mode,
    keywords_json, exclude_keywords_json, regex_patterns_json, platforms_json, time_slots_json,
    requires_code, mark_as_auth, tag_code, tag_value, score, confidence, source, is_primary, ttl_hours,
    actor, submitted_by, submitted_at, reviewed_by, reviewed_at, review_comment, created_at
FROM %s
WHERE rule_id = ?
ORDER BY version_no DESC`, tagServiceTagRuleVersionTable), id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.TagRuleVersion, 0)
	for rows.Next() {
		item, err := scanTagRuleVersion(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, rows.Err()
}

func (r *Repository) GetTagRuleVersion(ctx context.Context, ruleID int64, version int) (*domain.TagRuleVersion, error) {
	row := r.db.QueryRowContext(ctx, fmt.Sprintf(`
SELECT
    rule_id, version_no, name, description, enabled, status, priority, match_mode,
    keywords_json, exclude_keywords_json, regex_patterns_json, platforms_json, time_slots_json,
    requires_code, mark_as_auth, tag_code, tag_value, score, confidence, source, is_primary, ttl_hours,
    actor, submitted_by, submitted_at, reviewed_by, reviewed_at, review_comment, created_at
FROM %s
WHERE rule_id = ? AND version_no = ?`, tagServiceTagRuleVersionTable), ruleID, version)

	item, err := scanTagRuleVersion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return item, nil
}

func (r *Repository) ArchiveTagRule(ctx context.Context, id int64, actor, comment string) (*domain.TagRule, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var currentVersion int
	var status string
	err = tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT current_version, status FROM %s WHERE id = ?`, tagServiceTagRuleTable), id).Scan(&currentVersion, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if normalizeRuleStatus(status) == "archived" {
		return nil, errors.New("tag rule is already archived")
	}

	now := time.Now()
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET status = 'archived', enabled = 0, approved_version = 0, updated_by = ?, review_comment = ?, reviewed_by = ?, reviewed_at = ?, updated_at = ?
WHERE id = ?`, tagServiceTagRuleTable),
		nullableString(trimToLength(strings.TrimSpace(actor), 64)),
		nullableString(trimToLength(strings.TrimSpace(comment), 255)),
		nullableString(trimToLength(strings.TrimSpace(actor), 64)),
		now,
		now,
		id,
	); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET status = CASE WHEN version_no = ? THEN 'archived' ELSE status END
WHERE rule_id = ?`, tagServiceTagRuleVersionTable), currentVersion, id); err != nil {
		return nil, err
	}

	if err := logTagRuleAuditTx(ctx, tx, id, currentVersion, "archive", actor, status, "archived", comment, map[string]any{
		"current_version": currentVersion,
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetTagRule(ctx, id)
}

func (r *Repository) RestoreTagRule(ctx context.Context, id int64, actor, comment string) (*domain.TagRule, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var currentVersion int
	var status string
	err = tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT current_version, status FROM %s WHERE id = ?`, tagServiceTagRuleTable), id).Scan(&currentVersion, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if normalizeRuleStatus(status) != "archived" {
		return nil, errors.New("tag rule is not archived")
	}

	version, err := getTagRuleVersionTx(ctx, tx, id, currentVersion)
	if err != nil {
		return nil, err
	}
	if version == nil {
		return nil, errors.New("tag rule version not found")
	}
	rule := tagRuleFromVersion(*version)
	rule.Enabled = version.Enabled

	nextVersion := currentVersion + 1
	if err := updateTagRuleDraftTx(ctx, tx, id, nextVersion, rule, actor); err != nil {
		return nil, err
	}
	if err := insertTagRuleVersionTx(ctx, tx, id, nextVersion, rule, "draft", actor, nil, nil, nil); err != nil {
		return nil, err
	}
	if err := logTagRuleAuditTx(ctx, tx, id, nextVersion, "restore", actor, status, "draft", comment, map[string]any{
		"from_version":         currentVersion,
		"restored_from_status": version.Status,
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetTagRule(ctx, id)
}

func (r *Repository) RollbackTagRuleVersion(ctx context.Context, id int64, sourceVersion int, actor, comment string) (*domain.TagRule, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var currentVersion int
	var status string
	err = tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT current_version, status FROM %s WHERE id = ?`, tagServiceTagRuleTable), id).Scan(&currentVersion, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	version, err := getTagRuleVersionTx(ctx, tx, id, sourceVersion)
	if err != nil {
		return nil, err
	}
	if version == nil {
		return nil, nil
	}

	rule := tagRuleFromVersion(*version)
	nextVersion := currentVersion + 1
	if err := updateTagRuleDraftTx(ctx, tx, id, nextVersion, rule, actor); err != nil {
		return nil, err
	}
	if err := insertTagRuleVersionTx(ctx, tx, id, nextVersion, rule, "draft", actor, nil, nil, nil); err != nil {
		return nil, err
	}
	if err := logTagRuleAuditTx(ctx, tx, id, nextVersion, "rollback", actor, status, "draft", comment, map[string]any{
		"rollback_from_version": sourceVersion,
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetTagRule(ctx, id)
}

func (r *Repository) ListTagRuleAuditLogs(ctx context.Context, request domain.TagRuleAuditListRequest) (*domain.TagRuleAuditListResponse, error) {
	filters := make([]string, 0, 5)
	args := make([]any, 0, 6)
	if request.RuleID > 0 {
		filters = append(filters, "rule_id = ?")
		args = append(args, request.RuleID)
	}
	if actor := strings.TrimSpace(request.Actor); actor != "" {
		filters = append(filters, "actor = ?")
		args = append(args, actor)
	}
	if action := normalizeRuleAction(request.Action); action != "" {
		filters = append(filters, "action = ?")
		args = append(args, action)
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
	if err := r.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT COUNT(1) FROM %s`, tagServiceTagRuleAuditTable)+whereSQL, args...).Scan(&total); err != nil {
		return nil, err
	}

	queryArgs := append(append([]any{}, args...), request.Size, (request.Page-1)*request.Size)
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT id, rule_id, version_no, action, actor, from_status, to_status, comment, payload_json, created_at
FROM %s`+whereSQL+`
ORDER BY created_at DESC, id DESC
LIMIT ? OFFSET ?`, tagServiceTagRuleAuditTable), queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.TagRuleAuditLog, 0)
	for rows.Next() {
		item, err := scanTagRuleAudit(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &domain.TagRuleAuditListResponse{
		Total: total,
		Page:  request.Page,
		Size:  request.Size,
		Items: items,
	}, nil
}

func (r *Repository) reviewTagRule(ctx context.Context, id int64, targetStatus, actor, comment string) (*domain.TagRule, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var currentVersion int
	var status string
	err = tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT current_version, status FROM %s WHERE id = ?`, tagServiceTagRuleTable), id).Scan(&currentVersion, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if normalizeRuleStatus(status) != "pending_review" {
		return nil, errors.New("tag rule is not pending review")
	}

	now := time.Now()
	if targetStatus == "approved" {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET status = ?, approved_version = ?, reviewed_by = ?, reviewed_at = ?, review_comment = ?, updated_by = ?, updated_at = ?
WHERE id = ?`, tagServiceTagRuleTable),
			targetStatus,
			currentVersion,
			nullableString(trimToLength(strings.TrimSpace(actor), 64)),
			now,
			nullableString(trimToLength(strings.TrimSpace(comment), 255)),
			nullableString(trimToLength(strings.TrimSpace(actor), 64)),
			now,
			id,
		); err != nil {
			return nil, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET status = ?, reviewed_by = ?, reviewed_at = ?, review_comment = ?, updated_by = ?, updated_at = ?
WHERE id = ?`, tagServiceTagRuleTable),
			targetStatus,
			nullableString(trimToLength(strings.TrimSpace(actor), 64)),
			now,
			nullableString(trimToLength(strings.TrimSpace(comment), 255)),
			nullableString(trimToLength(strings.TrimSpace(actor), 64)),
			now,
			id,
		); err != nil {
			return nil, err
		}
	}

	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET status = ?, reviewed_by = ?, reviewed_at = ?, review_comment = ?
WHERE rule_id = ? AND version_no = ?`, tagServiceTagRuleVersionTable),
		targetStatus,
		nullableString(trimToLength(strings.TrimSpace(actor), 64)),
		now,
		nullableString(trimToLength(strings.TrimSpace(comment), 255)),
		id,
		currentVersion,
	); err != nil {
		return nil, err
	}

	if err := logTagRuleAuditTx(ctx, tx, id, currentVersion, targetStatus, actor, status, targetStatus, comment, map[string]any{
		"current_version": currentVersion,
	}); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetTagRule(ctx, id)
}

func insertTagRuleVersionTx(ctx context.Context, tx *sql.Tx, ruleID int64, versionNo int, rule domain.TagRule, status, actor string, submittedAt, reviewedAt *time.Time, reviewComment *string) error {
	keywordsJSON, excludeKeywordsJSON, regexPatternsJSON, platformsJSON, timeSlotsJSON, err := marshalRuleSlices(rule)
	if err != nil {
		return err
	}

	var submittedBy any
	var reviewedBy any
	if submittedAt != nil {
		submittedBy = nullableString(trimToLength(strings.TrimSpace(actor), 64))
	}
	if reviewedAt != nil {
		reviewedBy = nullableString(trimToLength(strings.TrimSpace(actor), 64))
	}
	var reviewCommentValue any
	if reviewComment != nil {
		reviewCommentValue = nullableString(trimToLength(strings.TrimSpace(*reviewComment), 255))
	}

	_, err = tx.ExecContext(ctx, fmt.Sprintf(`
INSERT INTO %s(
    rule_id, version_no, name, description, enabled, status, priority, match_mode,
    keywords_json, exclude_keywords_json, regex_patterns_json, platforms_json, time_slots_json,
    requires_code, mark_as_auth, tag_code, tag_value, score, confidence, source, is_primary, ttl_hours,
    actor, submitted_by, submitted_at, reviewed_by, reviewed_at, review_comment, created_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, tagServiceTagRuleVersionTable),
		ruleID,
		versionNo,
		trimToLength(strings.TrimSpace(rule.Name), 128),
		nullableString(trimToLength(strings.TrimSpace(rule.Description), 255)),
		boolToInt(rule.Enabled),
		normalizeRuleStatus(status),
		rule.Priority,
		rule.MatchMode,
		keywordsJSON,
		excludeKeywordsJSON,
		regexPatternsJSON,
		platformsJSON,
		timeSlotsJSON,
		boolToInt(rule.RequiresCode),
		boolToInt(rule.MarkAsAuth),
		rule.TagCode,
		rule.TagValue,
		rule.Score,
		rule.Confidence,
		trimToLength(strings.TrimSpace(rule.Source), 64),
		boolToInt(rule.IsPrimary),
		rule.TTLHours,
		nullableString(trimToLength(strings.TrimSpace(actor), 64)),
		submittedBy,
		submittedAt,
		reviewedBy,
		reviewedAt,
		reviewCommentValue,
		time.Now(),
	)
	return err
}

func scanTagRules(rows *sql.Rows) ([]domain.TagRule, error) {
	items := make([]domain.TagRule, 0)
	for rows.Next() {
		rule, err := scanTagRule(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *rule)
	}
	return items, rows.Err()
}

type tagRuleScanner interface {
	Scan(dest ...any) error
}

func scanTagRule(scanner tagRuleScanner) (*domain.TagRule, error) {
	var rule domain.TagRule
	var description sql.NullString
	var enabled int
	var requiresCode int
	var markAsAuth int
	var isPrimary int
	var keywordsJSON []byte
	var excludeKeywordsJSON []byte
	var regexPatternsJSON []byte
	var platformsJSON []byte
	var timeSlotsJSON []byte
	var createdBy sql.NullString
	var updatedBy sql.NullString
	var submittedBy sql.NullString
	var submittedAt sql.NullTime
	var reviewedBy sql.NullString
	var reviewedAt sql.NullTime
	var reviewComment sql.NullString
	if err := scanner.Scan(
		&rule.ID,
		&rule.Name,
		&description,
		&enabled,
		&rule.Status,
		&rule.Priority,
		&rule.MatchMode,
		&keywordsJSON,
		&excludeKeywordsJSON,
		&regexPatternsJSON,
		&platformsJSON,
		&timeSlotsJSON,
		&requiresCode,
		&markAsAuth,
		&rule.TagCode,
		&rule.TagValue,
		&rule.Score,
		&rule.Confidence,
		&rule.Source,
		&isPrimary,
		&rule.TTLHours,
		&rule.CurrentVersion,
		&rule.ApprovedVersion,
		&createdBy,
		&updatedBy,
		&submittedBy,
		&submittedAt,
		&reviewedBy,
		&reviewedAt,
		&reviewComment,
		&rule.CreatedAt,
		&rule.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if description.Valid {
		rule.Description = description.String
	}
	rule.Enabled = enabled == 1
	rule.RequiresCode = requiresCode == 1
	rule.MarkAsAuth = markAsAuth == 1
	rule.IsPrimary = isPrimary == 1
	if createdBy.Valid {
		rule.CreatedBy = createdBy.String
	}
	if updatedBy.Valid {
		rule.UpdatedBy = updatedBy.String
	}
	if submittedBy.Valid {
		rule.SubmittedBy = submittedBy.String
	}
	if submittedAt.Valid {
		rule.SubmittedAt = &submittedAt.Time
	}
	if reviewedBy.Valid {
		rule.ReviewedBy = reviewedBy.String
	}
	if reviewedAt.Valid {
		rule.ReviewedAt = &reviewedAt.Time
	}
	if reviewComment.Valid {
		rule.ReviewComment = reviewComment.String
	}

	var err error
	if rule.Keywords, err = parseStringSlice(keywordsJSON); err != nil {
		return nil, err
	}
	if rule.ExcludeKeywords, err = parseStringSlice(excludeKeywordsJSON); err != nil {
		return nil, err
	}
	if rule.RegexPatterns, err = parseStringSlice(regexPatternsJSON); err != nil {
		return nil, err
	}
	if rule.Platforms, err = parseStringSlice(platformsJSON); err != nil {
		return nil, err
	}
	if rule.TimeSlots, err = parseStringSlice(timeSlotsJSON); err != nil {
		return nil, err
	}
	return &rule, nil
}

func scanTagRuleVersion(scanner tagRuleScanner) (*domain.TagRuleVersion, error) {
	var item domain.TagRuleVersion
	var description sql.NullString
	var enabled int
	var requiresCode int
	var markAsAuth int
	var isPrimary int
	var keywordsJSON []byte
	var excludeKeywordsJSON []byte
	var regexPatternsJSON []byte
	var platformsJSON []byte
	var timeSlotsJSON []byte
	var actor sql.NullString
	var submittedBy sql.NullString
	var submittedAt sql.NullTime
	var reviewedBy sql.NullString
	var reviewedAt sql.NullTime
	var reviewComment sql.NullString
	if err := scanner.Scan(
		&item.RuleID,
		&item.Version,
		&item.Name,
		&description,
		&enabled,
		&item.Status,
		&item.Priority,
		&item.MatchMode,
		&keywordsJSON,
		&excludeKeywordsJSON,
		&regexPatternsJSON,
		&platformsJSON,
		&timeSlotsJSON,
		&requiresCode,
		&markAsAuth,
		&item.TagCode,
		&item.TagValue,
		&item.Score,
		&item.Confidence,
		&item.Source,
		&isPrimary,
		&item.TTLHours,
		&actor,
		&submittedBy,
		&submittedAt,
		&reviewedBy,
		&reviewedAt,
		&reviewComment,
		&item.CreatedAt,
	); err != nil {
		return nil, err
	}
	if description.Valid {
		item.Description = description.String
	}
	item.Enabled = enabled == 1
	item.RequiresCode = requiresCode == 1
	item.MarkAsAuth = markAsAuth == 1
	item.IsPrimary = isPrimary == 1
	if actor.Valid {
		item.Actor = actor.String
	}
	if submittedBy.Valid {
		item.SubmittedBy = submittedBy.String
	}
	if submittedAt.Valid {
		item.SubmittedAt = &submittedAt.Time
	}
	if reviewedBy.Valid {
		item.ReviewedBy = reviewedBy.String
	}
	if reviewedAt.Valid {
		item.ReviewedAt = &reviewedAt.Time
	}
	if reviewComment.Valid {
		item.ReviewComment = reviewComment.String
	}

	var err error
	if item.Keywords, err = parseStringSlice(keywordsJSON); err != nil {
		return nil, err
	}
	if item.ExcludeKeywords, err = parseStringSlice(excludeKeywordsJSON); err != nil {
		return nil, err
	}
	if item.RegexPatterns, err = parseStringSlice(regexPatternsJSON); err != nil {
		return nil, err
	}
	if item.Platforms, err = parseStringSlice(platformsJSON); err != nil {
		return nil, err
	}
	if item.TimeSlots, err = parseStringSlice(timeSlotsJSON); err != nil {
		return nil, err
	}
	return &item, nil
}

func getTagRuleVersionTx(ctx context.Context, tx *sql.Tx, ruleID int64, version int) (*domain.TagRuleVersion, error) {
	row := tx.QueryRowContext(ctx, fmt.Sprintf(`
SELECT
    rule_id, version_no, name, description, enabled, status, priority, match_mode,
    keywords_json, exclude_keywords_json, regex_patterns_json, platforms_json, time_slots_json,
    requires_code, mark_as_auth, tag_code, tag_value, score, confidence, source, is_primary, ttl_hours,
    actor, submitted_by, submitted_at, reviewed_by, reviewed_at, review_comment, created_at
FROM %s
WHERE rule_id = ? AND version_no = ?`, tagServiceTagRuleVersionTable), ruleID, version)

	item, err := scanTagRuleVersion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return item, nil
}

func updateTagRuleDraftTx(ctx context.Context, tx *sql.Tx, id int64, nextVersion int, rule domain.TagRule, actor string) error {
	keywordsJSON, excludeKeywordsJSON, regexPatternsJSON, platformsJSON, timeSlotsJSON, err := marshalRuleSlices(rule)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, fmt.Sprintf(`
UPDATE %s
SET name = ?, description = ?, enabled = ?, status = 'draft', priority = ?, match_mode = ?, keywords_json = ?, exclude_keywords_json = ?, regex_patterns_json = ?, platforms_json = ?, time_slots_json = ?,
    requires_code = ?, mark_as_auth = ?, tag_code = ?, tag_value = ?, score = ?, confidence = ?, source = ?, is_primary = ?, ttl_hours = ?,
    current_version = ?, updated_by = ?, submitted_by = NULL, submitted_at = NULL, reviewed_by = NULL, reviewed_at = NULL, review_comment = NULL, updated_at = ?
WHERE id = ?`, tagServiceTagRuleTable),
		trimToLength(strings.TrimSpace(rule.Name), 128),
		nullableString(trimToLength(strings.TrimSpace(rule.Description), 255)),
		boolToInt(rule.Enabled),
		rule.Priority,
		rule.MatchMode,
		keywordsJSON,
		excludeKeywordsJSON,
		regexPatternsJSON,
		platformsJSON,
		timeSlotsJSON,
		boolToInt(rule.RequiresCode),
		boolToInt(rule.MarkAsAuth),
		rule.TagCode,
		rule.TagValue,
		rule.Score,
		rule.Confidence,
		trimToLength(strings.TrimSpace(rule.Source), 64),
		boolToInt(rule.IsPrimary),
		rule.TTLHours,
		nextVersion,
		nullableString(trimToLength(strings.TrimSpace(actor), 64)),
		time.Now(),
		id,
	)
	return err
}

func tagRuleFromVersion(version domain.TagRuleVersion) domain.TagRule {
	return domain.TagRule{
		Name:            version.Name,
		Description:     version.Description,
		Enabled:         version.Enabled,
		Priority:        version.Priority,
		MatchMode:       version.MatchMode,
		Keywords:        append([]string{}, version.Keywords...),
		ExcludeKeywords: append([]string{}, version.ExcludeKeywords...),
		RegexPatterns:   append([]string{}, version.RegexPatterns...),
		Platforms:       append([]string{}, version.Platforms...),
		TimeSlots:       append([]string{}, version.TimeSlots...),
		RequiresCode:    version.RequiresCode,
		MarkAsAuth:      version.MarkAsAuth,
		TagCode:         version.TagCode,
		TagValue:        version.TagValue,
		Score:           version.Score,
		Confidence:      version.Confidence,
		Source:          version.Source,
		IsPrimary:       version.IsPrimary,
		TTLHours:        version.TTLHours,
	}
}

func scanTagRuleAudit(scanner tagRuleScanner) (*domain.TagRuleAuditLog, error) {
	var item domain.TagRuleAuditLog
	var actor sql.NullString
	var fromStatus sql.NullString
	var toStatus sql.NullString
	var comment sql.NullString
	var payloadJSON []byte
	if err := scanner.Scan(
		&item.ID,
		&item.RuleID,
		&item.Version,
		&item.Action,
		&actor,
		&fromStatus,
		&toStatus,
		&comment,
		&payloadJSON,
		&item.CreatedAt,
	); err != nil {
		return nil, err
	}
	if actor.Valid {
		item.Actor = actor.String
	}
	if fromStatus.Valid {
		item.FromStatus = fromStatus.String
	}
	if toStatus.Valid {
		item.ToStatus = toStatus.String
	}
	if comment.Valid {
		item.Comment = comment.String
	}
	if len(payloadJSON) > 0 {
		item.Payload = string(payloadJSON)
	}
	return &item, nil
}

func logTagRuleAuditTx(ctx context.Context, tx *sql.Tx, ruleID int64, versionNo int, action, actor, fromStatus, toStatus, comment string, payload any) error {
	var payloadValue any
	if payload != nil {
		payloadJSON, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		payloadValue = payloadJSON
	}

	_, err := tx.ExecContext(ctx, fmt.Sprintf(`
INSERT INTO %s(rule_id, version_no, action, actor, from_status, to_status, comment, payload_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, tagServiceTagRuleAuditTable),
		ruleID,
		versionNo,
		normalizeRuleAction(action),
		nullableString(trimToLength(strings.TrimSpace(actor), 64)),
		nullableString(normalizeRuleStatus(fromStatus)),
		nullableString(normalizeRuleStatus(toStatus)),
		nullableString(trimToLength(strings.TrimSpace(comment), 255)),
		payloadValue,
		time.Now(),
	)
	return err
}

func marshalRuleSlices(rule domain.TagRule) ([]byte, []byte, []byte, []byte, []byte, error) {
	keywordsJSON, err := marshalStringSlice(rule.Keywords)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	excludeKeywordsJSON, err := marshalNullableStringSlice(rule.ExcludeKeywords)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	regexPatternsJSON, err := marshalNullableStringSlice(rule.RegexPatterns)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	platformsJSON, err := marshalNullableStringSlice(rule.Platforms)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	timeSlotsJSON, err := marshalNullableStringSlice(rule.TimeSlots)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	return keywordsJSON, excludeKeywordsJSON, regexPatternsJSON, platformsJSON, timeSlotsJSON, nil
}

func marshalStringSlice(values []string) ([]byte, error) {
	if len(values) == 0 {
		values = []string{}
	}
	return json.Marshal(values)
}

func marshalNullableStringSlice(values []string) ([]byte, error) {
	if len(values) == 0 {
		return nil, nil
	}
	return json.Marshal(values)
}

func parseStringSlice(payload []byte) ([]string, error) {
	if len(payload) == 0 {
		return nil, nil
	}
	var values []string
	if err := json.Unmarshal(payload, &values); err != nil {
		return nil, err
	}
	return values, nil
}

func tagServiceTagDefinitionTable() string {
	return "tag_service_tag_definition"
}

func normalizeRuleStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "draft":
		return "draft"
	case "pending_review":
		return "pending_review"
	case "approved":
		return "approved"
	case "rejected":
		return "rejected"
	case "archived":
		return "archived"
	default:
		return ""
	}
}

func normalizeRuleAction(action string) string {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "create":
		return "create"
	case "update":
		return "update"
	case "submit":
		return "submit"
	case "approved", "approve":
		return "approve"
	case "rejected", "reject":
		return "reject"
	case "archive", "archived":
		return "archive"
	case "restore", "restored":
		return "restore"
	case "rollback", "rolled_back":
		return "rollback"
	default:
		return ""
	}
}
