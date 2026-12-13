// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The deals a morning email names are part of its send basis. The recipient
// must still own and read each one, and its stored standing must be the one the
// words were read from.

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// mailedDealBasis names a basis row that is a mailed deal. Its version is the
// fingerprint of the deal's owner and standing.
const mailedDealBasis = "deal_standing"

func includeMailedDeals(ctx context.Context, tx pgx.Tx, seat ids.UUID, mailed []ids.UUID, basis *sendBasis) error {
	if len(mailed) == 0 {
		return nil
	}
	visible, err := auth.VisibleSubset(ctx, tx, string(recordTypeDeal), mailed)
	if err != nil {
		return err
	}
	for _, id := range mailed {
		if !visible[id] {
			basis.excluded[id] = true
			continue
		}
		fingerprint, owned, err := deals.MailedDealFingerprintTx(ctx, tx, id, seat, false)
		if err != nil {
			return err
		}
		if !owned {
			basis.excluded[id] = true
			continue
		}
		basis.rows = append(basis.rows, basisRow{table: mailedDealBasis, id: id, version: fingerprint})
	}
	return nil
}

// holdMailedDeal locks the deal and refuses the reservation when its owner or
// standing moved since the words were read.
func holdMailedDeal(ctx context.Context, tx pgx.Tx, row basisRow, seat ids.UUID) error {
	fingerprint, owned, err := deals.MailedDealFingerprintTx(ctx, tx, row.id, seat, true)
	if err != nil {
		return err
	}
	if !owned || fingerprint != row.version {
		return errSendBasisChanged
	}
	return nil
}
