// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// WHO is on my team. The enumerating half of the membership question whose
// yes/no half is SharesLiveTeamWithCaller, and both answer from the same
// predicate on purpose: a board that listed somebody the yes/no read then
// refused would show a manager a name they cannot open.

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// teamRosterCap bounds one answer. A team is contacts, not a directory, and a
// manager reading a hundred names has a reporting question rather than a queue
// one.
const teamRosterCap = 100

// TeamMember is one live human seat sharing a live team with the caller.
//
// No permissions and no team name: the question this answers is "whose work may
// I look at", and which team the edge came through is not what the asker does
// next. A member of two shared teams is one member here.
type TeamMember struct {
	UserID      ids.UUID
	DisplayName string
	Email       string
	// Invited is a seat that has not signed in yet; only MembersOfTeam lists one.
	Invited bool
}

// LiveTeammatesOfCaller includes the caller even when they have no team.
// Like row scope, it checks direct membership. The bool reports a cut roster.
func (s *Service) LiveTeammatesOfCaller(ctx context.Context) ([]TeamMember, bool, error) {
	var batch pgx.Batch
	var result TeamRoster
	if err := QueueLiveTeammates(ctx, &batch, &result); err != nil {
		return nil, false, err
	}
	err := s.db.Tx(ctx, func(tx pgx.Tx) error { return tx.SendBatch(ctx, &batch).Close() })
	if err != nil {
		return nil, false, err
	}
	return result.Members, result.Cut, nil
}

// TeamRoster keeps the truncation flag with the visible seats.
type TeamRoster struct {
	Members []TeamMember
	Cut     bool
}

// QueueLiveTeammates fills the roster when the caller closes the batch.
func QueueLiveTeammates(ctx context.Context, batch *pgx.Batch, result *TeamRoster) error {
	// Refuses automatic work with no passport and a Deal Room buyer; an agent
	// reads its user's roster. The seated-identity check follows for the
	// principals admitted without a place on the chart: a background pass has
	// no team to enumerate.
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return err
	}
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() || actor.UserID.IsZero() {
		return apperrors.ErrPermissionDenied
	}
	me := ids.From[ids.UserKind](actor.UserID)
	// Put the caller first so the cap cannot hide them. One extra row
	// tells the board whether the list is complete.
	batch.Queue(`
			SELECT id, display_name, email FROM (
			  SELECT u.id, u.display_name, u.email
			    FROM team_membership ma
			    JOIN team_membership mb ON mb.team_id = ma.team_id
			    JOIN team t ON t.id = ma.team_id AND t.archived_at IS NULL
			    JOIN app_user u ON u.id = mb.user_id AND NOT u.is_agent
			                   AND `+LiveMemberSQL("u")+`
			   WHERE ma.user_id = $1
			  UNION
			  SELECT u.id, u.display_name, u.email
			    FROM app_user u
			   WHERE u.id = $1 AND NOT u.is_agent AND `+LiveMemberSQL("u")+`
			) roster
			 ORDER BY (id <> $1), display_name, id
			 LIMIT $2`, me, teamRosterCap+1).Query(func(rows pgx.Rows) error {
		defer rows.Close()
		members := []TeamMember{}
		for rows.Next() {
			var member TeamMember
			if err := rows.Scan(&member.UserID, &member.DisplayName, &member.Email); err != nil {
				return err
			}
			members = append(members, member)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		result.Cut = len(members) > teamRosterCap
		result.Members = members[:min(len(members), teamRosterCap)]
		return nil
	})
	return nil
}

// FormerTeammatesOfCaller lists the colleagues who left (deactivated, not
// archived) and still sit on a live team with the caller. A team view keeps
// counting the work they still own, marked as needing a new owner.
//
// Not part of LiveTeammatesOfCaller: that roster draws the board and decides
// whose queue a lead may open, and a departed colleague has neither.
func (s *Service) FormerTeammatesOfCaller(ctx context.Context) ([]ids.UUID, error) {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return nil, err
	}
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() || actor.UserID.IsZero() {
		return nil, apperrors.ErrPermissionDenied
	}
	var former []ids.UUID
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT DISTINCT u.id
			  FROM team_membership ma
			  JOIN team_membership mb ON mb.team_id = ma.team_id
			  JOIN team t ON t.id = ma.team_id AND t.archived_at IS NULL
			  JOIN app_user u ON u.id = mb.user_id AND NOT u.is_agent
			                 AND `+DepartedMemberSQL("u")+`
			 WHERE ma.user_id = $1
			 ORDER BY u.id`, actor.UserID)
		if err != nil {
			return err
		}
		former, err = pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		return err
	})
	return former, err
}
