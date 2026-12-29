// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The recheck that keeps a batch read ahead of its turn from sending a message
// to a model after it stopped qualifying.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// owedUnjudgedSQL is what makes message a one the backlog offers. The read that
// finds the messages and the check that they still qualify both ask it, so a
// message one offers is a message the other accepts.
func owedUnjudgedSQL(arg func(any) int, asOf time.Time, ruleset string, private bool) string {
	return occurredday.FromSQL("a", fmt.Sprintf("$%d", arg(owedBacklogFloor(asOf)))) + " AND " +
		`a.owed_verdict IS NULL AND ` + owedVerdictDecline.offeredSQL("a.", fmt.Sprintf("$%d", arg(ruleset))) +
		` AND ` + judgeableAudienceSQL("a", private) + ` AND ` + provenance.MailBodyCompleteSQL("a") +
		` AND NOT ` + auth.ActivityRestrictedSQL("a.id") +
		` AND ` + priorContextComplete(private)
}

// OwedStillOffered says which of these messages the backlog would still offer
// now. The pass reads several batches at once, so a message can become private,
// restricted, hidden or archived before its own batch reaches a model. This asks
// by id, with the same predicate, and never repeats the walk of the waiting queue.
func (s *Store) OwedStillOffered(ctx context.Context, ruleset string, asOf time.Time, messages []ids.UUID) (map[ids.UUID]bool, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalSystem {
		return nil, apperrors.ErrPermissionDenied
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	still := make(map[ids.UUID]bool, len(messages))
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		private, err := privateMailRequests(ctx, tx)
		if err != nil {
			return err
		}
		args := []any{messages}
		arg := func(v any) int { args = append(args, v); return len(args) }
		rows, err := tx.Query(ctx, `SELECT a.id FROM activity a WHERE a.id = ANY($1) AND a.archived_at IS NULL AND `+
			owedUnjudgedSQL(arg, asOf, ruleset, private), args...)
		if err != nil {
			return err
		}
		found, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		for _, id := range found {
			still[id] = true
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("activities: rechecking the unjudged messages still offered: %w", err)
	}
	return still, nil
}
