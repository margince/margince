-- A built-in deal role for a colleague who works on a deal without one of the
-- named jobs. Margince seats a colleague the deal's talk names in it. An
-- administrator who turns the role off turns that off too.
INSERT INTO record_role (key, label, record_types, assignee_kinds, sort_order, system, shipped_label, shipped_label_key)
VALUES ('deal_team', 'On the deal', ARRAY['deal'], ARRAY['user'], 80, true, 'On the deal', 'recordRoles.builtin.deal_team')
ON CONFLICT (key) DO NOTHING;
