SET LOCAL lock_timeout = '3s';

-- A sentence can quote private mail. Keep the empty relation for upgrades
-- that still have a language conversion pending.
TRUNCATE TABLE deal_advice;

-- River creates its tables on first use. Keep finished jobs for audit.
DO $$
BEGIN
  IF to_regclass('public.river_job') IS NOT NULL THEN
    DELETE FROM river_job
     WHERE kind IN ('home_advice_rewrite', 'home_advice_catchup')
       AND state NOT IN ('completed', 'discarded', 'cancelled');
  END IF;
END
$$;
