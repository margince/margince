-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

SET LOCAL lock_timeout = '3s';

ALTER TABLE deal_move_dismissal DROP COLUMN IF EXISTS reason, DROP COLUMN IF EXISTS reason_fingerprint;

CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."deal_move_dismissal" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"fingerprint":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"fingerprint":20000}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."deal_move_dismissal" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"fingerprint":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"fingerprint":20000}');

CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."deal_move_dismissal" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"fingerprint":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"fingerprint":20000}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."deal_move_dismissal" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"fingerprint":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"fingerprint":20000}');
