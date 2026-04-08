CREATE TABLE IF NOT EXISTS tag_definition (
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

CREATE TABLE IF NOT EXISTS user_tag (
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

CREATE TABLE IF NOT EXISTS tag_evidence (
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

CREATE TABLE IF NOT EXISTS user_profile_snapshot (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    user_id BIGINT NOT NULL,
    profile_json JSON NOT NULL,
    profile_version BIGINT NOT NULL,
    is_latest TINYINT NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL,
    UNIQUE KEY uk_user_profile_version (user_id, profile_version),
    KEY idx_user_latest (user_id, is_latest)
);

CREATE TABLE IF NOT EXISTS user_message_daily_stat (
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

CREATE TABLE IF NOT EXISTS profile_message_event (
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

CREATE TABLE IF NOT EXISTS profile_query_audit_log (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    actor VARCHAR(128) NOT NULL,
    query_type VARCHAR(32) NOT NULL,
    user_id BIGINT NOT NULL,
    phone VARCHAR(32) DEFAULT NULL,
    created_at DATETIME NOT NULL,
    KEY idx_user_created_at (user_id, created_at)
);

INSERT INTO tag_definition(code, name, category, data_type, cardinality, enabled, created_at, updated_at)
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
ON DUPLICATE KEY UPDATE updated_at = VALUES(updated_at);
