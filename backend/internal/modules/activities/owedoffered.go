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

// owedUnjudgedSQL is what makes a message one the backlog offers. The read and
// the recheck both ask it. A message one offers is a message the other accepts.
func owedUnjudgedSQL(arg func(any) int, asOf time.Time, ruleset string, private bool) string {
	return occurredday.FromSQL("a", fmt.Sprintf("$%d", arg(owedBacklogFloor(asOf)))) + " AND " +
		`a.owed_verdict IS NULL AND ` + owedVerdictDecline.offeredSQL("a.", fmt.Sprintf("$%d", arg(ruleset))) +
		` AND ` + judgeableAudienceSQL("a", private) + ` AND ` + provenance.MailBodyCompleteSQL("a") +
		` AND NOT ` + auth.ActivityRestrictedSQL("a.id") +
		` AND ` + priorContextComplete(private)
}

// OwedNow is what a message that the backlog still offers looks like now. Prior
// is the message shown to the model as our last one, which is the zero value
// when there is none.
type OwedNow struct {
	Version      int64
	Prior        ids.UUID
	PriorVersion int64
}

// OwedStillOffered says which of these messages the backlog would still offer
// now, with the version and prior message each one has now.
//
// The pass reads several batches at once. A message can become private,
// restricted, hidden, archived, dismissed or edited before its own batch
// reaches a model. This asks by id with the same predicate and never repeats the
// queue walk. That walk applies the thread dismissal and drops a message we
// answered, so the recheck applies both.
func (s *Store) OwedStillOffered(ctx context.Context, ruleset string, asOf time.Time, messages []ids.UUID) (map[ids.UUID]OwedNow, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalSystem {
		return nil, apperrors.ErrPermissionDenied
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	still := make(map[ids.UUID]OwedNow, len(messages))
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		private, err := privateMailRequests(ctx, tx)
		if err != nil {
			return err
		}
		args := []any{messages}
		arg := func(v any) int { args = append(args, v); return len(args) }
		query := `SELECT a.id, a.version,
			coalesce((SELECT prior.id ` + priorOutboundFrom(private) + `), '00000000-0000-0000-0000-000000000000'::uuid),
			coalesce((SELECT prior.version ` + priorOutboundFrom(private) + `), 0)
			FROM activity a WHERE a.id = ANY($1) AND a.archived_at IS NULL AND ` +
			notDismissedSQL + ` AND NOT EXISTS (SELECT 1 FROM activity later WHERE ` + ourOutboundInThisThread("later", "a") + `
			  AND (later.occurred_at, later.id) > (a.occurred_at, a.id)) AND ` + owedUnjudgedSQL(arg, asOf, ruleset, private)
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id ids.UUID
			var now OwedNow
			if err := rows.Scan(&id, &now.Version, &now.Prior, &now.PriorVersion); err != nil {
				return err
			}
			still[id] = now
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("activities: rechecking the unjudged messages still offered: %w", err)
	}
	return still, nil
}
