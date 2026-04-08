CREATE TABLE IF NOT EXISTS tag_rebuild_task (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    actor VARCHAR(64) NOT NULL,
    scope VARCHAR(32) NOT NULL,
    status VARCHAR(16) NOT NULL,
    error_message VARCHAR(255) DEFAULT NULL,
    retry_count INT NOT NULL DEFAULT 0,
    request_json JSON NOT NULL,
    user_ids_json JSON NOT NULL,
    requested_count INT NOT NULL DEFAULT 0,
    succeeded_count INT NOT NULL DEFAULT 0,
    failed_count INT NOT NULL DEFAULT 0,
    started_at DATETIME DEFAULT NULL,
    created_at DATETIME NOT NULL,
    completed_at DATETIME DEFAULT NULL,
    updated_at DATETIME NOT NULL,
    KEY idx_tag_rebuild_task_status_updated (status, updated_at, id),
    KEY idx_tag_rebuild_task_actor_created (actor, created_at, id),
    KEY idx_tag_rebuild_task_scope_created (scope, created_at, id)
);

CREATE TABLE IF NOT EXISTS tag_rebuild_task_item (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    task_id BIGINT NOT NULL,
    row_no INT NOT NULL,
    user_id BIGINT NOT NULL,
    status VARCHAR(16) NOT NULL,
    error_message VARCHAR(255) DEFAULT NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    UNIQUE KEY uk_tag_rebuild_task_row (task_id, row_no),
    KEY idx_tag_rebuild_task_item_status (task_id, status, row_no),
    KEY idx_tag_rebuild_task_item_user (user_id),
    CONSTRAINT fk_tag_rebuild_task_item_task FOREIGN KEY (task_id) REFERENCES tag_rebuild_task(id) ON DELETE CASCADE
);
