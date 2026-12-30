-- The swap holds the table's lock for two drops and two renames, all instant.
SET LOCAL lock_timeout = '3s';

DROP INDEX IF EXISTS comms_outbound_party_admission;
ALTER INDEX comms_outbound_party_admission_next RENAME TO comms_outbound_party_admission;
DROP INDEX IF EXISTS idx_comms_outbound_addressed;
ALTER INDEX idx_comms_outbound_addressed_next RENAME TO idx_comms_outbound_addressed;
