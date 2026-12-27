-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- A deal's pause is read by everybody who reads the deal, so a stored zone this
-- database does not know must not fail that read. It falls back to the next
-- zone, as a reader's own day already does.
SET LOCAL lock_timeout = '3s';

CREATE FUNCTION known_time_zone(zone text) RETURNS text
    LANGUAGE plpgsql STABLE
    AS $$
BEGIN
  IF zone IS NULL OR zone = '' THEN
    RETURN NULL;
  END IF;
  PERFORM now() AT TIME ZONE zone;
  RETURN zone;
EXCEPTION WHEN invalid_parameter_value THEN
  RETURN NULL;
END
$$;
GRANT EXECUTE ON FUNCTION known_time_zone(text) TO margince_app;

-- The end of a deal's pause: the start of its wait_until day in the owner's own
-- zone, the installation's when the owner has none this database knows.
CREATE OR REPLACE FUNCTION deal_pause_ends_at(d deal) RETURNS timestamptz
    LANGUAGE sql STABLE
    AS $$
  SELECT LEAST(
      p.midnight,
      CASE WHEN ((p.midnight - interval '1 hour') AT TIME ZONE p.zone)::date = d.wait_until::date
           THEN p.midnight - interval '1 hour' END,
      CASE WHEN ((p.midnight - interval '30 minutes') AT TIME ZONE p.zone)::date = d.wait_until::date
           THEN p.midnight - interval '30 minutes' END)
    FROM (SELECT z.zone, d.wait_until::timestamp AT TIME ZONE z.zone AS midnight
            FROM (SELECT COALESCE(
                    known_time_zone((SELECT pause_owner.timezone FROM app_user pause_owner WHERE pause_owner.id = d.owner_id)),
                    known_time_zone((SELECT st.value #>> '{}' FROM setting st WHERE st.key = 'installation.timezone')),
                    'UTC') AS zone) z) p
$$;
