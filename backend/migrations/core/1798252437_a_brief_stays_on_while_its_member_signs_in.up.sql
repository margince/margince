SET LOCAL lock_timeout = '3s';
-- True when the passport ended together with the member's old password or
-- sign-in address, and not because somebody ended this passport itself.
ALTER TABLE passport ADD COLUMN revoked_with_credentials boolean NOT NULL DEFAULT false;
-- When the member was last told that this preparation stopped. A later stop is told again.
ALTER TABLE agent_standing_grant ADD COLUMN stop_told_at timestamptz;

-- A member who left keeps no standing yes, so nothing starts if the seat is given
-- back. Neither does a member who ended the passport themselves: that was their no.
WITH ended AS (
    UPDATE agent_standing_grant g
       SET state = 'declined', passport_id = NULL, defaulted = false
      FROM (SELECT s.id, s.agent_spec, s.passport_id FROM agent_standing_grant s
              JOIN app_user u ON u.id = s.user_id
             WHERE s.state = 'granted'
               AND (NOT (u.status = 'active' AND u.archived_at IS NULL)
                    OR EXISTS (SELECT 1 FROM audit_log a
                                WHERE a.entity_type = 'passport' AND a.entity_id = s.passport_id
                                  AND a.action = 'archive' AND a.actor_id = 'human:' || s.user_id::text))
             FOR UPDATE OF s) before
     WHERE g.id = before.id
    RETURNING g.id, before.agent_spec, before.passport_id
)
INSERT INTO audit_log (actor_type, actor_id, action, entity_type, entity_id, before, after)
SELECT 'system', 'migration', 'update', 'agent_standing_grant', id,
       jsonb_build_object('agent_spec', agent_spec, 'state', 'granted', 'passport_id', passport_id),
       jsonb_build_object('agent_spec', agent_spec, 'state', 'declined')
  FROM ended;

-- A password or address change left no audit row for each passport it ended.
-- Ending one passport did, and so did turning its member away.
UPDATE passport p
   SET revoked_with_credentials = true
  FROM agent_standing_grant g
 WHERE g.passport_id = p.id AND g.state = 'granted' AND p.revoked_at IS NOT NULL
   AND NOT EXISTS (SELECT 1 FROM audit_log a
                    WHERE a.entity_type = 'passport' AND a.entity_id = p.id AND a.action = 'archive')
   AND NOT EXISTS (SELECT 1 FROM audit_log a
                    WHERE a.entity_type = 'user' AND a.entity_id = p.on_behalf_of
                      AND a.occurred_at >= p.created_at AND a.after ->> 'status' = 'deactivated');

-- A member who is signed in now keeps their preparation until a week after that
-- sign-in can last. From then on each sign-in renews it. 90 days is the most a
-- passport may be given.
UPDATE passport p
   SET expires_at = greatest(p.expires_at, least(open_session.ends_at + interval '7 days', now() + interval '90 days'))
  FROM agent_standing_grant g
  JOIN (SELECT user_id, max(expires_at) AS ends_at
          FROM session
         WHERE revoked_at IS NULL AND expires_at > now() AND idle_expires_at > now()
         GROUP BY user_id) AS open_session ON open_session.user_id = g.user_id
 WHERE g.passport_id = p.id AND g.state = 'granted'
   AND p.revoked_at IS NULL AND p.expires_at > now();
