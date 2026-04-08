ALTER TABLE segment_task
    ADD COLUMN match_type VARCHAR(8) NOT NULL DEFAULT 'all' AFTER status,
    ADD COLUMN error_message VARCHAR(255) DEFAULT NULL AFTER match_type;

ALTER TABLE segment_task
    ADD KEY idx_status_completed_at (status, completed_at);
