SET LOCAL lock_timeout = '3s';

-- Only the installation's own domains participate in trusted mail access.
-- A missing parent during a cascade cannot prove that the domain was external.
CREATE FUNCTION home_domain_change() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE touches_access boolean;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        SELECT bool_or(before_company.is_anchor IS DISTINCT FROM false
                    OR after_company.is_anchor IS DISTINCT FROM false)
        INTO touches_access
        FROM changed_rows d FULL JOIN replacements r USING (id)
        LEFT JOIN company before_company ON before_company.id=d.company_id
        LEFT JOIN company after_company ON after_company.id=r.company_id
        WHERE d.domain_folded IS DISTINCT FROM r.domain_folded
           OR d.company_id IS DISTINCT FROM r.company_id
           OR (d.archived_at IS NULL) <> (r.archived_at IS NULL);
    ELSE
        SELECT bool_or(c.is_anchor IS DISTINCT FROM false) INTO touches_access
        FROM changed_rows d LEFT JOIN company c ON c.id=d.company_id;
    END IF;
    IF touches_access THEN
        PERFORM bump_home_access_version();
    ELSIF touches_access IS FALSE THEN
        PERFORM bump_home_day_version_all();
    END IF;
    RETURN NULL;
END$$;

DROP TRIGGER home_day_version_fence_company_domain_removed ON company_domain;
CREATE TRIGGER home_day_version_fence_company_domain_removed AFTER DELETE ON company_domain
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_domain_change();
DROP TRIGGER home_day_version_fence_company_domain ON company_domain;
CREATE TRIGGER home_day_version_fence_company_domain AFTER UPDATE ON company_domain
    REFERENCING OLD TABLE AS changed_rows NEW TABLE AS replacements FOR EACH STATEMENT EXECUTE FUNCTION home_domain_change();
