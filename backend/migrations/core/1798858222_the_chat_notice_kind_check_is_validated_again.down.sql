-- A constraint cannot be un-validated, so this reverts nothing. The down of
-- the migration that added the kind 'choose' restores the earlier check.
SET LOCAL lock_timeout = '3s';
