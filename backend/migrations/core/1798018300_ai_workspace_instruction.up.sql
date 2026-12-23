-- 1798018300: ai_workspace_instruction.
-- The workspace's own decision instructions for one AI task. At most one row
-- per task. It sits between the core rules and a person's own instructions.
SET LOCAL lock_timeout = '2s';

CREATE TABLE ai_workspace_instruction (
    task text NOT NULL CHECK (length(task) BETWEEN 1 AND 80),
    instruction text NOT NULL CHECK (length(instruction) <= 600),
    kinds jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(kinds) = 'object' AND octet_length(kinds::text) <= 2048),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (task)
);

CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."ai_workspace_instruction" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"instruction":2000,"task":120}')) EXECUTE FUNCTION public.refuse_oversized_text('{"instruction":2000,"task":120}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."ai_workspace_instruction" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"instruction":2000,"task":120}')) EXECUTE FUNCTION public.refuse_oversized_text('{"instruction":2000,"task":120}');
