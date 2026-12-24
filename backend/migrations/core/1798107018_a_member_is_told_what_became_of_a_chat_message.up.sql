-- One answer a company chat account owes a member for a message they sent it.
-- The message and the chat are hashes, because their keys hold the member's own
-- account number. No text and no contact name is stored.
--
--   activity_id   a forward the answer is about.
--   written_at    when the member wrote: the provider's reply window starts there.
--   claimed_at    written before the send, so no answer goes out twice.
--   message_id    the provider's id of the answer, so its echo is never filed.
SET LOCAL lock_timeout = '2s';

CREATE TABLE capture_chat_notice (
    id uuid NOT NULL DEFAULT uuidv7() PRIMARY KEY,
    member_id uuid NOT NULL REFERENCES app_user(id) ON DELETE CASCADE,
    connection_id uuid REFERENCES channel_connection(id) ON DELETE CASCADE,
    channel_provider text NOT NULL,
    kind text NOT NULL CHECK (kind IN ('confirmed', 'filed', 'settled', 'guide')),
    activity_id uuid REFERENCES activity(id) ON DELETE SET NULL,
    chat_hash bytea NOT NULL CHECK (octet_length(chat_hash) = 32),
    event_hash bytea NOT NULL CHECK (octet_length(event_hash) = 32),
    written_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    claimed_at timestamptz,
    message_id text,
    UNIQUE NULLS NOT DISTINCT (connection_id, event_hash)
);
CREATE INDEX capture_chat_notice_member_idx ON capture_chat_notice (member_id);
CREATE INDEX capture_chat_notice_activity_idx ON capture_chat_notice (activity_id) WHERE activity_id IS NOT NULL;

CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."capture_chat_notice" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"channel_provider":20000,"kind":120,"message_id":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"channel_provider":20000,"kind":120,"message_id":20000}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."capture_chat_notice" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"channel_provider":20000,"kind":120,"message_id":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"channel_provider":20000,"kind":120,"message_id":20000}');

-- When the member was told that a held forward arrived, once for a set.
ALTER TABLE raw_capture ADD COLUMN ask_acked_at timestamptz;
