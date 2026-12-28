-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- An ai_call row names the site override in force when the call was made: the
-- unit that declared it, the hash of its text and the reason it gave. A bad
-- answer then traces from the call log to the wording that was sent. Empty for
-- a call to a site no unit overrides.
--
-- Bounded like the other short texts, and recreated with the text limit
-- triggers so the new columns are held to them.
SET LOCAL lock_timeout = '5s';

ALTER TABLE ai_call ADD COLUMN override_unit text NOT NULL DEFAULT '';
ALTER TABLE ai_call ADD COLUMN override_hash text NOT NULL DEFAULT '';
ALTER TABLE ai_call ADD COLUMN override_reason text NOT NULL DEFAULT '';

CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."ai_call" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"attempt_reason":2000,"config_hash":20000,"context_fingerprint":20000,"context_scopes":20000,"decision_choice":20000,"error_sentinel":20000,"extension":500,"kind":20000,"model_id":20000,"override_hash":500,"override_reason":2000,"override_unit":500,"provider":20000,"served_identity_source":20000,"served_model":20000,"served_provider":20000,"subject_type":20000,"task":20000,"tier":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"attempt_reason":2000,"config_hash":20000,"context_fingerprint":20000,"context_scopes":20000,"decision_choice":20000,"error_sentinel":20000,"extension":500,"kind":20000,"model_id":20000,"override_hash":500,"override_reason":2000,"override_unit":500,"provider":20000,"served_identity_source":20000,"served_model":20000,"served_provider":20000,"subject_type":20000,"task":20000,"tier":20000}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."ai_call" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"attempt_reason":2000,"config_hash":20000,"context_fingerprint":20000,"context_scopes":20000,"decision_choice":20000,"error_sentinel":20000,"extension":500,"kind":20000,"model_id":20000,"override_hash":500,"override_reason":2000,"override_unit":500,"provider":20000,"served_identity_source":20000,"served_model":20000,"served_provider":20000,"subject_type":20000,"task":20000,"tier":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"attempt_reason":2000,"config_hash":20000,"context_fingerprint":20000,"context_scopes":20000,"decision_choice":20000,"error_sentinel":20000,"extension":500,"kind":20000,"model_id":20000,"override_hash":500,"override_reason":2000,"override_unit":500,"provider":20000,"served_identity_source":20000,"served_model":20000,"served_provider":20000,"subject_type":20000,"task":20000,"tier":20000}');
