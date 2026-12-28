SET LOCAL lock_timeout = '3s';
ALTER TABLE ai_task_run VALIDATE CONSTRAINT ai_task_run_queued_has_no_start;
