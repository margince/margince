// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package approvals

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// reconfirmCardReason is the audit reason on a withdrawn reconfirmation card.
const reconfirmCardReason = "Margince no longer asks the record owner to reconfirm a team-chat summary"

// reconfirmCardScope selects the commitment proposals a chat summary once
// staged to ask the record owner a question. The flag is the stored payload key.
const reconfirmCardScope = `FROM approval WHERE kind = @kind AND status = 'pending' AND proposed_change->>'reconfirm_source' = 'true'`

// EstimateReconfirmCards bounds the withdrawal task's work.
func EstimateReconfirmCards(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
	if err := auth.Require(ctx, "data_task", principal.ActionRead); err != nil {
		return 0, false, err
	}
	var count int64
	err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT id `+reconfirmCardScope+` LIMIT @cap) candidates`,
		pgx.NamedArgs{approvalKeyKind: kindCommitmentTask, capArg: maximum + 1}).Scan(&count)
	return min(count, maximum), count > maximum, err
}

// WithdrawReconfirmCardsTx closes each pending reconfirmation card through the
// approvals writer, so every surface that lists approvals stops showing it.
func WithdrawReconfirmCardsTx(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
	return withdrawPendingBatch(ctx, tx, in, pendingWithdrawal{
		scope: reconfirmCardScope, args: pgx.NamedArgs{approvalKeyKind: kindCommitmentTask},
		noun: "reconfirmation cards", reason: reconfirmCardReason,
	})
}
