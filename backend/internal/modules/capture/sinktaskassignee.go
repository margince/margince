// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// checkTaskAssignee holds a task filed for a colleague to the rule a user
// assigning one meets. A task already filed under this key is a replay. Its
// assignee was judged once and may have left since, and that is no reason to
// refuse the unit's retry.
func (s *Sink) checkTaskAssignee(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields) error {
	if fields.NextWorkday && (fields.DueAt.IsZero() || fields.SourceActivityID == "") {
		return apperrors.ErrInvalidArgument
	}
	if fields.SourceActivityID != "" {
		if err := checkMessageSource(ctx, tx, rec, fields); err != nil {
			return err
		}
	}
	if fields.AssigneeID.IsZero() {
		return nil
	}
	var filed bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM activity WHERE source_system = $1 AND source_id = $2)`,
		rec.NaturalKey.SourceSystem, rec.NaturalKey.SourceID).Scan(&filed); err != nil {
		return fmt.Errorf("capture: task replay lookup: %w", err)
	}
	if filed {
		return nil
	}
	if s.taskAssignee == nil {
		return errors.New("capture: this role files no task for a colleague")
	}
	return s.taskAssignee(ctx, tx, ids.From[ids.UserKind](fields.AssigneeID))
}

func checkMessageSource(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields) error {
	source, parseErr := ids.Parse(fields.SourceActivityID)
	if parseErr != nil {
		return apperrors.ErrInvalidArgument
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.OnBehalfOf.IsZero() || actor.OnBehalfOf != fields.AssigneeID || fields.Kind != "task" {
		return apperrors.ErrPermissionDenied
	}
	var ours bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM activity m JOIN audit_log receipt ON receipt.entity_id=m.id
 WHERE receipt.entity_type='activity' AND receipt.action='create' AND receipt.actor_id=@actor
 AND receipt.on_behalf_of=@owner AND m.id=@source AND m.kind='message' AND m.source_system=@system)`,
		pgx.StrictNamedArgs{"actor": actor.ID, notesOwnerArg: fields.AssigneeID, sqlArgSource: source, "system": rec.NaturalKey.SourceSystem}).Scan(&ours)
	if err != nil {
		return err
	}
	if !ours {
		return apperrors.ErrNotFound
	}
	return auth.EnsureActivityContentVisibleLive(ctx, tx, source)
}
