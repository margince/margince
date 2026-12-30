-- pgmigrate:no-transaction
SET lock_timeout = '2s';
CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."home_advice_revision" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"facts_key":20000,"purpose":20000,"ruleset":20000,"subject_type":120,"widget":120}')) EXECUTE FUNCTION public.refuse_oversized_text('{"facts_key":20000,"purpose":20000,"ruleset":20000,"subject_type":120,"widget":120}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."home_advice_revision" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"facts_key":20000,"purpose":20000,"ruleset":20000,"subject_type":120,"widget":120}')) EXECUTE FUNCTION public.refuse_oversized_text('{"facts_key":20000,"purpose":20000,"ruleset":20000,"subject_type":120,"widget":120}');
CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."home_layout" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"preset":120}')) EXECUTE FUNCTION public.refuse_oversized_text('{"preset":120}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."home_layout" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"preset":120}')) EXECUTE FUNCTION public.refuse_oversized_text('{"preset":120}');
RESET lock_timeout;
