SET LOCAL lock_timeout = '3s';

ALTER TABLE activity ADD COLUMN reply_settled_basis bytea;
ALTER TABLE company_domain_disposition ADD COLUMN decided_at timestamptz;
ALTER TABLE standing_line ADD COLUMN retry_after timestamptz;

-- The locked batch supplies the domains it actually read, even if an
-- administrator verified another domain while the worker was running.
CREATE FUNCTION keep_reply_settled_with_basis(messages uuid[], settled timestamptz[], basis bytea)
RETURNS bigint LANGUAGE plpgsql AS $$
DECLARE
  moving text := current_setting('margince.last_activity_move', true);
  kept bigint;
BEGIN
  PERFORM set_config('margince.last_activity_move', 'on', true);
  UPDATE activity a
     SET reply_settled_at = s.at, reply_settled_basis = basis
    FROM unnest(messages, settled) AS s(id, at)
   WHERE a.id = s.id AND a.restricted_at IS NULL
     AND (a.reply_settled_at IS NULL OR a.reply_settled_basis IS DISTINCT FROM basis);
  GET DIAGNOSTICS kept = ROW_COUNT;
  PERFORM set_config('margince.last_activity_move', coalesce(moving, ''), true);
  RETURN kept;
END
$$;
