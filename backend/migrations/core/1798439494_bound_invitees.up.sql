-- pgmigrate:no-transaction
SET lock_timeout = '2s';
CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."conversation_claim" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"body":20000,"captured_by":20000,"evidence_fingerprint":20000,"invitees":20000,"kind":20000,"source":20000,"source_quote":20000,"status":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"body":20000,"captured_by":20000,"evidence_fingerprint":20000,"invitees":20000,"kind":20000,"source":20000,"source_quote":20000,"status":20000}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."conversation_claim" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"body":20000,"captured_by":20000,"evidence_fingerprint":20000,"invitees":20000,"kind":20000,"source":20000,"source_quote":20000,"status":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"body":20000,"captured_by":20000,"evidence_fingerprint":20000,"invitees":20000,"kind":20000,"source":20000,"source_quote":20000,"status":20000}');
RESET lock_timeout;
