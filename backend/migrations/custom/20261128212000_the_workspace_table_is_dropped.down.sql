SET LOCAL lock_timeout = '3s';

-- Recreates the table from installation_state with the rows it held: the live
-- company with its id and creation time, and each archived company with the id
-- and dates the core migration listed. Nothing here is invented. An install
-- whose setup wrote the company after that migration has no creation time on
-- the key, so the trial start stands in for it.
CREATE TABLE IF NOT EXISTS workspace (
    id uuid DEFAULT uuidv7() NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    archived_at timestamptz,
    CONSTRAINT workspace_pkey PRIMARY KEY (id)
);

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE workspace TO margince_app;

INSERT INTO workspace (id, created_at)
SELECT (value->>'id')::uuid,
       coalesce((value->>'created_at')::timestamptz,
                (SELECT (value->>'started_at')::timestamptz
                   FROM installation_state WHERE key = 'installation_trial'),
                now())
  FROM installation_state
 WHERE key = 'installation_company'
ON CONFLICT (id) DO NOTHING;

INSERT INTO workspace (id, created_at, archived_at)
SELECT (r->>'id')::uuid, (r->>'created_at')::timestamptz, (r->>'archived_at')::timestamptz
  FROM installation_state s, jsonb_array_elements(s.value->'rows') r
 WHERE s.key = 'archived_workspaces'
ON CONFLICT (id) DO NOTHING;
