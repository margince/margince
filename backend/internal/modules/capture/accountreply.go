// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RecordAccountReplyTx records a reply sent from Margince as a business
// account as the seat's own import, under the seat's posture. The reply is then
// read as the account's captured messages are. The seat's reader team of the
// moment reads it, and a team the seat moved away from does not.
func RecordAccountReplyTx(ctx context.Context, tx pgx.Tx, reply ids.ActivityID, seat ids.UUID) error {
	ctx = withSharedMailbox(withChatSeat(ctx, seat), seat)
	birth, err := chatPostureTx(ctx, tx, birthDecision{}, "")
	if err != nil {
		return err
	}
	return recordImportTx(ctx, tx, reply, ids.Nil, "", birth, time.Time{}, time.Time{}, nil, "")
}
