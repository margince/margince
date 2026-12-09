-- A built-in deal role for a colleague who works on a deal without one of the
-- named jobs. Margince seats a colleague the deal's talk names in it. An
-- administrator who turns the role off turns that off too. A custom role that
-- already holds the label keeps it, and this one takes a longer label.
INSERT INTO record_role (key, label, record_types, assignee_kinds, sort_order, system, shipped_label, shipped_label_key)
SELECT 'deal_team',
       CASE WHEN EXISTS (SELECT 1 FROM record_role WHERE lower(btrim(label)) = 'on the deal')
            THEN 'On the deal (team)' ELSE 'On the deal' END,
       ARRAY['deal'], ARRAY['user'], 80, true, 'On the deal', 'recordRoles.builtin.deal_team'
ON CONFLICT DO NOTHING;
