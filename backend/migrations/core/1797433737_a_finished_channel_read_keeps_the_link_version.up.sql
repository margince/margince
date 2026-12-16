SET LOCAL lock_timeout = '3s';

CREATE OR REPLACE TRIGGER trg_chat_link_updated BEFORE UPDATE ON chat_link FOR EACH ROW
 WHEN ((to_jsonb(OLD.*) - ARRAY['history_cursor','history_synced_at','card_message_id','card_fingerprint','native_cursor','native_scan_started_at','native_coverage_at','native_scan_error','last_post_error','native_refresh_at','backfill_requested'])
 IS DISTINCT FROM (to_jsonb(NEW.*) - ARRAY['history_cursor','history_synced_at','card_message_id','card_fingerprint','native_cursor','native_scan_started_at','native_coverage_at','native_scan_error','last_post_error','native_refresh_at','backfill_requested']))
 EXECUTE FUNCTION set_updated_at_bump_version();
