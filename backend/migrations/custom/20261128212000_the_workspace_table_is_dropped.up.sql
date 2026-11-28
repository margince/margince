SET LOCAL lock_timeout = '3s';

-- Last step of one company per installation: every fact the workspace table
-- held now lives in installation_state (core 1795876094 copied the company id,
-- earlier core migrations the stored-key id, the trial start and the archived
-- count). Nothing points a foreign key at the table, and no code reads it.
--
-- Custom, not core, because custom's own earlier migrations still alter this
-- table and run after every core migration, so a core drop would break a fresh
-- database.
DROP TABLE IF EXISTS workspace;
