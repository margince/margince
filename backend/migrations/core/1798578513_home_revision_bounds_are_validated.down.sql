-- Postgres cannot un-validate a constraint, so each is dropped and added back NOT VALID.
SET LOCAL lock_timeout = '3s';

ALTER TABLE mail_choice
    DROP CONSTRAINT mail_choice_revision_safe,
    ADD CONSTRAINT mail_choice_revision_safe CHECK (revision BETWEEN -9007199254740991 AND 9007199254740991) NOT VALID;

ALTER TABLE home_layout
    DROP CONSTRAINT home_layout_revision_safe,
    ADD CONSTRAINT home_layout_revision_safe CHECK (revision BETWEEN -9007199254740991 AND 9007199254740991) NOT VALID;

ALTER TABLE home_advice_revision
    DROP CONSTRAINT home_advice_revision_safe,
    ADD CONSTRAINT home_advice_revision_safe CHECK (revision BETWEEN -9007199254740991 AND 9007199254740991) NOT VALID;
