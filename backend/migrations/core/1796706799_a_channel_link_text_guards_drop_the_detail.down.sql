-- pgmigrate:no-transaction
SET lock_timeout = '2s';
CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."chat_link" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"card_fingerprint":120,"card_message_id":500,"channel_name":500,"channel_slug":500,"last_post_error":120,"message_detail":120,"native_cursor":20000,"native_scan_error":120,"provider":20000,"root_id":20000,"status":20000,"verbosity":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"card_fingerprint":120,"card_message_id":500,"channel_name":500,"channel_slug":500,"last_post_error":120,"message_detail":120,"native_cursor":20000,"native_scan_error":120,"provider":20000,"root_id":20000,"status":20000,"verbosity":20000}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."chat_link" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"card_fingerprint":120,"card_message_id":500,"channel_name":500,"channel_slug":500,"last_post_error":120,"message_detail":120,"native_cursor":20000,"native_scan_error":120,"provider":20000,"root_id":20000,"status":20000,"verbosity":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"card_fingerprint":120,"card_message_id":500,"channel_name":500,"channel_slug":500,"last_post_error":120,"message_detail":120,"native_cursor":20000,"native_scan_error":120,"provider":20000,"root_id":20000,"status":20000,"verbosity":20000}');
CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."chat_post_item" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"event_type":20000,"last_error":120,"message_detail":120,"message_id":500}')) EXECUTE FUNCTION public.refuse_oversized_text('{"event_type":20000,"last_error":120,"message_detail":120,"message_id":500}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."chat_post_item" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"event_type":20000,"last_error":120,"message_detail":120,"message_id":500}')) EXECUTE FUNCTION public.refuse_oversized_text('{"event_type":20000,"last_error":120,"message_detail":120,"message_id":500}');
RESET lock_timeout;
