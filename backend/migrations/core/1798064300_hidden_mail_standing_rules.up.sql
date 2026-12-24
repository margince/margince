-- A standing rule hides later mail from one sender or one domain in the
-- mailbox of the seat that made it. The row is the whole rule: lifting it
-- deletes the row, and the audit trail keeps who made and lifted it.
SET LOCAL lock_timeout = '2s';

CREATE TABLE capture_hide_rule (
    id uuid NOT NULL DEFAULT uuidv7() PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES app_user(id) ON DELETE CASCADE,
    scope text NOT NULL CHECK (scope IN ('sender', 'domain')),
    value text NOT NULL CHECK (value = lower(btrim(value)) AND length(value) BETWEEN 3 AND 320),
    created_at timestamptz NOT NULL DEFAULT now(),
    captured_by text,
    UNIQUE (user_id, scope, value)
);

CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."capture_hide_rule" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"captured_by":20000,"scope":120,"value":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"captured_by":20000,"scope":120,"value":20000}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."capture_hide_rule" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"captured_by":20000,"scope":120,"value":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"captured_by":20000,"scope":120,"value":20000}');
