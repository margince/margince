-- The API timestamps inserts. Restore arrival before the first real message,
-- including conversations that promotion has moved to the new contact.
\set ON_ERROR_STOP on
BEGIN;
DO $$
BEGIN
 IF current_database() !~ '^margince_dev_fictional-demo-(en|de|vi)-[a-z0-9-]+$'
    OR (SELECT count(*) FROM lead) <> 800
    OR EXISTS (SELECT FROM lead WHERE email IS NULL OR email !~ '^[a-z]+[.][a-z]+@[a-z]+[.]example$'
               OR source_system IS DISTINCT FROM 'edition' OR source_id IS NULL OR source_id !~ '^lead[0-9]+$')
    OR (SELECT count(*) FROM lead WHERE source='import') <> 280 THEN
   RAISE EXCEPTION 'Requires the isolated fictional lead cohort';
 END IF;
END $$;
WITH first_mail AS (
 SELECT l.id, min(a.occurred_at) AS arrived, max(a.occurred_at) AS latest,
        min(a.occurred_at) FILTER (WHERE a.direction='outbound') AS replied
 FROM lead l JOIN activity_link x ON x.lead_id=l.id OR x.contact_id=l.promoted_contact_id
 JOIN activity a ON a.id=x.activity_id AND a.source_system='edition' AND a.kind='email'
 GROUP BY l.id
), arrivals AS (
 SELECT id, arrived, latest, replied FROM first_mail
 UNION ALL
 SELECT id, :'anchor'::date - (120 + substring(source_id FROM '^lead([0-9]+)')::int % 490) * interval '1 day', NULL, NULL
 FROM lead WHERE source='import' AND status='new'
)
UPDATE lead l SET created_at = a.arrived,
 promoted_at = CASE WHEN l.status='promoted' THEN a.latest + interval '1 hour' ELSE l.promoted_at END,
 archived_at = CASE WHEN l.status IN ('promoted','disqualified') THEN a.latest + interval '1 hour' ELSE l.archived_at END,
 updated_at = CASE WHEN l.status IN ('promoted','disqualified') THEN a.latest + interval '1 hour' ELSE l.updated_at END,
 first_response_at = CASE WHEN l.first_response_at=l.created_at THEN a.replied ELSE l.first_response_at END
FROM arrivals a WHERE a.id=l.id;
UPDATE contact c SET created_at=l.promoted_at
 FROM lead l WHERE l.status='promoted' AND c.id=l.promoted_contact_id;
-- Import cannot set the read-only message reference. Restore it only for
-- reply tasks whose buyer message is linked to the same deal.
UPDATE activity t SET source_activity_id=m.id
FROM (VALUES ('task710','email0'),('task712','email1128'),('task2','email1129'),
             ('task705','email1130'),('task706','email1131')) AS pair(task,mail)
JOIN activity m ON m.source_system='edition' AND m.source_id=pair.mail AND m.kind='email' AND m.direction='inbound'
JOIN activity_link buyer ON buyer.activity_id=m.id
JOIN activity_link seller ON seller.deal_id=buyer.deal_id
WHERE t.source_system='edition' AND t.source_id=pair.task AND t.kind='task'
 AND t.id=seller.activity_id AND t.source_activity_id IS NULL;
COMMIT;
