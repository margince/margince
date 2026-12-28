// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// NameRepairCandidate is a contact whose name may be a guess capture should
// not have made, with the mails that can show where it came from.
type NameRepairCandidate struct {
	ContactID ids.ContactID
	// Address is the counterparty of every mail in Evidence, still live on
	// the contact.
	Address  string
	Evidence []NameRepairEvidence
}

// NameRepairEvidence is a stored original of a mail linked to the contact in
// the transaction that created it.
type NameRepairEvidence struct {
	RawCaptureID ids.UUID
	// Connector names the original's format, read from the activity's
	// captured_by.
	Connector string
	// Outbound says the address is in To rather than From.
	Outbound bool
}

// maxNameRepairEvidence bounds the originals one candidate costs a batch. A
// contact created with more linked mails than this keeps its name.
const maxNameRepairEvidence = 20

// NameRepairPage is one page of the walk: every contact it inspected, and
// the candidates among them.
type NameRepairPage struct {
	Scanned    []ids.UUID
	Candidates []NameRepairCandidate
}

// mailsLinkedAtCreateTx answers the stored mails linked in each contact's create
// transaction. Mails that name two addresses, or too many mails, prove nothing.
func mailsLinkedAtCreateTx(ctx context.Context, tx pgx.Tx, contactIDs []ids.ContactID) ([]NameRepairCandidate, error) {
	keys := make([]ids.UUID, 0, len(contactIDs))
	for _, id := range contactIDs {
		keys = append(keys, id.UUID)
	}
	rows, err := tx.Query(ctx, `
		SELECT p.id, m.address, m.raw_id, m.connector, m.outbound
		  FROM contact p
		  JOIN LATERAL (
		       SELECT lower(a.counterparty_email) AS address, rc.id AS raw_id,
		              split_part(a.captured_by, ':', 2) AS connector,
		              a.direction = 'outbound' AS outbound
		         FROM activity_link l
		         JOIN activity a ON a.id = l.activity_id AND a.kind = 'email'
		         JOIN raw_capture rc ON `+storekit.StoredOriginalSQL("a", "rc")+`
		        WHERE l.entity_type = 'contact' AND l.contact_id = p.id AND l.created_at = p.created_at
		          AND EXISTS (
		              SELECT 1 FROM contact_email e
		               WHERE e.contact_id = p.id AND e.archived_at IS NULL
		                 AND e.email = lower(a.counterparty_email))
		        ORDER BY rc.id
		        LIMIT $2) m ON true
		 WHERE p.id = ANY($1::uuid[])
		 ORDER BY p.id, m.raw_id`, keys, maxNameRepairEvidence+1)
	if err != nil {
		return nil, fmt.Errorf("contacts: reading the mails linked as a contact was created: %w", err)
	}
	var candidates []NameRepairCandidate
	var current *NameRepairCandidate
	keep := func() {
		if current != nil && len(current.Evidence) <= maxNameRepairEvidence && current.Address != "" {
			candidates = append(candidates, *current)
		}
	}
	for rows.Next() {
		var id ids.ContactID
		var address string
		var evidence NameRepairEvidence
		if err := rows.Scan(&id, &address, &evidence.RawCaptureID, &evidence.Connector, &evidence.Outbound); err != nil {
			rows.Close()
			return nil, fmt.Errorf("contacts: reading the mails linked as a contact was created: %w", err)
		}
		if current == nil || current.ContactID != id {
			keep()
			current = &NameRepairCandidate{ContactID: id, Address: address}
		}
		if address != current.Address {
			current.Address = ""
		}
		current.Evidence = append(current.Evidence, evidence)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("contacts: reading the mails linked as a contact was created: %w", err)
	}
	keep()
	return candidates, nil
}

// evidenceStandsTx answers whether the mails and the address a candidate was
// paged with are still the ones that show where its name came from.
func evidenceStandsTx(ctx context.Context, tx pgx.Tx, candidate NameRepairCandidate) (bool, error) {
	live, err := mailsLinkedAtCreateTx(ctx, tx, []ids.ContactID{candidate.ContactID})
	if err != nil || len(live) != 1 {
		return false, err
	}
	return live[0].Address == candidate.Address && slices.Equal(live[0].Evidence, candidate.Evidence), nil
}
