-- When the newest reply typed in the provider's own app was sent, among those the
-- account filed. Capture writes it in the transaction that files the reply, so
-- the account list reads one column instead of the account's messages. Replies
-- filed before this column hold no time; the first one after it sets it.
SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_sync_state ADD COLUMN last_echo_at timestamptz;
