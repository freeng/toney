ALTER TABLE segment_task
    ADD COLUMN retry_count INT NOT NULL DEFAULT 0 AFTER error_message,
    ADD COLUMN started_at DATETIME DEFAULT NULL AFTER page_size,
    ADD COLUMN updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP AFTER completed_at;

UPDATE segment_task
SET retry_count = CASE WHEN status IN ('running', 'completed', 'failed') THEN 1 ELSE 0 END,
    started_at = CASE WHEN status IN ('running', 'completed', 'failed') THEN created_at ELSE NULL END,
    updated_at = COALESCE(completed_at, created_at);

ALTER TABLE segment_task
    ADD KEY idx_status_updated_at (status, updated_at);
