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

COMMENT ON COLUMN deal_move_dismissal.reason IS 'Why the reader said the advice was not right. NULL for a plain set-aside.';

CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."deal_move_dismissal" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"fingerprint":20000,"reason":120}')) EXECUTE FUNCTION public.refuse_oversized_text('{"fingerprint":20000,"reason":120}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."deal_move_dismissal" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"fingerprint":20000,"reason":120}')) EXECUTE FUNCTION public.refuse_oversized_text('{"fingerprint":20000,"reason":120}');
