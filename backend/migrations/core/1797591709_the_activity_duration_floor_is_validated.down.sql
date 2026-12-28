-- A constraint cannot be un-validated, so this reverts nothing. The down of
-- the migration that added the floor drops it.
SET LOCAL lock_timeout = '3s';
