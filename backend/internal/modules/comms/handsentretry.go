// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/mailresend"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ResumeHandSentTx resumes a stopped delivery after its author requests a retry.
func (s *Store) ResumeHandSentTx(ctx context.Context, tx pgx.Tx, activity ids.ActivityID) (ids.UUID, error) {
	if err := auth.Require(ctx, handSentActivityField, principal.ActionUpdate); err != nil {
		return ids.UUID{}, err
	}
	if err := auth.EnsureActivityContentVisible(ctx, tx, activity.UUID); err != nil {
		return ids.UUID{}, err
	}
	if err := auth.RefuseArchived(ctx, tx, "activity", activity.UUID); err != nil {
		return ids.UUID{}, err
	}
	if err := auth.EnsureActivityWritable(ctx, tx, activity.UUID); err != nil {
		return ids.UUID{}, err
	}
	args := []any{activity}
	activityPosition := len(args)
	arg := func(value any) int { args = append(args, value); return len(args) }
	rule := mailresend.HandSent(ctx, "o", "a", arg)
	var delivery, sentCopy ids.UUID
	var attempts int
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT o.id,o.sent_by_hand_activity_id,o.attempts FROM comms_outbound o %s WHERE o.activity_id=$%d AND %s FOR UPDATE OF o`, rule.JoinSQL(), activityPosition, rule.EligibleSQL()), args...).Scan(&delivery, &sentCopy, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.UUID{}, apperrors.ErrNotFound
	}
	if err != nil {
		return ids.UUID{}, fmt.Errorf("comms: reading stopped hand-sent copy: %w", err)
	}
	tag, err := tx.Exec(ctx, `UPDATE comms_outbound SET status='pending',reason=NULL,parked_at=NULL,
 attempts=0 WHERE id=@id AND status='parked' AND reason='sent_by_hand'`, pgx.NamedArgs{"id": delivery})
	if err != nil {
		return ids.UUID{}, err
	}
	if tag.RowsAffected() != 1 {
		return ids.UUID{}, fmt.Errorf("the delivery changed before it could be resumed. Refresh the email and try again: %w", apperrors.ErrConflict)
	}

	audit, err := storekit.Audit(ctx, tx, "update", "comms_outbound", delivery,
		map[string]any{handSentStatusField: StatusParked, parkReasonColumn: SentByHandReason, "attempts": attempts},
		map[string]any{handSentStatusField: StatusPending, parkReasonColumn: nil, "attempts": 0})
	if err != nil {
		return ids.UUID{}, err
	}

	if err := storekit.EmitEvent(ctx, tx, audit, activity.UUID, crmcontracts.PublicEventActivityUpdated{ChangedFields: crmcontracts.PublicEventActivityChangedFields{DeliveryChanged: new(true)}}); err != nil {
		return ids.UUID{}, err
	}
	return delivery, nil
}
