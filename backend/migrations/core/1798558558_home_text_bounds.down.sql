-- pgmigrate:no-transaction
SET lock_timeout = '2s';
DROP TRIGGER IF EXISTS "text_bound_insert" ON "public"."home_advice_revision";
DROP TRIGGER IF EXISTS "text_bound_update" ON "public"."home_advice_revision";
DROP TRIGGER IF EXISTS "text_bound_insert" ON "public"."home_layout";
DROP TRIGGER IF EXISTS "text_bound_update" ON "public"."home_layout";
RESET lock_timeout;
