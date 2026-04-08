CREATE TABLE IF NOT EXISTS tag_service_tag_rule_audit_log (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    rule_id BIGINT NOT NULL,
    version_no INT NOT NULL DEFAULT 0,
    action VARCHAR(32) NOT NULL,
    actor VARCHAR(64) DEFAULT NULL,
    from_status VARCHAR(32) DEFAULT NULL,
    to_status VARCHAR(32) DEFAULT NULL,
    comment VARCHAR(255) DEFAULT NULL,
    payload_json JSON DEFAULT NULL,
    created_at DATETIME NOT NULL,
    KEY idx_rule_audit_rule_id (rule_id, created_at DESC),
    KEY idx_rule_audit_actor (actor, created_at DESC),
    KEY idx_rule_audit_action (action, created_at DESC)
);
