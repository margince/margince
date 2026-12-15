// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// What a morning email holds about a lead it names.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// MailedLeadFingerprintTx fingerprints the facts a mailed lead line rests on:
// its owner, its row version, its status and its first reply. offered says Home
// may still list the open lead for the seat. The seat owns it, or nobody does
// and the seat may take it while its reply is owed. onTeam is the predicate
// HomeLeadsTx takes, on the seat bound as $1. lock takes a share lock on the
// row, so a concurrent change waits for the send's reservation.
func MailedLeadFingerprintTx(ctx context.Context, tx pgx.Tx, lead, seat ids.UUID, onTeam string, lock bool) (fingerprint int64, offered bool, err error) {
	if err := auth.Require(ctx, leadEntity, principal.ActionRead); errors.Is(err, apperrors.ErrPermissionDenied) {
		return 0, false, nil
	} else if err != nil {
		return 0, false, err
	}
	suffix := ""
	if lock {
		suffix = " FOR SHARE OF lead"
	}
	err = tx.QueryRow(ctx, `SELECT ('x' || substr(md5(concat_ws(':', coalesce(owner_id::text, 'none'), version, status, coalesce(first_response_at::text, 'none'))), 1, 16))::bit(64)::bigint,
			`+homeLeadOpenSQL+` AND (owner_id IS NOT DISTINCT FROM $1 OR (owner_id IS NULL AND $3 AND `+leadOwesAReplySQL+` AND `+onTeam+`))
		FROM lead WHERE id = $2`+suffix, seat, lead, auth.Allows(ctx, leadEntity, principal.ActionUpdate)).Scan(&fingerprint, &offered)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("contacts: fingerprinting a lead a morning names: %w", err)
	}
	return fingerprint, offered, nil
}
