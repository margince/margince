SET LOCAL lock_timeout = '3s';

CREATE OR REPLACE FUNCTION home_day_version_everyone() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_home_day_version_all();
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
        PERFORM bump_home_day_version_all();
    END IF;
    RETURN NULL;
END $$;

DROP FUNCTION IF EXISTS bump_home_access_version();
ALTER TABLE home_day_version_everyone DROP COLUMN IF EXISTS access_version;
