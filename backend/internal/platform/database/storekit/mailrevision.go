// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

// MailParticipantsSQL binds both privacy and attention to the same recipient set.
const MailParticipantsSQL = `(SELECT jsonb_agg(jsonb_build_array(p.role,p.address) ORDER BY p.role,p.address)
 FROM activity_participant p WHERE p.activity_id=a.id)`

// MailDocumentsSQL includes archived files so removal also invalidates the decision.
const MailDocumentsSQL = `(SELECT jsonb_agg(jsonb_build_array(d.id,d.updated_at,d.checksum,d.doc_state,d.archived_at,
 d.filename,d.content_type,d.byte_size,d.bytes_withheld,d.storage_key) ORDER BY d.id)
 FROM attachment d WHERE d.entity_type='activity' AND d.entity_id=a.id)`
