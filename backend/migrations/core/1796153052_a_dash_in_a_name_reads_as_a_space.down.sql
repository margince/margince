-- pgmigrate:no-transaction
-- Each name-key index is built again with the expression before the dash rule,
-- under its own name, before the index the up half built is dropped.
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS idx_contact_exact_name_key;
CREATE INDEX CONCURRENTLY idx_contact_exact_name_key ON contact (btrim(regexp_replace(replace(f_fold_apostrophes(lower(full_name)), 'ς', 'σ'), '\s+', ' ', 'g'))) WHERE archived_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS idx_contact_exact_name_key_next;

DROP INDEX CONCURRENTLY IF EXISTS idx_contact_exact_digraph_name_key;
CREATE INDEX CONCURRENTLY idx_contact_exact_digraph_name_key ON contact (btrim(regexp_replace(replace(f_fold_apostrophes(lower(replace(replace(replace(normalize(lower(full_name), NFC), 'ä', 'ae'), 'ö', 'oe'), 'ü', 'ue'))), 'ς', 'σ'), '\s+', ' ', 'g'))) WHERE archived_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS idx_contact_exact_digraph_name_key_next;

DROP INDEX CONCURRENTLY IF EXISTS idx_contact_family_name_key;
CREATE INDEX CONCURRENTLY idx_contact_family_name_key ON contact (substring(btrim(regexp_replace(replace(f_fold_apostrophes(lower(CASE WHEN full_name LIKE '%,%' THEN split_part(full_name, ',', 1) ELSE full_name END)), 'ς', 'σ'), '\s+', ' ', 'g')) from '[^ ]+$')) WHERE archived_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS idx_contact_family_name_key_next;

DROP INDEX CONCURRENTLY IF EXISTS idx_company_exact_name_key;
CREATE INDEX CONCURRENTLY idx_company_exact_name_key ON company (btrim(regexp_replace(replace(f_fold_apostrophes(lower(display_name)), 'ς', 'σ'), '\s+', ' ', 'g'))) WHERE archived_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS idx_company_exact_name_key_next;

DROP INDEX CONCURRENTLY IF EXISTS idx_company_exact_legal_name_key;
CREATE INDEX CONCURRENTLY idx_company_exact_legal_name_key ON company (btrim(regexp_replace(replace(f_fold_apostrophes(lower(legal_name)), 'ς', 'σ'), '\s+', ' ', 'g'))) WHERE archived_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS idx_company_exact_legal_name_key_next;

RESET lock_timeout;
