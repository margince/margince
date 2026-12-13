-- Home is built at each read, so nothing keeps a reader's answer, and no
-- fence has an answer to end. The kept answers, the access fence, its pending
-- list and the record of each reader's last write go, with the triggers that
-- advanced the fence and the functions behind them.
SET LOCAL lock_timeout = '3s';

DO $$
DECLARE
  t record;
BEGIN
  FOR t IN
    SELECT c.oid::regclass AS tbl, g.tgname
      FROM pg_trigger g
      JOIN pg_class c ON c.oid = g.tgrelid
      JOIN pg_proc p ON p.oid = g.tgfoid
     WHERE NOT g.tgisinternal
       AND p.proname IN ('advance_home_read_fence', 'advance_home_read_fence_on_first_link', 'advance_home_receipt_fence')
  LOOP
    EXECUTE format('DROP TRIGGER %I ON %s', t.tgname, t.tbl);
  END LOOP;
END;
$$;

DROP TABLE home_read_cache;
DROP TABLE home_read_forgotten;
DROP TABLE home_read_fence_pending;
DROP TABLE home_read_fence;

DROP FUNCTION IF EXISTS advance_home_read_fence();
DROP FUNCTION IF EXISTS advance_home_read_fence_on_first_link();
DROP FUNCTION IF EXISTS advance_home_receipt_fence();
DROP FUNCTION IF EXISTS advance_home_read_fence_now(text);
DROP FUNCTION IF EXISTS commit_home_read_fence();
