SET LOCAL lock_timeout = '3s';
ALTER TABLE embed_store_binding DROP COLUMN index_checked_at;
