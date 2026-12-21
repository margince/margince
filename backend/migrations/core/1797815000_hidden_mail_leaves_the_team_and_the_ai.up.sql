-- A person can hide a mail thread from the team and from every AI pass
-- without deleting it. hidden_at is the whole state; hidden_by names who set
-- it. The reason and the restore live in the audit trail, so no free text is
-- added to this wide table.
SET LOCAL lock_timeout = '3s';

ALTER TABLE public.activity
    ADD COLUMN hidden_at timestamptz,
    ADD COLUMN hidden_by uuid;

-- Not CONCURRENTLY: a migration runs in one transaction. Partial, because
-- hidden mail is the rare row and the hidden-mail list reads only those.
CREATE INDEX idx_activity_hidden_thread ON public.activity (thread_key) WHERE hidden_at IS NOT NULL;

-- Hiding narrows who reads the mail, so the cached Home reads behind the
-- access fence must be rebuilt, as they are for a hold or an archive.

DROP TRIGGER home_day_version_fence_activity_reach ON activity;
CREATE TRIGGER home_day_version_fence_activity_reach AFTER UPDATE ON activity FOR EACH ROW WHEN (((old.audience IS DISTINCT FROM new.audience
    AND NOT (old.kind IN ('email','note') AND new.kind = old.kind
        AND old.audience IN ('workspace','participants') AND new.audience IN ('workspace','participants')))
    OR (old.internal_mail_authorization IS NULL AND new.internal_mail_authorization IS NOT NULL)
    OR ((old.restricted_at IS NULL) AND (new.restricted_at IS NOT NULL))
    OR ((old.hidden_at IS NULL) AND (new.hidden_at IS NOT NULL))
    OR (old.archived_at IS NULL AND new.archived_at IS NOT NULL
    AND (new.system_text #>> '{subject,code}' IS DISTINCT FROM 'core.erased'
         OR old.system_text #>> '{subject,code}' IS NOT DISTINCT FROM 'core.erased'
         OR new.body IS NOT NULL OR new.raw IS NOT NULL))
    OR (old.assignee_id IS DISTINCT FROM new.assignee_id)
    OR ((old.sent_by_colleague IS NOT NULL) AND (old.sent_by_colleague IS DISTINCT FROM new.sent_by_colleague))
    OR (old.captured_by IS DISTINCT FROM new.captured_by)
    OR (old.source_system IS DISTINCT FROM new.source_system)
    OR (old.source_activity_id IS DISTINCT FROM new.source_activity_id))) EXECUTE FUNCTION home_day_version_everyone();


DROP TRIGGER home_read_fence_activity_reach ON activity;
CREATE TRIGGER home_read_fence_activity_reach AFTER UPDATE ON activity FOR EACH ROW
  WHEN (OLD.audience IS DISTINCT FROM NEW.audience
        OR (OLD.restricted_at IS NULL AND NEW.restricted_at IS NOT NULL)
        OR (OLD.hidden_at IS NULL AND NEW.hidden_at IS NOT NULL)
        OR (OLD.archived_at IS NULL AND NEW.archived_at IS NOT NULL)
        OR OLD.assignee_id IS DISTINCT FROM NEW.assignee_id
        OR (OLD.sent_by_colleague IS NOT NULL AND OLD.sent_by_colleague IS DISTINCT FROM NEW.sent_by_colleague)
        OR OLD.captured_by IS DISTINCT FROM NEW.captured_by
        OR OLD.source_system IS DISTINCT FROM NEW.source_system
        OR OLD.source_activity_id IS DISTINCT FROM NEW.source_activity_id)
  EXECUTE FUNCTION advance_home_read_fence();
