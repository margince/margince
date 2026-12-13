// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// What a morning email holds about a deal it names.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// MailedDealFingerprintTx fingerprints the facts a mailed deal line rests on:
// its owner, its row version, its status and its stored standing. owned says
// the seat still owns the open deal. lock takes a share lock on the row, so a
// concurrent change waits for the send's reservation.
func MailedDealFingerprintTx(ctx context.Context, tx pgx.Tx, deal, seat ids.UUID, lock bool) (fingerprint int64, owned bool, err error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return 0, false, err
	}
	suffix := ""
	if lock {
		suffix = " FOR SHARE OF d"
	}
	err = tx.QueryRow(ctx, `SELECT ('x' || substr(md5(concat_ws(':', d.owner_id, d.version, d.status, d.archived_at IS NOT NULL,
			d.standing_version, d.standing_state, d.standing_due_at, d.standing_event_at, d.standing::text)), 1, 16))::bit(64)::bigint,
			d.owner_id = $2 AND d.status = 'open' AND d.archived_at IS NULL
		FROM deal d WHERE d.id = $1`+suffix, deal, seat).Scan(&fingerprint, &owned)
	if err == pgx.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("deals: fingerprinting a deal a morning names: %w", err)
	}
	return fingerprint, owned, nil
}
