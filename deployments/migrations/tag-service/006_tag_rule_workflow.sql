ALTER TABLE tag_service_tag_rule
    ADD COLUMN status VARCHAR(32) NOT NULL DEFAULT 'approved' AFTER enabled,
    ADD COLUMN current_version INT NOT NULL DEFAULT 1 AFTER ttl_hours,
    ADD COLUMN approved_version INT NOT NULL DEFAULT 1 AFTER current_version,
    ADD COLUMN created_by VARCHAR(64) DEFAULT NULL AFTER approved_version,
    ADD COLUMN updated_by VARCHAR(64) DEFAULT NULL AFTER created_by,
    ADD COLUMN submitted_by VARCHAR(64) DEFAULT NULL AFTER updated_by,
    ADD COLUMN submitted_at DATETIME DEFAULT NULL AFTER submitted_by,
    ADD COLUMN reviewed_by VARCHAR(64) DEFAULT NULL AFTER submitted_at,
    ADD COLUMN reviewed_at DATETIME DEFAULT NULL AFTER reviewed_by,
    ADD COLUMN review_comment VARCHAR(255) DEFAULT NULL AFTER reviewed_at;

CREATE TABLE IF NOT EXISTS tag_service_tag_rule_version (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    rule_id BIGINT NOT NULL,
    version_no INT NOT NULL,
    name VARCHAR(128) NOT NULL,
    description VARCHAR(255) DEFAULT NULL,
    enabled TINYINT NOT NULL DEFAULT 1,
    status VARCHAR(32) NOT NULL DEFAULT 'draft',
    priority INT NOT NULL DEFAULT 100,
    match_mode VARCHAR(16) NOT NULL DEFAULT 'any',
    keywords_json JSON NOT NULL,
    exclude_keywords_json JSON DEFAULT NULL,
    regex_patterns_json JSON DEFAULT NULL,
    platforms_json JSON DEFAULT NULL,
    time_slots_json JSON DEFAULT NULL,
    requires_code TINYINT NOT NULL DEFAULT 0,
    mark_as_auth TINYINT NOT NULL DEFAULT 0,
    tag_code VARCHAR(64) NOT NULL,
    tag_value VARCHAR(128) NOT NULL,
    score DECIMAL(10,4) NOT NULL DEFAULT 0.9,
    confidence DECIMAL(5,4) NOT NULL DEFAULT 0.8,
    source VARCHAR(64) NOT NULL DEFAULT 'rule_center',
    is_primary TINYINT NOT NULL DEFAULT 0,
    ttl_hours INT NOT NULL DEFAULT 720,
    actor VARCHAR(64) DEFAULT NULL,
    submitted_by VARCHAR(64) DEFAULT NULL,
    submitted_at DATETIME DEFAULT NULL,
    reviewed_by VARCHAR(64) DEFAULT NULL,
    reviewed_at DATETIME DEFAULT NULL,
    review_comment VARCHAR(255) DEFAULT NULL,
    created_at DATETIME NOT NULL,
    UNIQUE KEY uk_rule_version (rule_id, version_no),
    KEY idx_rule_version_status (rule_id, status, version_no),
    KEY idx_rule_version_tag_code (tag_code, enabled, status)
);

UPDATE tag_service_tag_rule
SET status = CASE
        WHEN enabled = 1 THEN 'approved'
        ELSE 'draft'
    END,
    current_version = CASE WHEN current_version <= 0 THEN 1 ELSE current_version END,
    approved_version = CASE
        WHEN enabled = 1 AND approved_version <= 0 THEN current_version
        WHEN enabled = 0 AND approved_version < 0 THEN 0
        ELSE approved_version
    END
WHERE status IS NULL
   OR status = ''
   OR current_version <= 0
   OR approved_version < 0;

INSERT INTO tag_service_tag_rule_version(
    rule_id, version_no, name, description, enabled, status, priority, match_mode,
    keywords_json, exclude_keywords_json, regex_patterns_json, platforms_json, time_slots_json,
    requires_code, mark_as_auth, tag_code, tag_value, score, confidence, source, is_primary, ttl_hours,
    actor, submitted_by, submitted_at, reviewed_by, reviewed_at, review_comment, created_at
)
SELECT
    r.id,
    CASE WHEN r.current_version <= 0 THEN 1 ELSE r.current_version END,
    r.name,
    r.description,
    r.enabled,
    CASE
        WHEN r.status IS NULL OR r.status = '' THEN CASE WHEN r.enabled = 1 THEN 'approved' ELSE 'draft' END
        ELSE r.status
    END,
    r.priority,
    r.match_mode,
    r.keywords_json,
    r.exclude_keywords_json,
    r.regex_patterns_json,
    r.platforms_json,
    r.time_slots_json,
    r.requires_code,
    r.mark_as_auth,
    r.tag_code,
    r.tag_value,
    r.score,
    r.confidence,
    r.source,
    r.is_primary,
    r.ttl_hours,
    COALESCE(r.updated_by, r.created_by),
    r.submitted_by,
    r.submitted_at,
    r.reviewed_by,
    r.reviewed_at,
    r.review_comment,
    r.updated_at
FROM tag_service_tag_rule r
LEFT JOIN tag_service_tag_rule_version v
    ON v.rule_id = r.id AND v.version_no = CASE WHEN r.current_version <= 0 THEN 1 ELSE r.current_version END
WHERE v.id IS NULL;
