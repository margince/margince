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


DROP TRIGGER home_read_fence_activity_reach ON activity;
CREATE TRIGGER home_read_fence_activity_reach AFTER UPDATE ON activity FOR EACH ROW
  WHEN (OLD.audience IS DISTINCT FROM NEW.audience
        OR (OLD.restricted_at IS NULL AND NEW.restricted_at IS NOT NULL)
        OR (OLD.archived_at IS NULL AND NEW.archived_at IS NOT NULL)
        OR OLD.assignee_id IS DISTINCT FROM NEW.assignee_id
        OR (OLD.sent_by_colleague IS NOT NULL AND OLD.sent_by_colleague IS DISTINCT FROM NEW.sent_by_colleague)
        OR OLD.captured_by IS DISTINCT FROM NEW.captured_by
        OR OLD.source_system IS DISTINCT FROM NEW.source_system
        OR OLD.source_activity_id IS DISTINCT FROM NEW.source_activity_id)
  EXECUTE FUNCTION advance_home_read_fence();
DROP INDEX public.idx_activity_hidden_thread;
ALTER TABLE public.activity DROP COLUMN hidden_by, DROP COLUMN hidden_at;
