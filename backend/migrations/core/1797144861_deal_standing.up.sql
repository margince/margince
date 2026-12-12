-- 1797144861: deal_standing.
SET LOCAL lock_timeout = '3s';

-- The stored standing of a deal: what Home shows as its one sentence source.
-- The compose layer computes it as the deal owner's seat and stores times, never
-- "today", so the state shown now is derived at read time. Every column is NULL
-- until the first recompute reaches the deal.
ALTER TABLE deal ADD COLUMN IF NOT EXISTS standing jsonb;
ALTER TABLE deal ADD COLUMN IF NOT EXISTS standing_state text;
ALTER TABLE deal ADD COLUMN IF NOT EXISTS standing_due_at timestamptz;
ALTER TABLE deal ADD COLUMN IF NOT EXISTS standing_due_has_time boolean;
ALTER TABLE deal ADD COLUMN IF NOT EXISTS standing_event_at timestamptz;
ALTER TABLE deal ADD COLUMN IF NOT EXISTS standing_version int;
ALTER TABLE deal ADD COLUMN IF NOT EXISTS standing_computed_at timestamptz;
-- The earliest later instant at which a rule that reads the clock would change
-- this standing: a booked meeting starting, a request ageing out of the current
-- horizon, a suggested time passing. The frequent sweep recomputes a deal once
-- the instant has come. NULL when nothing the standing rests on moves with time.
ALTER TABLE deal ADD COLUMN IF NOT EXISTS standing_boundary_at timestamptz;

-- A recompute writes only the standing columns. It is not a user's edit, so it
-- leaves version and updated_at alone, as an If-Match write against the deal
-- would otherwise fail with nothing changed. Every other update, one that
-- changes nothing included, bumps them as before. The two generated columns of
-- deal are left out of the comparison, because a BEFORE trigger sees them unset
-- in NEW. Every other table takes the unchanged path.
CREATE OR REPLACE FUNCTION set_updated_at_bump_version() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
  derived constant text[] := ARRAY['standing', 'standing_state', 'standing_due_at', 'standing_due_has_time',
                                   'standing_event_at', 'standing_version', 'standing_computed_at', 'standing_boundary_at'];
  generated constant text[] := ARRAY['priority_rank', 'search_tsv'];
BEGIN
  IF current_setting('margince.last_activity_move', true) = 'on' THEN
    RETURN NEW;
  END IF;
  IF TG_TABLE_NAME = 'deal'
     AND to_jsonb(OLD) - generated IS DISTINCT FROM to_jsonb(NEW) - generated
     AND to_jsonb(OLD) - generated - derived IS NOT DISTINCT FROM to_jsonb(NEW) - generated - derived THEN
    RETURN NEW;
  END IF;
  NEW.updated_at = now();
  NEW.version = OLD.version + 1;
  RETURN NEW;
END;
$$;
