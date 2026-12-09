SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_sync_state
    DROP COLUMN IF EXISTS held_for_approval;
