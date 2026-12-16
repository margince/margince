-- pgmigrate:no-transaction
-- The restricted activities still holding a negative duration, which the
-- negative counts task may not write. The duration floor's VALIDATE waits until
-- none is left and asks at each migrate up, so a partial index keeps that cheap.
DROP INDEX CONCURRENTLY IF EXISTS idx_activity_held_negative_duration;
CREATE INDEX CONCURRENTLY idx_activity_held_negative_duration ON activity (id) WHERE duration_seconds < 0 AND restricted_at IS NOT NULL;
