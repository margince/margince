SET LOCAL lock_timeout = '3s';
-- When the last full check of the search index started. NULL until one finishes.
ALTER TABLE embed_store_binding ADD COLUMN index_checked_at timestamptz;
