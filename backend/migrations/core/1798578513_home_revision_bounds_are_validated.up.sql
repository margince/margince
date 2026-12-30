SET LOCAL lock_timeout = '3s';

ALTER TABLE home_advice_revision VALIDATE CONSTRAINT home_advice_revision_safe;
ALTER TABLE home_layout VALIDATE CONSTRAINT home_layout_revision_safe;
ALTER TABLE mail_choice VALIDATE CONSTRAINT mail_choice_revision_safe;
