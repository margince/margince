-- pgmigrate:after-data-task core/1795744558_negative_counts
-- Validates the ai_call token floors once the negative counts data task raised
-- every negative figure to zero. The activity duration floor stays NOT VALID:
-- the task leaves a restricted activity as it is, so its finish proves nothing
-- about those rows.
SET LOCAL lock_timeout = '3s';

ALTER TABLE ai_call VALIDATE CONSTRAINT ai_call_tokens_in_not_negative;
ALTER TABLE ai_call VALIDATE CONSTRAINT ai_call_tokens_out_not_negative;
ALTER TABLE ai_call VALIDATE CONSTRAINT ai_call_reasoning_tokens_not_negative;
ALTER TABLE ai_call VALIDATE CONSTRAINT ai_call_cached_tokens_not_negative;
ALTER TABLE ai_call VALIDATE CONSTRAINT ai_call_cache_write_tokens_not_negative;
