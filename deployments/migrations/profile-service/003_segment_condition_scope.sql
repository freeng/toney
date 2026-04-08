ALTER TABLE segment_task_condition
    ADD COLUMN scope VARCHAR(16) NOT NULL DEFAULT 'tag' AFTER seq_no;
