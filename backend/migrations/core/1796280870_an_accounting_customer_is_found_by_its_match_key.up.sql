-- pgmigrate:no-transaction
-- A company's match suggestions read only the accounting customers whose name
-- or domain contains one of the company's match keys. This index holds the
-- folded text that finance.readKeyedUnlinked compares, so each key is found by
-- its trigrams and the read never visits the whole directory.
--
-- Built concurrently so writes are never blocked. The drop ahead of the build
-- clears an invalid index a failed build left behind.
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS idx_finance_external_customer_match_key;
CREATE INDEX CONCURRENTLY idx_finance_external_customer_match_key ON finance_external_customer
    USING gin (regexp_replace(replace(f_unaccent(lower(normalize(display_name || ' ' || coalesce(domain, ''), NFKC))), 'ς', 'σ'), '[^[:alnum:]]+', '', 'g') gin_trgm_ops);

RESET lock_timeout;
