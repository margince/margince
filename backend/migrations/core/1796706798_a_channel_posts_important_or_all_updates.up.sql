-- A link saved as milestones posts important changes from now on, and the
-- brief or full detail setting goes: every email post is a short summary.
SET LOCAL lock_timeout = '3s';

UPDATE chat_link SET verbosity = 'important' WHERE verbosity = 'milestones';

ALTER TABLE chat_link
    DROP CONSTRAINT chat_link_verbosity_check,
    ADD CONSTRAINT chat_link_verbosity_check CHECK (verbosity IN ('everything', 'important', 'silent')) NOT VALID,
    DROP COLUMN message_detail;
ALTER TABLE chat_post_item DROP COLUMN message_detail;
