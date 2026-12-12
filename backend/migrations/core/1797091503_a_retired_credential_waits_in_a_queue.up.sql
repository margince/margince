-- A sealed credential that no row names any more waits here until the vault
-- confirms its delete. The column is `ref`, never `*_ref`, so the data reset
-- does not count a queued credential as one a row still holds.
CREATE TABLE vault_secret_retired (
    ref text PRIMARY KEY,
    lifecycle text NOT NULL,
    retired_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX vault_secret_retired_oldest ON vault_secret_retired (retired_at, ref);
GRANT SELECT, INSERT, DELETE ON vault_secret_retired TO margince_app;
GRANT UPDATE (retired_at) ON vault_secret_retired TO margince_app;

CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."vault_secret_retired" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"lifecycle":20000,"ref":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"lifecycle":20000,"ref":20000}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."vault_secret_retired" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"lifecycle":20000,"ref":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"lifecycle":20000,"ref":20000}');
