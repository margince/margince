// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// SharesLiveTeamWithCallerTx keeps membership checks in the caller's mutation snapshot.
func SharesLiveTeamWithCallerTx(ctx context.Context, tx pgx.Tx, other ids.UserID) (bool, error) {
	me, err := teamMembershipHuman(ctx)
	if err != nil {
		return false, err
	}
	if me == other.UUID {
		return true, nil
	}
	shared, err := liveTeammatesTx(ctx, tx, me, []ids.UUID{other.UUID})
	return len(shared) > 0, err
}

// liveTeammatesTx is which of others share a live team with me as live seats.
// The answer for one colleague and for a set is this one statement.
func liveTeammatesTx(ctx context.Context, tx pgx.Tx, me ids.UUID, others []ids.UUID) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT mb.user_id FROM team_membership ma
 JOIN team_membership mb ON mb.team_id=ma.team_id
 JOIN team t ON t.id=ma.team_id AND t.archived_at IS NULL
 JOIN app_user u ON u.id=mb.user_id AND `+LiveMemberSQL("u")+`
 WHERE ma.user_id=$1 AND mb.user_id = ANY($2)`, me, others)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

// CallerLeadsLiveTeamTx shares the live-membership rule without taking a second connection.
func CallerLeadsLiveTeamTx(ctx context.Context, tx pgx.Tx, team ids.UUID) (bool, error) {
	me, err := teamMembershipHuman(ctx)
	if err != nil {
		return false, err
	}
	var member bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM team_membership m
 JOIN team t ON t.id=m.team_id AND t.archived_at IS NULL
 JOIN app_user u ON u.id=m.user_id AND `+LiveMemberSQL("u")+`
 WHERE (m.team_id,m.user_id)=(`+storekit.Placeholders([]ids.UUID{team, me})+`))`, team, me).Scan(&member)
	return member, err
}

// LiveTeamMembersAmongTx answers which of candidates are live members of a live
// team now, under the same rule as CallerLeadsLiveTeamTx.
func LiveTeamMembersAmongTx(ctx context.Context, tx pgx.Tx, team ids.UUID, candidates []ids.UUID) ([]ids.UUID, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT m.user_id FROM team_membership m
 JOIN team t ON t.id=m.team_id AND t.archived_at IS NULL
 JOIN app_user u ON u.id=m.user_id AND `+LiveMemberSQL("u")+`
 WHERE m.team_id=$1 AND m.user_id = ANY($2)
 ORDER BY m.user_id`, team, candidates)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

func teamMembershipHuman(ctx context.Context) (ids.UUID, error) {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return ids.Nil, err
	}
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() || actor.UserID.IsZero() {
		return ids.Nil, apperrors.ErrPermissionDenied
	}
	return actor.UserID, nil
}

// SharesLiveTeamWithCallerAmong answers which of others share a live team with
// the caller, in one read. It is SharesLiveTeamWithCaller asked of a set, under
// the same rule. Humans only, live team, live seat, no walk up parent_team_id.
// The caller shares a team with themself.
func (s *Service) SharesLiveTeamWithCallerAmong(ctx context.Context, others []ids.UUID) ([]ids.UUID, error) {
	me, err := teamMembershipHuman(ctx)
	if err != nil {
		return nil, err
	}
	var shared []ids.UUID
	rest := make([]ids.UUID, 0, len(others))
	for _, other := range others {
		if other == me {
			shared = append(shared, other)
		} else {
			rest = append(rest, other)
		}
	}
	if len(rest) == 0 {
		return shared, nil
	}
	var teammates []ids.UUID
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		teammates, err = liveTeammatesTx(ctx, tx, me, rest)
		return err
	})
	return append(shared, teammates...), err
}
