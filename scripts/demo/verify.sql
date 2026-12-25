\set ON_ERROR_STOP on
BEGIN READ ONLY;
WITH counts(name,actual,wanted) AS (
  VALUES
    ('companies',(SELECT count(*) FROM company WHERE source='api'),350),
    ('contacts',(SELECT count(*) FROM contact),1200),
    ('leads',(SELECT count(*) FROM lead),800),
    ('website',(SELECT count(*) FROM lead WHERE origin='website'),25),
    ('outbound',(SELECT count(*) FROM lead WHERE origin='cold_outreach'),120),
    ('converted',(SELECT count(*) FROM lead WHERE status='promoted'),150),
    ('old imports',(SELECT count(*) FROM lead WHERE source='import' AND created_at < :'anchor'::date - 60),280),
    ('tasks on old imports',(SELECT count(*) FROM lead
      JOIN activity_link l ON l.lead_id=lead.id JOIN activity a ON a.id=l.activity_id
      WHERE lead.source='import' AND a.kind='task' AND a.archived_at IS NULL),0),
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
