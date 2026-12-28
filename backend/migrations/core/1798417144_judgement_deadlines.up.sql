SET LOCAL lock_timeout = '3s';

ALTER TABLE activity ADD COLUMN owed_verdict_retried_at timestamptz;
ALTER TABLE activity_sales_state ADD COLUMN set_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE deal_move_dismissal ADD COLUMN dismissed_at timestamptz NOT NULL DEFAULT now();

-- Delivery can change without another activity arriving on the thread.
CREATE FUNCTION delivery_clears_reply_settled() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    sent record;
BEGIN
    SELECT reply.thread_key, reply.occurred_at, request.thread_key AS original INTO sent
      FROM activity reply
      LEFT JOIN activity request ON request.id = NEW.answers_activity_id
     WHERE reply.id = NEW.activity_id;
    IF sent.thread_key IS NOT NULL THEN
        PERFORM clear_reply_settled(ARRAY[sent.thread_key], sent.occurred_at);
    END IF;
    IF sent.original IS NOT NULL AND sent.original IS DISTINCT FROM sent.thread_key THEN
        PERFORM clear_reply_settled(ARRAY[sent.original], sent.occurred_at);
    END IF;
    RETURN NULL;
END
$$;

CREATE TRIGGER delivery_clears_reply_settled
AFTER UPDATE OF bounced_at, status ON comms_outbound
FOR EACH ROW WHEN (OLD.bounced_at IS DISTINCT FROM NEW.bounced_at OR OLD.status IS DISTINCT FROM NEW.status)
EXECUTE FUNCTION delivery_clears_reply_settled();
