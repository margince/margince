SET LOCAL lock_timeout = '3s';

-- Recreates the table from installation_state: the live row carries the company
-- id and the trial start, and one archived row stands for each archived
-- predecessor. The predecessors' own ids and dates are kept nowhere, so those
-- rows get new ones.
CREATE TABLE IF NOT EXISTS workspace (
    id uuid DEFAULT uuidv7() NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    archived_at timestamptz,
    CONSTRAINT workspace_pkey PRIMARY KEY (id)
);

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE workspace TO margince_app;

INSERT INTO workspace (id, created_at)
SELECT (value->>'id')::uuid,
       coalesce((SELECT (value->>'started_at')::timestamptz
                   FROM installation_state WHERE key = 'installation_trial'), now())
  FROM installation_state
 WHERE key = 'installation_company'
   AND NOT EXISTS (SELECT 1 FROM workspace);

INSERT INTO workspace (created_at, archived_at)
SELECT coalesce((SELECT (value->>'started_at')::timestamptz
                   FROM installation_state WHERE key = 'installation_trial'), now()),
       now()
  FROM installation_state s,
       generate_series(1, (s.value->>'archived_companies')::int)
 WHERE s.key = 'archived_predecessor'
   AND NOT EXISTS (SELECT 1 FROM workspace WHERE archived_at IS NOT NULL);
