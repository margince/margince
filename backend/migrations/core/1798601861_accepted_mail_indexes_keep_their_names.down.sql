SET LOCAL lock_timeout = '3s';

ALTER INDEX comms_outbound_party_admission RENAME TO comms_outbound_party_admission_next;
ALTER INDEX idx_comms_outbound_addressed RENAME TO idx_comms_outbound_addressed_next;
