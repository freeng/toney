ALTER TABLE profile_rebuild_task
    ADD COLUMN cancelled_count INT NOT NULL DEFAULT 0 AFTER failed_count;

UPDATE profile_rebuild_task
SET cancelled_count = 0;
