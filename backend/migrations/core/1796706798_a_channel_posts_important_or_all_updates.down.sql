-- The detail columns come back empty, which every reader read as the default.
-- A link this moved from milestones stays important.
SET LOCAL lock_timeout = '3s';

ALTER TABLE chat_post_item ADD COLUMN message_detail text CHECK (message_detail IN ('legacy','brief','full'));
ALTER TABLE chat_link
    ADD COLUMN message_detail text CHECK (message_detail IN ('brief','full')),
    DROP CONSTRAINT chat_link_verbosity_check,
    ADD CONSTRAINT chat_link_verbosity_check CHECK (verbosity IN ('everything', 'important', 'milestones', 'silent')) NOT VALID;
