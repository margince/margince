SET LOCAL lock_timeout = '3s';

ALTER TABLE home_advice_revision ALTER COLUMN id SET DEFAULT uuidv7(),
    ADD CONSTRAINT home_advice_revision_safe CHECK (revision BETWEEN -9007199254740991 AND 9007199254740991) NOT VALID;
ALTER TABLE home_layout ADD CONSTRAINT home_layout_revision_safe CHECK (revision BETWEEN -9007199254740991 AND 9007199254740991) NOT VALID;
ALTER TABLE mail_choice ADD CONSTRAINT mail_choice_revision_safe CHECK (revision BETWEEN -9007199254740991 AND 9007199254740991) NOT VALID;

CREATE FUNCTION home_day_version_passport() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_home_day_version(ARRAY[OLD.on_behalf_of, NEW.on_behalf_of]);
    RETURN NULL;
END $$;

CREATE TRIGGER home_day_version_passport
    AFTER INSERT OR DELETE OR UPDATE OF on_behalf_of, revoked_at, expires_at, scopes, work_areas ON passport
    FOR EACH ROW EXECUTE FUNCTION home_day_version_passport();
