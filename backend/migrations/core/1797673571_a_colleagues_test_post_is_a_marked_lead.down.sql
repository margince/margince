SET LOCAL lock_timeout = '3s';

UPDATE lead SET disqualify_reason_id = NULL
 WHERE disqualify_reason_id IN (SELECT id FROM lead_disqualify_reason WHERE shipped_label_key = 'leadReasons.builtin.test_by_a_colleague');
DELETE FROM lead_disqualify_reason WHERE shipped_label_key = 'leadReasons.builtin.test_by_a_colleague';
ALTER TABLE lead DROP COLUMN colleague_test_at;
