// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webforms

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// checkClaimTeam refuses a team with nobody to tell, so the gap shows when the
// form is saved and not on a visitor's post. The team stays locked against an
// archive until the form is written.
func (s *Store) checkClaimTeam(ctx context.Context, tx pgx.Tx, team *ids.UUID) error {
	if team == nil {
		return nil
	}
	members, err := teamMembers(ctx, tx, *team, "FOR SHARE OF t")
	if err != nil {
		return err
	}
	claimants, err := s.withLeadRights(ctx, tx, members)
	if err != nil {
		return err
	}
	if len(claimants) == 0 {
		return badInput(colClaimTeamID, "must be an active team with a colleague who may own leads; list teams at /v1/teams")
	}
	return nil
}

// FormsClaimedByTx names the live forms whose new leads the team claims.
// Identity asks it before it archives the team.
func FormsClaimedByTx(ctx context.Context, tx pgx.Tx, team ids.UUID) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT name FROM web_form
		WHERE claim_team_id = $1 AND archived_at IS NULL ORDER BY lower(name), id`, team)
	if err != nil {
		return nil, fmt.Errorf("webforms: reading the forms a team claims from: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// teamMembers reads the live team's members who may own a lead.
func teamMembers(ctx context.Context, tx pgx.Tx, team ids.UUID, lock string) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT u.id FROM team_membership m
		JOIN team t ON t.id = m.team_id AND t.archived_at IS NULL
		JOIN app_user u ON u.id = m.user_id
		WHERE m.team_id = $1 AND `+auth.AssigneeEligibleSQL("u")+` ORDER BY u.id `+lock, team)
	if err != nil {
		return nil, fmt.Errorf("webforms: reading a claiming team: %w", err)
	}
	members, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("webforms: reading a claiming team: %w", err)
	}
	return members, nil
}
