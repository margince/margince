// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The leads a morning email names are part of its send basis. Home must still
// offer each one to the recipient, unchanged since the words were read.

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// mailedLeadBasis names a basis row that is a mailed lead. Its version is the
// fingerprint of the lead's owner and state.
const mailedLeadBasis = "lead_offer"

func includeMailedLeads(ctx context.Context, tx pgx.Tx, seat ids.UUID, mailed []ids.UUID, basis *sendBasis) error {
	if len(mailed) == 0 {
		return nil
	}
	visible, err := auth.VisibleSubset(ctx, tx, string(recordTypeLead), mailed)
	if err != nil {
		return err
	}
	for _, id := range mailed {
		if !visible[id] {
			basis.excluded[id] = true
			continue
		}
		fingerprint, offered, err := contacts.MailedLeadFingerprintTx(ctx, tx, id, seat, sdrTeamSeatSQL, false)
		if err != nil {
			return err
		}
		if !offered {
			basis.excluded[id] = true
			continue
		}
		basis.rows = append(basis.rows, basisRow{table: mailedLeadBasis, id: id, version: fingerprint})
	}
	return nil
}

// holdMailedLead locks the lead and refuses the reservation when its owner or
// state moved since the words were read.
func holdMailedLead(ctx context.Context, tx pgx.Tx, row basisRow, seat ids.UUID) error {
	fingerprint, offered, err := contacts.MailedLeadFingerprintTx(ctx, tx, row.id, seat, sdrTeamSeatSQL, true)
	if err != nil {
		return err
	}
	if !offered || fingerprint != row.version {
		return errSendBasisChanged
	}
	return nil
}
