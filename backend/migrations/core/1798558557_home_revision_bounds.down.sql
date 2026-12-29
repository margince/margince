SET LOCAL lock_timeout = '3s';

DROP TRIGGER home_day_version_passport ON passport;
DROP FUNCTION home_day_version_passport();
ALTER TABLE mail_choice DROP CONSTRAINT mail_choice_revision_safe;
ALTER TABLE home_layout DROP CONSTRAINT home_layout_revision_safe;
ALTER TABLE home_advice_revision DROP CONSTRAINT home_advice_revision_safe, ALTER COLUMN id DROP DEFAULT;
