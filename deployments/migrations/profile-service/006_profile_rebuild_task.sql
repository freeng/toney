CREATE TABLE IF NOT EXISTS profile_rebuild_task (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    actor VARCHAR(128) NOT NULL,
    scope VARCHAR(32) NOT NULL,
    status VARCHAR(16) NOT NULL,
    error_message VARCHAR(255) DEFAULT NULL,
    request_json JSON NOT NULL,
    user_ids_json JSON NOT NULL,
    requested_count INT NOT NULL DEFAULT 0,
    succeeded_count INT NOT NULL DEFAULT 0,
    failed_count INT NOT NULL DEFAULT 0,
    started_at DATETIME DEFAULT NULL,
    created_at DATETIME NOT NULL,
    completed_at DATETIME DEFAULT NULL,
    updated_at DATETIME NOT NULL,
    KEY idx_profile_rebuild_actor_created_at (actor, created_at),
    KEY idx_profile_rebuild_status_created_at (status, created_at),
    KEY idx_profile_rebuild_scope_created_at (scope, created_at)
);

CREATE TABLE IF NOT EXISTS profile_rebuild_task_item (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    task_id BIGINT NOT NULL,
    row_no INT NOT NULL,
    user_id BIGINT NOT NULL,
    status VARCHAR(16) NOT NULL,
    error_message VARCHAR(255) DEFAULT NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    UNIQUE KEY uk_profile_rebuild_task_row (task_id, row_no),
    UNIQUE KEY uk_profile_rebuild_task_user (task_id, user_id),
    KEY idx_profile_rebuild_task_status_row (task_id, status, row_no),
    KEY idx_profile_rebuild_task_user (task_id, user_id)
);
