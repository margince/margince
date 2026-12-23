// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webforms

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// MayClaimLeads says whether a colleague's own role lets them claim a lead,
// injected because identity owns the roles.
type MayClaimLeads func(ctx context.Context, tx pgx.Tx, user ids.UUID) (bool, error)

// WithClaimRule binds the rule for who on a team may claim its leads. Without
// it nobody may.
func (s *Store) WithClaimRule(may MayClaimLeads) *Store {
	clone := *s
	clone.mayClaim = may
	return &clone
}

// ClaimTeam is the team this form's new leads wait for. A handling plan decides
// who gets the work itself, so a form with one has no team.
func (f Form) ClaimTeam() *ids.UUID {
	if f.HandlingAutomationID != nil {
		return nil
	}
	return f.ClaimTeamID
}

// Claimants lists who may claim the leads that wait for the team.
func (s *Store) Claimants(ctx context.Context, team ids.UUID) ([]ids.UUID, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionRead); err != nil {
		return nil, err
	}
	var out []ids.UUID
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = s.claimantsTx(ctx, tx, team, "")
		return err
	})
	return out, err
}

// claimantsTx reads the members of the live team who may own a lead and whose
// role lets them claim one. The form's check and the notice's recipients come
// from this one list.
func (s *Store) claimantsTx(ctx context.Context, tx pgx.Tx, team ids.UUID, lock string) ([]ids.UUID, error) {
	if s.mayClaim == nil {
		return nil, nil
	}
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
	var out []ids.UUID
	for _, member := range members {
		may, err := s.mayClaim(ctx, tx, member)
		if err != nil {
			return nil, fmt.Errorf("webforms: reading who may claim a form's leads: %w", err)
		}
		if may {
			out = append(out, member)
		}
	}
	return out, nil
}

// checkClaimTeam refuses a team with nobody to tell, so the gap shows when the
// form is saved and not on a visitor's post. The team stays locked against an
// archive until the form is written.
func (s *Store) checkClaimTeam(ctx context.Context, tx pgx.Tx, team *ids.UUID) error {
	if team == nil {
		return nil
	}
	claimants, err := s.claimantsTx(ctx, tx, *team, "FOR SHARE OF t")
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
