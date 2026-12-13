-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- The "Not right" link on a Home deal row sets the deal's advice aside and says
-- why. The reason rides on the reader's existing set-aside of the deal, which
-- already holds one row per reader and deal against the advice's fingerprint.
-- A set-aside written before this column, or by the deal card's "Not now",
-- carries no reason. The previous binary neither reads nor writes the column.
SET LOCAL lock_timeout = '3s';

ALTER TABLE deal_move_dismissal
    ADD COLUMN IF NOT EXISTS reason text
    CONSTRAINT deal_move_dismissal_reason_check
    CHECK (reason IN ('wrong_contact', 'already_done', 'too_early', 'not_a_request'));

-- The fingerprint the reason was given for. An older replica that sets the move
-- aside with a plain "Not now" rewrites the fingerprint and leaves this column,
-- so a reason counts only while it names the fingerprint the row holds now.
ALTER TABLE deal_move_dismissal
    ADD COLUMN IF NOT EXISTS reason_fingerprint text
    CONSTRAINT deal_move_dismissal_reason_fingerprint_shape
    CHECK (reason_fingerprint ~ '^[0-9a-f]{64}$');

COMMENT ON COLUMN deal_move_dismissal.reason_fingerprint IS 'The fingerprint the reason was given for. The reason holds only while it equals the fingerprint of the row.';
COMMENT ON COLUMN deal_move_dismissal.reason IS 'Why the reader said the advice was not right. NULL for a plain set-aside.';

CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."deal_move_dismissal" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"fingerprint":20000,"reason":120,"reason_fingerprint":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"fingerprint":20000,"reason":120,"reason_fingerprint":20000}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."deal_move_dismissal" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"fingerprint":20000,"reason":120,"reason_fingerprint":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"fingerprint":20000,"reason":120,"reason_fingerprint":20000}');
