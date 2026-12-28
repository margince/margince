SET LOCAL lock_timeout = '3s';

CREATE OR REPLACE FUNCTION public.invalidate_original_mail_context() RETURNS trigger
LANGUAGE plpgsql AS $$BEGIN
    IF OLD.original_mail_context IS DISTINCT FROM NEW.original_mail_context
        OR OLD.kind IS DISTINCT FROM NEW.kind
        OR OLD.channel_provider IS DISTINCT FROM NEW.channel_provider
        OR OLD.source_system IS DISTINCT FROM NEW.source_system
        OR OLD.source_id IS DISTINCT FROM NEW.source_id
        -- Attachments are stored before the original can refer to them.
        -- Only the initial link between two rows born together preserves proof.
        OR (OLD.raw_capture_id IS DISTINCT FROM NEW.raw_capture_id AND NOT (
            OLD.raw_capture_id IS NULL AND NEW.raw_capture_id IS NOT NULL
            AND OLD.created_at = transaction_timestamp()
            AND OLD.xmin = pg_current_xact_id()::xid
            AND EXISTS (
                SELECT 1 FROM public.raw_capture r
                WHERE r.id = NEW.raw_capture_id
                  AND r.xmin = pg_current_xact_id()::xid
                  AND r.source_system = OLD.source_system AND r.source_id = OLD.source_id
            )
        ))
        OR OLD.captured_by IS DISTINCT FROM NEW.captured_by
        OR OLD.thread_key IS DISTINCT FROM NEW.thread_key
        -- A provider's Sent copy can correct a colleague's view of the same
        -- original. Only the matching capture transaction proves its content.
        OR ((OLD.counterparty_email IS DISTINCT FROM NEW.counterparty_email
             OR OLD.direction IS DISTINCT FROM NEW.direction
             OR OLD.counterparty_outbound_attested IS DISTINCT FROM NEW.counterparty_outbound_attested)
            AND (OLD.original_mail_context IS TRUE AND OLD.kind = 'email'
                 AND OLD.direction IN ('inbound', 'outbound') AND NEW.direction = 'outbound'
                 AND OLD.counterparty_outbound_attested IS FALSE AND NEW.counterparty_outbound_attested IS TRUE
                 AND NEW.counterparty_email <> '' AND NEW.body_completeness = 'complete'
                 AND OLD.raw_capture_id IS NOT DISTINCT FROM NEW.raw_capture_id
                 AND current_setting('margince.verified_sent_copy', true) = OLD.id::text) IS NOT TRUE)
        OR OLD.occurred_at IS DISTINCT FROM NEW.occurred_at
        OR OLD.occurred_precision IS DISTINCT FROM NEW.occurred_precision
        OR OLD.subject IS DISTINCT FROM NEW.subject
        OR OLD.body IS DISTINCT FROM NEW.body
        OR OLD.body_completeness IS DISTINCT FROM NEW.body_completeness
        OR OLD.inbound_sender_authenticated IS DISTINCT FROM NEW.inbound_sender_authenticated
        OR OLD.sent_by_colleague IS DISTINCT FROM NEW.sent_by_colleague
        OR OLD.internal_mail_authorization IS DISTINCT FROM NEW.internal_mail_authorization
        OR OLD.forwarded_to_self IS DISTINCT FROM NEW.forwarded_to_self THEN
        NEW.original_mail_context := NULL;
    END IF;
    RETURN NEW;
END;$$;
