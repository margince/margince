SET LOCAL lock_timeout = '3s';

ALTER TABLE channel_connection
    DROP COLUMN IF EXISTS last_update_at,
    DROP COLUMN IF EXISTS last_polled_at;

DROP TRIGGER IF EXISTS trg_channel_connection_updated ON channel_connection;
CREATE TRIGGER trg_channel_connection_updated BEFORE UPDATE ON channel_connection
    FOR EACH ROW WHEN (((to_jsonb(old.*) - 'poll_offset'::text) IS DISTINCT FROM (to_jsonb(new.*) - 'poll_offset'::text)))
    EXECUTE FUNCTION set_updated_at_bump_version();
