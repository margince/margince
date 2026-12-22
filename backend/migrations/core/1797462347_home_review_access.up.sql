SET LOCAL lock_timeout = '3s';

ALTER TABLE home_day_version_everyone ADD COLUMN IF NOT EXISTS access_version bigint NOT NULL DEFAULT 0;

-- The same access triggers guard the last published advice and the live page.
CREATE OR REPLACE FUNCTION bump_home_access_version() RETURNS void LANGUAGE sql AS $$
    INSERT INTO home_day_version_everyone (backend, access_version) VALUES (pg_backend_pid(), 1)
    ON CONFLICT (backend) DO UPDATE SET version = home_day_version_everyone.version + 1,
        access_version = home_day_version_everyone.access_version + 1, bumped_at = now()
$$;

CREATE OR REPLACE FUNCTION home_day_version_everyone() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF starts_with(TG_NAME, 'home_day_version_fence_') OR TG_TABLE_NAME IN ('record_grant','contact_consent','setting') THEN
        PERFORM bump_home_access_version();
    ELSE
        PERFORM bump_home_day_version_all();
    END IF;
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION home_day_version_on_first_link() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (
        SELECT 1
          FROM (SELECT DISTINCT activity_id FROM added_links) n
          JOIN activity a ON a.id = n.activity_id AND a.created_at < now()
         WHERE (SELECT count(*) FROM activity_link l WHERE l.activity_id = n.activity_id)
             = (SELECT count(*) FROM added_links al WHERE al.activity_id = n.activity_id)
    ) THEN
        PERFORM bump_home_access_version();
    END IF;
    RETURN NULL;
END $$;
