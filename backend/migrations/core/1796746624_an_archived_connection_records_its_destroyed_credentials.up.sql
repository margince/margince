-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- A disconnect destroys the sealed credentials an archived connection names
-- after the archive commits. This records that the vault confirmed every delete,
-- so a sweep retries a delete that failed. NULL on a row archived before it
-- existed: a second delete of a ref already gone is a no-op.
SET LOCAL lock_timeout = '3s';

ALTER TABLE channel_connection ADD COLUMN credentials_destroyed_at timestamptz;

-- The mark is vault bookkeeping on an archived row, not an edit.
DROP TRIGGER IF EXISTS trg_channel_connection_updated ON channel_connection;
CREATE TRIGGER trg_channel_connection_updated BEFORE UPDATE ON channel_connection
    FOR EACH ROW WHEN (((to_jsonb(old.*) - 'poll_offset'::text - 'last_polled_at'::text - 'last_update_at'::text - 'legal_entity_id'::text - 'credentials_destroyed_at'::text)
        IS DISTINCT FROM (to_jsonb(new.*) - 'poll_offset'::text - 'last_polled_at'::text - 'last_update_at'::text - 'legal_entity_id'::text - 'credentials_destroyed_at'::text)))
    EXECUTE FUNCTION set_updated_at_bump_version();
