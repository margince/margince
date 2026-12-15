// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The leads a morning email names are part of its send basis. Home must still
// list each one for the recipient, unchanged since the words were read.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// mailedLeadBasis names a basis row that is a mailed lead. Its version is the
// fingerprint of what puts the lead on Home. The hold locks the lead, and the
// second reading of the basis compares the fingerprint.
const mailedLeadBasis = "home_lead"

func includeMailedLeads(ctx context.Context, tx pgx.Tx, seat ids.UUID, mailed []ids.UUID, now time.Time, basis *sendBasis) error {
	if len(mailed) == 0 {
		return nil
	}
	listed, err := contacts.MailedLeadsTx(ctx, tx, seat, mailed, now.UTC(), sdrTeamSeatSQL)
	if err != nil {
		return err
	}
	for _, id := range mailed {
		fingerprint, ok := listed[id]
		if !ok {
			basis.excluded[id] = true
			continue
		}
		basis.rows = append(basis.rows, basisRow{table: mailedLeadBasis, id: id, version: fingerprint})
	}
	return nil
}
