-- A website form post sent with a colleague's own address becomes a lead marked
-- as a test. The mark keeps it out of every list of work, and a daily pass
-- closes it with the built-in reason below a week after the post.
SET LOCAL lock_timeout = '3s';

ALTER TABLE lead ADD COLUMN colleague_test_at timestamptz;

-- The built-in reason is found by its shipped key, never by its label. A reason
-- an administrator made with the same wording stays theirs, so the built-in one
-- then takes a distinct label. It starts active, because the sweep needs it.
INSERT INTO lead_disqualify_reason (label, sort_order, active, system, version, shipped_label, shipped_label_key)
SELECT CASE WHEN EXISTS (SELECT 1 FROM lead_disqualify_reason WHERE lower(btrim(label)) = 'test by a colleague')
            THEN 'Test by a colleague (built-in)' ELSE 'Test by a colleague' END,
       90, true, true, 1, 'Test by a colleague', 'leadReasons.builtin.test_by_a_colleague'
 WHERE NOT EXISTS (SELECT 1 FROM lead_disqualify_reason WHERE shipped_label_key = 'leadReasons.builtin.test_by_a_colleague');
