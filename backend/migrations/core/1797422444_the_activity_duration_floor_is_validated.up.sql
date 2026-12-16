-- pgmigrate:after-data-task core/1795744558_negative_counts
-- pgmigrate:after-no-row SELECT 1 FROM activity WHERE duration_seconds < 0 AND restricted_at IS NOT NULL
-- The task passes a restricted activity, whose negative duration goes only
-- when the update lifting its restriction clears it. So this waits for both.
SET LOCAL lock_timeout = '3s';

ALTER TABLE activity VALIDATE CONSTRAINT activity_duration_not_negative;
