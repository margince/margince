SET LOCAL lock_timeout = '3s';
-- Add the missing public models and the announced standard rate changes.
-- Keep custom rates and their future schedule under the operator's control.
WITH added AS (
  INSERT INTO ai_model_rate (provider, model_id, lane, input_per_mtok_microusd, output_per_mtok_microusd,
                             cache_read_per_mtok_microusd, cache_write_per_mtok_microusd, effective_date, source)
  SELECT 'gemini', m.model_id, 'chat', m.input, m.output, m.cache_read, m.cache_write, m.starts, 'seed'
    FROM (VALUES
      ('gemini-3.8-flash', DATE '2026-12-18', 750000, 3750000, 75000, 0),
      ('gemini-4-hydrogen', DATE '2026-12-18', 1500000, 7500000, 75000, 0),
      ('gemini-helium', DATE '2026-12-18', 1500000, 7500000, 75000, 0),
      ('gemini-3.8-flash', DATE '2027-01-01', 1500000, 7500000, 150000, 0),
      ('gemini-4-hydrogen', DATE '2027-01-12', 1500000, 7500000, 75000, 1875000),
      ('gemini-helium', DATE '2027-01-12', 1500000, 7500000, 75000, 1875000)
    ) m(model_id, starts, input, output, cache_read, cache_write)
   WHERE EXISTS (SELECT 1 FROM ai_model_rate)
     AND NOT EXISTS (SELECT 1 FROM ai_model_rate r
                      WHERE r.provider = 'gemini' AND r.model_id = m.model_id
                        AND (r.source = 'manual' OR (m.starts = DATE '2026-12-18' AND r.effective_date <= m.starts)))
  ON CONFLICT (provider, model_id, effective_date) DO NOTHING
  RETURNING id, model_id, effective_date
)
INSERT INTO audit_log (actor_type, actor_id, action, entity_type, entity_id, before, after)
SELECT 'system', 'migration', 'create', 'ai_model_rate', added.id, NULL,
       jsonb_build_object('provider', 'gemini', 'model_id', added.model_id, 'lane', 'chat',
                          'effective_date', added.effective_date)
  FROM added;
