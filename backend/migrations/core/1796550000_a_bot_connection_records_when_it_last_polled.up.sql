-- The bot's poll loop records each successful getUpdates and the last update it
-- saw, so a stopped worker shows on the bot row. The bot has no seat, so
-- capture_sync_state, which is keyed by seat, cannot carry it.
SET LOCAL lock_timeout = '3s';

ALTER TABLE channel_connection
    ADD COLUMN IF NOT EXISTS last_polled_at timestamptz,
    ADD COLUMN IF NOT EXISTS last_update_at timestamptz;

-- A poll writes these every tick; they must not bump the version an edit's
-- optimistic check compares, as poll_offset does not.
DROP TRIGGER IF EXISTS trg_channel_connection_updated ON channel_connection;
CREATE TRIGGER trg_channel_connection_updated BEFORE UPDATE ON channel_connection
    FOR EACH ROW WHEN (((to_jsonb(old.*) - 'poll_offset'::text - 'last_polled_at'::text - 'last_update_at'::text)
        IS DISTINCT FROM (to_jsonb(new.*) - 'poll_offset'::text - 'last_polled_at'::text - 'last_update_at'::text)))
    EXECUTE FUNCTION set_updated_at_bump_version();
