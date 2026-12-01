// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Who are my teammates?
//
// One question with four askers, in three shapes. The Worklist asks the yes/no
// shape to decide whether a team-scoped reader may open a named contact's queue;
// coaching asks the same one to decide whether a lead may put a notice in
// somebody's queue; the team board asks the enumerating shape to draw its rows;
// the team's frozen week asks the by-team-id shape, because a snapshot names a
// team rather than a contact. All four read through this one seam rather than
// each deriving membership for itself — two derivations would drift, and the
// pair that drifts here is "may I see your day" against "may I speak into it".
//
// The two shapes answer from the same predicate inside identity, which is the
// property the board depends on: a name this seam lists is a queue the same seam
// will open.
//
// identity owns team_membership. The typed ids stay inside that module; the
// callers speak raw uuids, exactly as the row-scope seams do.

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type teammatesSeam struct{ svc *identity.Service }

// newTeammatesSeam builds the membership reader over the identity module.
func newTeammatesSeam(pool *pgxpool.Pool) teammatesSeam {
	return teammatesSeam{svc: identity.NewService(pool)}
}

// SharesLiveTeamWithCaller carries no caller argument on purpose: identity reads
// the asker from the principal, so neither consumer can ask about an edge its
// caller is not an end of.
func (t teammatesSeam) SharesLiveTeamWithCaller(ctx context.Context, other ids.UUID) (bool, error) {
	return t.svc.SharesLiveTeamWithCaller(ctx, ids.From[ids.UserKind](other))
}

// SharesLiveTeamWithCallerAmong is the same question asked of a set, so a read
// that checks a whole roster costs one statement instead of one per member.
func (t teammatesSeam) SharesLiveTeamWithCallerAmong(ctx context.Context, others []ids.UUID) ([]ids.UUID, error) {
	return t.svc.SharesLiveTeamWithCallerAmong(ctx, others)
}

// CallerLeadsLiveTeam names a TEAM rather than a contact, which is the shape the
// frozen team week needs: its subject is a team id off the request, and the
// question is whether the reader belongs to it.
func (t teammatesSeam) CallerLeadsLiveTeam(ctx context.Context, team ids.UUID) (bool, error) {
	return t.svc.CallerLeadsLiveTeam(ctx, team)
}

// LiveTeammatesOfCaller carries no caller argument for the same reason: identity
// reads the asker from the principal, so nobody can enumerate a team they are
// not on.
//
// The email address identity returns is dropped here. The board prints a name
// and links by id, and carrying an address it never draws would publish every
// colleague's address through a surface with no reason to hold one.
func (t teammatesSeam) LiveTeammatesOfCaller(ctx context.Context) ([]attention.TeamMember, bool, error) {
	members, cut, err := t.svc.LiveTeammatesOfCaller(ctx)
	if err != nil {
		return nil, false, err
	}
	out := make([]attention.TeamMember, 0, len(members))
	for _, member := range members {
		out = append(out, attention.TeamMember{
			UserID:      member.UserID,
			DisplayName: member.DisplayName,
		})
	}
	return out, cut, nil
}

// FormerTeammatesOfCaller passes identity's answer through: colleagues who left
// and still sit on a live team with the caller.
func (t teammatesSeam) FormerTeammatesOfCaller(ctx context.Context) ([]ids.UUID, error) {
	return t.svc.FormerTeammatesOfCaller(ctx)
}

// MembersOfTeam names a team rather than reading the caller's own, and drops the
// address for the reason LiveTeammatesOfCaller does.
func (t teammatesSeam) MembersOfTeam(ctx context.Context, team ids.UUID) ([]attention.TeamMember, bool, error) {
	members, cut, err := t.svc.MembersOfTeam(ctx, team)
	if err != nil {
		return nil, false, err
	}
	out := make([]attention.TeamMember, 0, len(members))
	for _, member := range members {
		out = append(out, attention.TeamMember{UserID: member.UserID, DisplayName: member.DisplayName, Invited: member.Invited})
	}
	return out, cut, nil
}
