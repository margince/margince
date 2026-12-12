SET LOCAL lock_timeout = '3s';
INSERT INTO maskable_field (object, field) VALUES ('deal','work_starts_on') ON CONFLICT DO NOTHING;
