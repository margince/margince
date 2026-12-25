-- The API stamps creation time at insertion. Restore historical input times
-- only for imported records in an isolated, newly created demo database.
\set ON_ERROR_STOP on
BEGIN;
DO $$
BEGIN
 IF current_database() !~ '^margince_dev_fictional-demo-(en|de|vi)-[a-z0-9-]+$'
    OR (SELECT count(*) FROM lead) <> 800
    OR EXISTS (SELECT FROM lead WHERE email IS NULL OR email !~ '^lead[0-9]+@[a-z]+[.]example$')
    OR (SELECT count(*) FROM lead WHERE source='import') <> 280 THEN
   RAISE EXCEPTION 'Requires the isolated fictional lead cohort';
 END IF;
END $$;
UPDATE lead SET created_at = :'anchor'::date - (120 + substring(email FROM '^lead([0-9]+)')::int % 490) * interval '1 day'
 WHERE source='import' AND status='new' AND version=1;
COMMIT;
