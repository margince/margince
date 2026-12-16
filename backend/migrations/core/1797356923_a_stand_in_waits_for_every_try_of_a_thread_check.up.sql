SET LOCAL lock_timeout = '3s';

CREATE OR REPLACE FUNCTION standin_for(p_activity uuid, p_member uuid) RETURNS uuid
LANGUAGE plpgsql STABLE SET search_path = pg_catalog, public AS $body$
DECLARE
    found_standin uuid;
BEGIN
    SELECT departed.mail_standin_user_id INTO found_standin
      FROM activity a
      JOIN capture_import ci ON ci.activity_id = a.id AND ci.user_id = p_member
      JOIN app_user departed ON departed.id = ci.user_id AND departed.status = 'deactivated'
       AND departed.removed_at IS NULL
      JOIN app_user standin ON standin.id = departed.mail_standin_user_id
       AND standin.status = 'active' AND standin.removed_at IS NULL
     WHERE a.id = p_activity AND (a.kind = 'email' AND EXISTS (SELECT 1 FROM activity_link standin_link WHERE standin_link.activity_id = a.id)
 AND a.audience_reason IS DISTINCT FROM 'no_record'
 AND NOT EXISTS (SELECT 1 FROM activity_link sender_link WHERE sender_link.activity_id = a.id
   AND sender_link.contact_id IS NOT NULL AND NOT (NOT EXISTS (
		SELECT 1 FROM contact_email pe
		  LEFT JOIN capture_pending_counterparty cp
		         ON cp.email = pe.email AND cp.owner_id = ci.user_id
		  LEFT JOIN capture_sender_override so
		         ON so.address = pe.email AND so.user_id = ci.user_id
		 WHERE pe.contact_id = sender_link.contact_id
		   AND pe.archived_at IS NULL
		   AND (so.decision IN ('keep_out', 'personal')
		     OR (so.decision IS DISTINCT FROM 'business'
		         AND cp.kind IN ('personal', 'advisor', 'newsletter', 'transactional', 'spam'))))
	  AND NOT EXISTS (SELECT 1 FROM contact mk
	                   WHERE mk.id = sender_link.contact_id AND NOT (mk.relationship_mark IS NULL))))
 AND ci.verdict_status IS DISTINCT FROM 'held_by_owner'
 AND ci.verdict_reason IS DISTINCT FROM 'counterparty'
 AND NOT ('counterparty' = ANY (coalesce(ci.verdict_reasons, '{}')))
 AND NOT EXISTS (SELECT 1 FROM capture_thread_verdict standin_verdict
 WHERE standin_verdict.user_id = ci.user_id AND standin_verdict.thread_key = a.thread_key AND (standin_verdict.status = 'held_by_owner'
   OR (standin_verdict.kind IS NOT NULL AND standin_verdict.kind NOT IN ('ordinary', 'legal', 'financial_corporate', 'security_incident', 'explicitly_confidential'))
   OR (standin_verdict.status = 'pending' AND standin_verdict.attempts < 5)))
 AND (ci.verdict_status IS DISTINCT FROM 'pending' OR EXISTS (SELECT 1 FROM capture_thread_verdict standin_verdict
 WHERE standin_verdict.user_id = ci.user_id AND standin_verdict.thread_key = a.thread_key))
 AND (ci.posture_at_import IS DISTINCT FROM 'held' OR EXISTS (SELECT 1 FROM capture_thread_verdict standin_verdict
 WHERE standin_verdict.user_id = ci.user_id AND standin_verdict.thread_key = a.thread_key
   AND standin_verdict.status IN ('cleared', 'held', 'unsure', 'shared_by_owner'))));
    RETURN found_standin;
END
$body$;
