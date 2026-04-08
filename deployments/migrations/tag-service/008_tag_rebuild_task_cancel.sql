ALTER TABLE tag_rebuild_task
ADD COLUMN cancelled_count INT NOT NULL DEFAULT 0 AFTER failed_count;
