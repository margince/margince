SET LOCAL lock_timeout = '3s';
DELETE FROM maskable_field WHERE object='deal' AND field='work_starts_on';
