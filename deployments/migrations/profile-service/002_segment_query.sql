CREATE TABLE IF NOT EXISTS segment_task (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    actor VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL,
    query_json JSON NOT NULL,
    total_hits INT NOT NULL DEFAULT 0,
    returned_hits INT NOT NULL DEFAULT 0,
    page_no INT NOT NULL,
    page_size INT NOT NULL,
    created_at DATETIME NOT NULL,
    completed_at DATETIME DEFAULT NULL,
    KEY idx_actor_created_at (actor, created_at),
    KEY idx_status_created_at (status, created_at)
);

CREATE TABLE IF NOT EXISTS segment_task_condition (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    task_id BIGINT NOT NULL,
    seq_no INT NOT NULL,
    tag_code VARCHAR(64) NOT NULL,
    op VARCHAR(16) NOT NULL,
    value_text VARCHAR(255) DEFAULT NULL,
    values_json JSON DEFAULT NULL,
    created_at DATETIME NOT NULL,
    UNIQUE KEY uk_task_seq (task_id, seq_no),
    KEY idx_task_id (task_id)
);

CREATE TABLE IF NOT EXISTS segment_result (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    task_id BIGINT NOT NULL,
    row_no INT NOT NULL,
    user_id BIGINT NOT NULL,
    phone_masked VARCHAR(32) NOT NULL,
    profile_json JSON NOT NULL,
    created_at DATETIME NOT NULL,
    UNIQUE KEY uk_task_row (task_id, row_no),
    KEY idx_task_id (task_id),
    KEY idx_user_id (user_id)
);
