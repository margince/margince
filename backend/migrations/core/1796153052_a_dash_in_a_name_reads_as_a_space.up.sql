-- pgmigrate:no-transaction
-- The contact and company name keys read a dash as a space, so "Karl-Heinz
-- Fischer" and "Karl Heinz Fischer" share one key (contacts exactNameKeySQL).
-- Each index over that key is built again with the new expression, spelled as
-- the query spells it, because Postgres pairs an expression index with a query
-- by syntax. The new index is built under a second name before the old one is
-- dropped, so a query always has one. The next file gives it the old name back.
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS idx_contact_exact_name_key_next;
CREATE INDEX CONCURRENTLY idx_contact_exact_name_key_next ON contact (btrim(regexp_replace(replace(f_fold_apostrophes(lower(full_name)), 'ς', 'σ'), '[\s‐‑‒–—-]+', ' ', 'g'))) WHERE archived_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS idx_contact_exact_name_key;

DROP INDEX CONCURRENTLY IF EXISTS idx_contact_exact_digraph_name_key_next;
CREATE INDEX CONCURRENTLY idx_contact_exact_digraph_name_key_next ON contact (btrim(regexp_replace(replace(f_fold_apostrophes(lower(replace(replace(replace(normalize(lower(full_name), NFC), 'ä', 'ae'), 'ö', 'oe'), 'ü', 'ue'))), 'ς', 'σ'), '[\s‐‑‒–—-]+', ' ', 'g'))) WHERE archived_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS idx_contact_exact_digraph_name_key;

DROP INDEX CONCURRENTLY IF EXISTS idx_contact_family_name_key_next;
CREATE INDEX CONCURRENTLY idx_contact_family_name_key_next ON contact (substring(btrim(regexp_replace(replace(f_fold_apostrophes(lower(CASE WHEN full_name LIKE '%,%' THEN split_part(full_name, ',', 1) ELSE full_name END)), 'ς', 'σ'), '[\s‐‑‒–—-]+', ' ', 'g')) from '[^ ]+$')) WHERE archived_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS idx_contact_family_name_key;

DROP INDEX CONCURRENTLY IF EXISTS idx_company_exact_name_key_next;
CREATE INDEX CONCURRENTLY idx_company_exact_name_key_next ON company (btrim(regexp_replace(replace(f_fold_apostrophes(lower(display_name)), 'ς', 'σ'), '[\s‐‑‒–—-]+', ' ', 'g'))) WHERE archived_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS idx_company_exact_name_key;

DROP INDEX CONCURRENTLY IF EXISTS idx_company_exact_legal_name_key_next;
CREATE INDEX CONCURRENTLY idx_company_exact_legal_name_key_next ON company (btrim(regexp_replace(replace(f_fold_apostrophes(lower(legal_name)), 'ς', 'σ'), '[\s‐‑‒–—-]+', ' ', 'g'))) WHERE archived_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS idx_company_exact_legal_name_key;

RESET lock_timeout;
