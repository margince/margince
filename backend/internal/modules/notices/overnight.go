// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	// ClassOvernight holds what became of the work a member has prepared overnight.
	ClassOvernight = "overnight"
	// KindOvernightStopped tells a member that something they turned on is no
	// longer prepared for them.
	KindOvernightStopped = "overnight_stopped"
)

// OvernightStoppedKey names one stop, so its member is told of it once.
func OvernightStoppedKey(stop string) string { return KindOvernightStopped + ":" + stop }

// ReadOvernightStopped counts what a member was told about a stop as read, once
// nothing of theirs is stopped any more.
func (s *Store) ReadOvernightStopped(ctx context.Context, tx pgx.Tx, member ids.UserID) error {
	if _, err := tx.Exec(ctx, `
		UPDATE notice SET read_at = now()
		 WHERE recipient_user_id = $1 AND kind = $2 AND retracted_at IS NULL AND read_at IS NULL`,
		member, KindOvernightStopped); err != nil {
		return fmt.Errorf("notices: reading what a member was told about a stop: %w", err)
	}
	return nil
}
