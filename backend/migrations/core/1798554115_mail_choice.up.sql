SET LOCAL lock_timeout = '3s';

CREATE TABLE mail_choice (
    user_id uuid PRIMARY KEY REFERENCES app_user(id) ON DELETE CASCADE,
    revision bigint NOT NULL CHECK (revision > 0),
    assess boolean NOT NULL DEFAULT true,
    suggest boolean NOT NULL DEFAULT true
);

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE mail_choice TO margince_app;

CREATE TRIGGER home_day_version_mail_choice AFTER INSERT OR UPDATE OR DELETE ON mail_choice
    FOR EACH ROW EXECUTE FUNCTION home_day_version_dismissal();
