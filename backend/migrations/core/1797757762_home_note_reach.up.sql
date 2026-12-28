SET LOCAL lock_timeout = '3s';

DROP TRIGGER home_day_version_fence_activity_reach ON activity;
CREATE TRIGGER home_day_version_fence_activity_reach AFTER UPDATE ON activity FOR EACH ROW WHEN (((old.audience IS DISTINCT FROM new.audience
    AND NOT (old.kind IN ('email','note') AND new.kind = old.kind
        AND old.audience IN ('workspace','participants') AND new.audience IN ('workspace','participants')))
    OR (old.internal_mail_authorization IS NULL AND new.internal_mail_authorization IS NOT NULL)
    OR ((old.restricted_at IS NULL) AND (new.restricted_at IS NOT NULL))
    OR (old.archived_at IS NULL AND new.archived_at IS NOT NULL
    AND (new.system_text #>> '{subject,code}' IS DISTINCT FROM 'core.erased'
         OR old.system_text #>> '{subject,code}' IS NOT DISTINCT FROM 'core.erased'
         OR new.body IS NOT NULL OR new.raw IS NOT NULL))
    OR (old.assignee_id IS DISTINCT FROM new.assignee_id)
    OR ((old.sent_by_colleague IS NOT NULL) AND (old.sent_by_colleague IS DISTINCT FROM new.sent_by_colleague))
    OR (old.captured_by IS DISTINCT FROM new.captured_by)
    OR (old.source_system IS DISTINCT FROM new.source_system)
    OR (old.source_activity_id IS DISTINCT FROM new.source_activity_id))) EXECUTE FUNCTION home_day_version_everyone();

DROP TRIGGER home_review_mail_audience ON activity;
CREATE TRIGGER home_review_mail_audience AFTER UPDATE ON activity
    FOR EACH ROW
    WHEN (OLD.kind IN ('email','note') AND NEW.kind = OLD.kind
          AND OLD.audience = 'workspace' AND NEW.audience = 'participants')
    EXECUTE FUNCTION queue_home_review_mail();

CREATE OR REPLACE FUNCTION home_review_depends_on(review jsonb, sources text[]) RETURNS boolean
LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_typeof(review->'activity_sources') IS DISTINCT FROM 'object'
        OR (review->'lead_sources' IS DISTINCT FROM 'true'::jsonb AND
            (review ? 'lead_evidence' OR review->'Decisions' @? '$[*] ? (@.id starts with "lead:")'))
        OR (review->'activity_sources') ?| sources
        OR (review->>'UsedTools' = 'true' AND (
            jsonb_typeof(review->'reads') IS DISTINCT FROM 'array'
            OR review->'reads' = '[]'::jsonb
            OR review->'reads' @? '$[*] ? (@.Kind == "contact" || @.Kind == "company")'))
$$;

-- A legacy lead decision cannot prove its task sources. Queue replacement
-- through the usual slots without disturbing other readers or their budgets.
UPDATE home_review SET result = result - 'Access', next_at = 'epoch'
 WHERE result->'lead_sources' IS DISTINCT FROM 'true'::jsonb
   AND (result ? 'lead_evidence' OR result->'Decisions' @? '$[*] ? (@.id starts with "lead:")');
