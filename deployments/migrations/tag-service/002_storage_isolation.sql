CREATE TABLE IF NOT EXISTS tag_service_tag_definition (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    code VARCHAR(64) NOT NULL UNIQUE,
    name VARCHAR(128) NOT NULL,
    category VARCHAR(64) NOT NULL,
    data_type VARCHAR(32) NOT NULL,
    cardinality VARCHAR(16) NOT NULL DEFAULT 'single',
    enabled TINYINT NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS tag_service_user_tag (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    user_id BIGINT NOT NULL,
    tag_code VARCHAR(64) NOT NULL,
    tag_value VARCHAR(128) NOT NULL,
    score DECIMAL(10,4) NOT NULL DEFAULT 0,
    confidence DECIMAL(5,4) NOT NULL DEFAULT 0,
    source VARCHAR(64) NOT NULL,
    version INT NOT NULL DEFAULT 1,
    is_primary TINYINT NOT NULL DEFAULT 0,
    expires_at DATETIME DEFAULT NULL,
    updated_at DATETIME NOT NULL,
    UNIQUE KEY uk_user_tag_value (user_id, tag_code, tag_value),
    KEY idx_user_tag_code (user_id, tag_code),
    KEY idx_tag_code_value (tag_code, tag_value)
);

CREATE TABLE IF NOT EXISTS tag_service_tag_evidence (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    user_id BIGINT NOT NULL,
    tag_code VARCHAR(64) NOT NULL,
    message_id BIGINT NOT NULL,
    evidence_excerpt VARCHAR(200) DEFAULT NULL,
    evidence_hash CHAR(64) DEFAULT NULL,
    evidence_time DATETIME NOT NULL,
    created_at DATETIME NOT NULL,
    UNIQUE KEY uk_tag_evidence (user_id, tag_code, message_id),
    KEY idx_user_tag (user_id, tag_code),
    KEY idx_message_id (message_id)
);

CREATE TABLE IF NOT EXISTS tag_service_user_message_daily_stat (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    user_id BIGINT NOT NULL,
    stat_date DATE NOT NULL,
    message_count INT NOT NULL DEFAULT 0,
    morning_count INT NOT NULL DEFAULT 0,
    afternoon_count INT NOT NULL DEFAULT 0,
    evening_count INT NOT NULL DEFAULT 0,
    night_count INT NOT NULL DEFAULT 0,
    auth_message_count INT NOT NULL DEFAULT 0,
    last_message_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    UNIQUE KEY uk_user_stat_date (user_id, stat_date)
);

CREATE TABLE IF NOT EXISTS tag_service_message_event (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    message_id BIGINT NOT NULL UNIQUE,
    user_id BIGINT NOT NULL,
    phone VARCHAR(32) NOT NULL,
    content TEXT NOT NULL,
    platform VARCHAR(64) NOT NULL,
    content_hash CHAR(64) NOT NULL,
    sent_at DATETIME NOT NULL,
    is_auth TINYINT NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL,
    KEY idx_user_sent_at (user_id, sent_at)
);

SET @migration_schema = DATABASE();

SET @copy_sql = IF(
    EXISTS (
        SELECT 1
        FROM information_schema.tables
        WHERE table_schema = @migration_schema AND table_name = 'tag_definition'
    ),
    'INSERT INTO tag_service_tag_definition (id, code, name, category, data_type, cardinality, enabled, created_at, updated_at)
     SELECT id, code, name, category, data_type, cardinality, enabled, created_at, updated_at
     FROM tag_definition
     ON DUPLICATE KEY UPDATE
        name = VALUES(name),
        category = VALUES(category),
        data_type = VALUES(data_type),
        cardinality = VALUES(cardinality),
        enabled = VALUES(enabled),
        updated_at = VALUES(updated_at)',
    'DO 0'
);
PREPARE stmt FROM @copy_sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @copy_sql = IF(
    EXISTS (
        SELECT 1
        FROM information_schema.tables
        WHERE table_schema = @migration_schema AND table_name = 'user_tag'
    ),
    'INSERT INTO tag_service_user_tag (id, user_id, tag_code, tag_value, score, confidence, source, version, is_primary, expires_at, updated_at)
     SELECT id, user_id, tag_code, tag_value, score, confidence, source, version, is_primary, expires_at, updated_at
     FROM user_tag
     ON DUPLICATE KEY UPDATE
        score = VALUES(score),
        confidence = VALUES(confidence),
        source = VALUES(source),
        version = VALUES(version),
        is_primary = VALUES(is_primary),
        expires_at = VALUES(expires_at),
        updated_at = VALUES(updated_at)',
    'DO 0'
);
PREPARE stmt FROM @copy_sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @copy_sql = IF(
    EXISTS (
        SELECT 1
        FROM information_schema.tables
        WHERE table_schema = @migration_schema AND table_name = 'tag_evidence'
    ),
    'INSERT INTO tag_service_tag_evidence (id, user_id, tag_code, message_id, evidence_excerpt, evidence_hash, evidence_time, created_at)
     SELECT id, user_id, tag_code, message_id, evidence_excerpt, evidence_hash, evidence_time, created_at
     FROM tag_evidence
     ON DUPLICATE KEY UPDATE
        evidence_excerpt = VALUES(evidence_excerpt),
        evidence_hash = VALUES(evidence_hash),
        evidence_time = VALUES(evidence_time),
        created_at = VALUES(created_at)',
    'DO 0'
);
PREPARE stmt FROM @copy_sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @copy_sql = IF(
    EXISTS (
        SELECT 1
        FROM information_schema.tables
        WHERE table_schema = @migration_schema AND table_name = 'user_message_daily_stat'
    ),
    'INSERT INTO tag_service_user_message_daily_stat (id, user_id, stat_date, message_count, morning_count, afternoon_count, evening_count, night_count, auth_message_count, last_message_at, created_at, updated_at)
     SELECT id, user_id, stat_date, message_count, morning_count, afternoon_count, evening_count, night_count, auth_message_count, last_message_at, created_at, updated_at
     FROM user_message_daily_stat
     ON DUPLICATE KEY UPDATE
        message_count = VALUES(message_count),
        morning_count = VALUES(morning_count),
        afternoon_count = VALUES(afternoon_count),
        evening_count = VALUES(evening_count),
        night_count = VALUES(night_count),
        auth_message_count = VALUES(auth_message_count),
        last_message_at = VALUES(last_message_at),
        updated_at = VALUES(updated_at)',
    'DO 0'
);
PREPARE stmt FROM @copy_sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @copy_sql = IF(
    EXISTS (
        SELECT 1
        FROM information_schema.tables
        WHERE table_schema = @migration_schema AND table_name = 'profile_message_event'
    ),
    'INSERT INTO tag_service_message_event (id, message_id, user_id, phone, content, platform, content_hash, sent_at, is_auth, created_at)
     SELECT id, message_id, user_id, phone, content, platform, content_hash, sent_at, is_auth, created_at
     FROM profile_message_event
     ON DUPLICATE KEY UPDATE
        user_id = VALUES(user_id),
        phone = VALUES(phone),
        content = VALUES(content),
        platform = VALUES(platform),
        content_hash = VALUES(content_hash),
        sent_at = VALUES(sent_at),
        is_auth = VALUES(is_auth),
        created_at = VALUES(created_at)',
    'DO 0'
);
PREPARE stmt FROM @copy_sql;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

INSERT INTO tag_service_tag_definition(code, name, category, data_type, cardinality, enabled, created_at, updated_at)
VALUES
('message_activity_level', '短信触达活跃度', 'behavior', 'string', 'single', 1, NOW(), NOW()),
('last_message_gap_days', '最近短信间隔天数', 'behavior', 'number', 'single', 1, NOW(), NOW()),
('dominant_time_slot', '主时间段', 'time', 'string', 'single', 1, NOW(), NOW()),
('biz_theme_ecommerce', '电商主题', 'theme', 'string', 'multi', 1, NOW(), NOW()),
('biz_theme_logistics', '物流主题', 'theme', 'string', 'multi', 1, NOW(), NOW()),
('biz_theme_finance', '金融主题', 'theme', 'string', 'multi', 1, NOW(), NOW()),
('intent_login', '登录意图', 'intent', 'bool', 'single', 1, NOW(), NOW()),
('intent_register', '注册意图', 'intent', 'bool', 'single', 1, NOW(), NOW()),
('intent_payment', '支付意图', 'intent', 'bool', 'single', 1, NOW(), NOW()),
('risk_high_verification_code_rate', '高频验证码风险', 'risk', 'bool', 'single', 1, NOW(), NOW()),
('journey_stage', '旅程阶段', 'journey', 'string', 'single', 1, NOW(), NOW())
ON DUPLICATE KEY UPDATE
    name = VALUES(name),
    category = VALUES(category),
    data_type = VALUES(data_type),
    cardinality = VALUES(cardinality),
    enabled = VALUES(enabled),
    updated_at = VALUES(updated_at);
