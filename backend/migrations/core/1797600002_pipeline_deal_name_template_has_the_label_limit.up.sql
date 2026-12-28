-- pgmigrate:no-transaction
SET lock_timeout = '2s';
CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."pipeline" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"deal_name_template":120,"name":120}')) EXECUTE FUNCTION public.refuse_oversized_text('{"deal_name_template":120,"name":120}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."pipeline" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"deal_name_template":120,"name":120}')) EXECUTE FUNCTION public.refuse_oversized_text('{"deal_name_template":120,"name":120}');
RESET lock_timeout;
