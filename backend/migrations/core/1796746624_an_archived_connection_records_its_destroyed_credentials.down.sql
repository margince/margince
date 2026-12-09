-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

SET LOCAL lock_timeout = '3s';

DROP TRIGGER IF EXISTS trg_channel_connection_updated ON channel_connection;
CREATE TRIGGER trg_channel_connection_updated BEFORE UPDATE ON channel_connection
    FOR EACH ROW WHEN (((to_jsonb(old.*) - 'poll_offset'::text - 'last_polled_at'::text - 'last_update_at'::text - 'legal_entity_id'::text)
        IS DISTINCT FROM (to_jsonb(new.*) - 'poll_offset'::text - 'last_polled_at'::text - 'last_update_at'::text - 'legal_entity_id'::text)))
    EXECUTE FUNCTION set_updated_at_bump_version();

ALTER TABLE channel_connection DROP COLUMN IF EXISTS credentials_destroyed_at;
