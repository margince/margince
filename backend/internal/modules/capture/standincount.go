// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

// StandInHeldConversationsTx counts the held conversations of a deactivated
// member that a stand-in could open and the team cannot read now. It counts
// threads, not messages, and ignores which records a particular stand-in may
// open, so it names no thread and no record. An active member holds none.
func StandInHeldConversationsTx(ctx context.Context, tx pgx.Tx, member ids.UUID) (int, error) {
	var count int
	err := tx.QueryRow(ctx, `
		SELECT count(DISTINCT a.thread_key)
		  FROM capture_import ci
		  JOIN app_user departed ON departed.id = ci.user_id AND departed.status = 'deactivated' AND departed.removed_at IS NULL
		  JOIN activity a ON a.id = ci.activity_id
		 WHERE ci.user_id = $1 AND a.archived_at IS NULL AND a.restricted_at IS NULL
		   AND NOT `+auth.WorkspaceAudienceSQL("a")+`
		   AND `+threadverdict.StandInMayOpenSQL("a", "ci"), member).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("capture: counting a departed member's held conversations: %w", err)
	}
	return count, nil
}
