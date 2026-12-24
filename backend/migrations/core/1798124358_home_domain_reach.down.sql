SET LOCAL lock_timeout = '3s';
DROP TRIGGER home_day_version_fence_company_domain_removed ON company_domain;
CREATE TRIGGER home_day_version_fence_company_domain_removed AFTER DELETE ON company_domain
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
DROP TRIGGER IF EXISTS home_day_version_fence_company_domain ON company_domain;
CREATE TRIGGER home_day_version_fence_company_domain AFTER UPDATE ON company_domain FOR EACH ROW WHEN (((old.domain_folded IS DISTINCT FROM new.domain_folded) OR (old.company_id IS DISTINCT FROM new.company_id) OR ((old.archived_at IS NULL) AND (new.archived_at IS NOT NULL)))) EXECUTE FUNCTION home_day_version_everyone();
DROP FUNCTION home_domain_change();
