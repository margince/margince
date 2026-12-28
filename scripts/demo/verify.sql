\set ON_ERROR_STOP on
BEGIN READ ONLY;
WITH counts(name,actual,wanted) AS (
  VALUES
    ('mail attributed to its seller',(SELECT count(*) FROM activity a
      JOIN app_user u ON u.id=a.source_author_id
      WHERE a.kind='email' AND a.source_system='edition'
        AND EXISTS (SELECT FROM activity_participant p WHERE p.activity_id=a.id
          AND p.role=CASE WHEN a.direction='outbound' THEN 'from' ELSE 'to' END AND p.address=u.email)
        AND EXISTS (SELECT FROM activity_participant p WHERE p.activity_id=a.id AND p.user_id=u.id)
        AND NOT EXISTS (SELECT FROM activity_participant p WHERE p.activity_id=a.id AND p.user_id<>u.id)),6000),
    ('meeting hosts',(SELECT count(*) FROM activity WHERE source_system IN ('edition','transcript')
      AND kind='meeting' AND host_user_id=source_author_id),450),
    ('seller participation',(SELECT count(*) FROM activity a
      WHERE a.source_system IN ('edition','transcript') AND a.kind IN ('message','call','meeting')
        AND EXISTS (SELECT FROM activity_participant p WHERE p.activity_id=a.id AND p.user_id=a.source_author_id)
        AND NOT EXISTS (SELECT FROM activity_participant p WHERE p.activity_id=a.id AND p.user_id<>a.source_author_id)),1500),
    ('historical checks still active',(SELECT count(*) FROM river_job j JOIN activity a
      ON j.args->>'activity_id'=a.id::text WHERE j.kind='standing_line_check'
      AND j.state NOT IN ('cancelled','completed','discarded') AND a.source_system IN ('edition','transcript')),0),
    ('companies',(SELECT count(*) FROM company WHERE source='api'),350),
    ('complete profiles',(SELECT count(*) FROM company c WHERE c.source='api' AND c.legal_name IS NOT NULL
      AND c.industry IS NOT NULL AND c.description IS NOT NULL AND c.address_city IS NOT NULL
      AND c.size_band IS NOT NULL AND (SELECT count(DISTINCT f.category) FROM company_fact f
        WHERE f.company_id=c.id AND f.category IN ('company','market','offering'))=3),350),
    ('logos',(SELECT count(DISTINCT logo_object_key) FROM company WHERE source='api'),350),
    ('distinct contact surnames',(SELECT count(DISTINCT lower(last_name)) FROM contact),1200),
    ('distinct mailboxes',(SELECT count(DISTINCT lower(email)) FROM (
       SELECT email FROM contact_email WHERE is_primary UNION ALL SELECT email FROM lead WHERE status<>'promoted'
    ) identities),1850),
    ('employers',(SELECT count(DISTINCT contact_id) FROM relationship WHERE company_id IS NOT NULL),1200),
    ('contacts with mail',(SELECT count(DISTINCT x.contact_id) FROM activity_link x JOIN activity a
      ON a.id=x.activity_id WHERE a.kind='email' AND a.source_system='edition'),1200),
    ('deals with mail',(SELECT count(DISTINCT x.deal_id) FROM activity_link x JOIN activity a
      ON a.id=x.activity_id WHERE a.kind='email' AND a.source_system='edition'),250),
    ('active and disqualified leads with mail',(SELECT count(DISTINCT x.lead_id) FROM activity_link x
      JOIN activity a ON a.id=x.activity_id JOIN lead l ON x.lead_id=l.id
      WHERE a.kind='email' AND a.source_system='edition' AND l.source<>'import'),370),
    ('website inquiries',(SELECT count(DISTINCT l.id) FROM lead l JOIN activity_link x ON x.lead_id=l.id
      JOIN activity a ON a.id=x.activity_id WHERE l.origin='website' AND a.kind='email'
      AND a.direction='inbound' AND length(trim(a.body))>0),25),
    ('contacts',(SELECT count(*) FROM contact),1200),
    ('leads',(SELECT count(*) FROM lead),800),
    ('website',(SELECT count(*) FROM lead WHERE origin='website'),25),
    ('outbound',(SELECT count(*) FROM lead WHERE origin='cold_outreach'),120),
    ('converted',(SELECT count(*) FROM lead WHERE status='promoted'),150),
    ('old imports',(SELECT count(*) FROM lead WHERE source='import' AND created_at < :'anchor'::date - 60),280),
    ('tasks on old imports',(SELECT count(*) FROM lead
      JOIN activity_link l ON l.lead_id=lead.id JOIN activity a ON a.id=l.activity_id
      WHERE lead.source='import' AND a.kind='task' AND a.archived_at IS NULL),0),
    ('linked prospects',(SELECT count(*) FROM lead WHERE company_id IS NOT NULL AND source='api'
      AND status NOT IN ('promoted','disqualified')),250),
    ('commercial briefs',(SELECT count(*) FROM deal WHERE length(description)>0),250),
    ('buyer teams',(SELECT count(DISTINCT deal_id) FROM relationship WHERE role='champion'),250),
    ('allocated deal totals',(SELECT count(*) FROM deal d WHERE d.amount_minor=(
      SELECT sum(amount_minor) FROM deal_product p WHERE p.deal_id=d.id)),250),
    ('buyer tasks with the original email',(SELECT count(*) FROM activity t
      JOIN activity m ON m.id=t.source_activity_id AND m.kind='email' AND m.direction='inbound'
      WHERE t.source_system='edition' AND t.kind='task' AND t.source_id IN ('task2','task705','task706','task710','task712')),5),
    ('open presenter tasks',(SELECT count(*) FROM activity a JOIN app_user u ON u.id=a.assignee_id
      WHERE a.source_system='edition' AND a.kind='task' AND NOT a.is_done
      AND u.email='admin@demo.test'),13),
    ('quote still due despite booked meeting',(SELECT count(*) FROM activity
      WHERE source_system='edition' AND source_id='task2' AND task_type='reply' AND NOT is_done),1),
    ('open',(SELECT count(*) FROM deal WHERE status='open'),75),
    ('won',(SELECT count(*) FROM deal WHERE status='won'),105),
    ('lost',(SELECT count(*) FROM deal WHERE status='lost'),70),
    ('projects',(SELECT count(*) FROM project),45),
    ('contracts',(SELECT count(*) FROM contract),65),
    ('offers',(SELECT count(*) FROM offer),120),
    ('rooms',(SELECT count(*) FROM deal_room),30),
    ('products',(SELECT count(*) FROM product),25),
    ('documents',(SELECT count(*) FROM attachment),350),
    ('ledger',(SELECT count(*) FROM finance_invoice),280),
    ('transcripts',(SELECT count(*) FROM activity WHERE source_system='transcript'),80)
  UNION ALL
  SELECT k,(SELECT count(*) FROM activity WHERE kind=k AND source_system IN ('edition','transcript')),n
  FROM (VALUES ('email',6000),('message',800),('meeting',450),('call',250),('task',716),('note',600)) a(k,n)
)
SELECT COALESCE(string_agg(name || ' ' || actual || '/' || wanted, ', ') FILTER (WHERE actual<>wanted),'') AS errors,
       bool_and(actual=wanted) AS complete FROM counts \gset
\if :complete
  \echo 'All edition counts match'
\else
  \echo :errors
  DO $$ BEGIN RAISE EXCEPTION 'Edition counts differ'; END $$;
\endif
COMMIT;
