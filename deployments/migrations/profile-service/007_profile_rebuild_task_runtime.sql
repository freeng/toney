ALTER TABLE profile_rebuild_task
    ADD COLUMN retry_count INT NOT NULL DEFAULT 0 AFTER error_message;

UPDATE profile_rebuild_task
SET retry_count = CASE
    WHEN status IN ('running', 'completed', 'failed') AND started_at IS NOT NULL THEN 1
    ELSE 0
END;

ALTER TABLE profile_rebuild_task
    ADD KEY idx_profile_rebuild_task_status_updated_at (status, updated_at),
    ADD KEY idx_profile_rebuild_task_status_started_at (status, started_at);
