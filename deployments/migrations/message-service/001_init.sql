CREATE TABLE IF NOT EXISTS sms_message (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    user_id BIGINT NOT NULL,
    phone VARCHAR(32) NOT NULL,
    content TEXT NOT NULL,
    sent_at DATETIME NOT NULL,
    biz_type VARCHAR(64) DEFAULT NULL,
    dedup_key CHAR(64) NOT NULL,
    created_at DATETIME NOT NULL,
    UNIQUE KEY uk_dedup_key (dedup_key),
    KEY idx_user_sent_at (user_id, sent_at),
    KEY idx_phone_sent_at (phone, sent_at),
    KEY idx_biz_type_sent_at (biz_type, sent_at)
);

CREATE TABLE IF NOT EXISTS sms_message_import_log (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    dedup_key CHAR(64) NOT NULL,
    phone VARCHAR(32) NOT NULL,
    status VARCHAR(32) NOT NULL,
    error_message VARCHAR(255) DEFAULT NULL,
    created_at DATETIME NOT NULL,
    KEY idx_phone_created_at (phone, created_at),
    KEY idx_dedup_key (dedup_key)
);
