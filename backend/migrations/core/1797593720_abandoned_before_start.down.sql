-- Keep existing pre-start failures until retention removes them.
SET LOCAL lock_timeout = '3s';
ALTER TABLE ai_task_run
    DROP CONSTRAINT ai_task_run_queued_has_no_start,
    ADD CONSTRAINT ai_task_run_queued_has_no_start CHECK (
        (state = 'queued') = (started_at IS NULL)
    ) NOT VALID;
