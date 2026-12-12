SET LOCAL lock_timeout = '3s';

CREATE OR REPLACE FUNCTION set_updated_at_bump_version() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  IF current_setting('margince.last_activity_move', true) = 'on' THEN
    RETURN NEW;
  END IF;
  NEW.updated_at = now();
  NEW.version = OLD.version + 1;
  RETURN NEW;
END;
$$;

ALTER TABLE deal DROP COLUMN IF EXISTS standing_boundary_at;
ALTER TABLE deal DROP COLUMN IF EXISTS standing_computed_at;
ALTER TABLE deal DROP COLUMN IF EXISTS standing_version;
ALTER TABLE deal DROP COLUMN IF EXISTS standing_event_at;
ALTER TABLE deal DROP COLUMN IF EXISTS standing_due_has_time;
ALTER TABLE deal DROP COLUMN IF EXISTS standing_due_at;
ALTER TABLE deal DROP COLUMN IF EXISTS standing_state;
ALTER TABLE deal DROP COLUMN IF EXISTS standing;
