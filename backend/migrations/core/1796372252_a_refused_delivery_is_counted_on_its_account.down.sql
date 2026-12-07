SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_sync_state
    DROP COLUMN IF EXISTS last_refused_at,
    DROP COLUMN IF EXISTS refused_since,
    DROP COLUMN IF EXISTS refused_deliveries;
