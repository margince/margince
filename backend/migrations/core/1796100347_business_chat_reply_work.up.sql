SET LOCAL lock_timeout = '3s';

ALTER TABLE activity
    ADD COLUMN business_chat_link_id uuid REFERENCES channel_connection(id) ON DELETE SET NULL,
    ADD COLUMN business_chat_customer_keys text[];

CREATE TRIGGER home_read_fence_business_connection AFTER UPDATE ON channel_connection FOR EACH ROW
    WHEN (OLD.status IS DISTINCT FROM NEW.status OR OLD.archived_at IS DISTINCT FROM NEW.archived_at
        OR OLD.seat_id IS DISTINCT FROM NEW.seat_id OR OLD.ownership IS DISTINCT FROM NEW.ownership)
    EXECUTE FUNCTION advance_home_read_fence();
