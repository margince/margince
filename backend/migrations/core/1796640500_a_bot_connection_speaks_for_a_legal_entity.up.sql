-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- The legal entity a messaging connection speaks for, as capture_connection
-- names one for a mailbox. NULL follows the owner's entity, else the default.
SET LOCAL lock_timeout = '3s';

ALTER TABLE channel_connection
    ADD COLUMN legal_entity_id uuid REFERENCES legal_entity(id) ON DELETE RESTRICT;

-- A send resolves the bot's credential at one version and refuses a newer one.
-- The entity is no credential, so choosing it must not fail a send in flight.
DROP TRIGGER IF EXISTS trg_channel_connection_updated ON channel_connection;
CREATE TRIGGER trg_channel_connection_updated BEFORE UPDATE ON channel_connection
    FOR EACH ROW WHEN (((to_jsonb(old.*) - 'poll_offset'::text - 'last_polled_at'::text - 'last_update_at'::text - 'legal_entity_id'::text)
        IS DISTINCT FROM (to_jsonb(new.*) - 'poll_offset'::text - 'last_polled_at'::text - 'last_update_at'::text - 'legal_entity_id'::text)))
    EXECUTE FUNCTION set_updated_at_bump_version();
