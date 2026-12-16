-- pgmigrate:after-data-task core/1795744558_negative_counts
-- pgmigrate:after-no-row SELECT 1 FROM activity WHERE duration_seconds < 0 AND restricted_at IS NOT NULL
-- Validates the activity duration floor. The task clears every negative
-- duration it may write. A restricted activity keeps its own until the update
-- that lifts the restriction clears it, so the VALIDATE also waits for that.
SET LOCAL lock_timeout = '3s';

ALTER TABLE activity VALIDATE CONSTRAINT activity_duration_not_negative;
