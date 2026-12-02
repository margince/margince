-- The name-key indexes the previous file built take the old names back.
SET LOCAL lock_timeout = '3s';

ALTER INDEX idx_contact_exact_name_key_next RENAME TO idx_contact_exact_name_key;
ALTER INDEX idx_contact_exact_digraph_name_key_next RENAME TO idx_contact_exact_digraph_name_key;
ALTER INDEX idx_contact_family_name_key_next RENAME TO idx_contact_family_name_key;
ALTER INDEX idx_company_exact_name_key_next RENAME TO idx_company_exact_name_key;
ALTER INDEX idx_company_exact_legal_name_key_next RENAME TO idx_company_exact_legal_name_key;
