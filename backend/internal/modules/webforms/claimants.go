// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webforms

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
)

// The codes that refuse a colleague or their number.
const (
	codeNoLeadRights     = "colleague_may_not_edit_leads"
	codeNotActive        = "colleague_not_active"
	codeTooManyClaimants = "too_many_colleagues"
)

// colleagueRefusedError names the colleague a form may not name, since its field
// can hold several. An inactive one has not signed in yet, or has left.
type colleagueRefusedError struct {
	field, name string
	inactive    bool
}

func (e *colleagueRefusedError) Error() string {
	if e.inactive {
		return e.field + ": must be active colleagues; " + e.name + " is not"
	}
	return e.field + ": must be colleagues whose role may edit leads and read activities; " + e.name + " is not"
}

// MayClaimLeads says whether a colleague's own role lets them claim a lead,
// injected because identity owns the roles.
type MayClaimLeads func(ctx context.Context, tx pgx.Tx, user ids.UUID) (bool, error)

// WithClaimRule binds the rule for who may claim a form's leads. Without it
// nobody may.
func (s *Store) WithClaimRule(may MayClaimLeads) *Store {
	clone := *s
	clone.mayClaim = may
	return &clone
}

// HandsOut says this form's new leads wait for several colleagues or a team. A
// handling plan decides who gets the work itself, so a form with one does not.
func (f Form) HandsOut() bool {
	return f.HandlingAutomationID == nil && (f.ClaimTeamID != nil || len(f.ClaimantIDs) > 0)
}

// HandsOutPost says a lead nobody has waits for the form's colleagues, given when
// its post was filed. After the form went to a single owner, the leads from
// before that still wait, for that owner. leadinquiry.go holds the same rule in SQL.
func (f Form) HandsOutPost(filed time.Time) bool {
	return f.HandsOut() || f.HandlingAutomationID == nil && f.OwnerID != nil && f.HandedOutUntil != nil && filed.Before(*f.HandedOutUntil)
}

// Claimants lists the colleagues the form names, or its team, who may claim a
// lead now.
func (s *Store) Claimants(ctx context.Context, form Form) ([]ids.UUID, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionRead); err != nil {
		return nil, err
	}
	if form.HandlingAutomationID != nil {
		return nil, nil
	}
	var out []ids.UUID
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		candidates, err := form.candidates(ctx, tx)
		if err != nil {
			return err
		}
		out, err = s.withLeadRights(ctx, tx, candidates)
		return err
	})
	return out, err
}

func (f Form) candidates(ctx context.Context, tx pgx.Tx) ([]ids.UUID, error) {
	if f.ClaimTeamID != nil {
		return teamMembers(ctx, tx, *f.ClaimTeamID, "")
	}
	return activeColleagues(ctx, tx, f.named(), "")
}

// named lists the colleagues the form names itself.
func (f Form) named() []ids.UUID {
	if f.OwnerID != nil {
		return []ids.UUID{*f.OwnerID}
	}
	return f.ClaimantIDs
}

// activeColleagues keeps the colleagues who may own a lead.
func activeColleagues(ctx context.Context, tx pgx.Tx, named []ids.UUID, lock string) ([]ids.UUID, error) {
	if len(named) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT u.id FROM app_user u
		WHERE u.id = ANY($1) AND `+auth.AssigneeEligibleSQL("u")+` ORDER BY u.id `+lock, named)
	if err != nil {
		return nil, fmt.Errorf("webforms: reading a form's colleagues: %w", err)
	}
	active, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("webforms: reading a form's colleagues: %w", err)
	}
	return active, nil
}

// withLeadRights keeps the colleagues whose role lets them claim a lead. The
// form's check and the notice's recipients come from this one rule.
func (s *Store) withLeadRights(ctx context.Context, tx pgx.Tx, colleagues []ids.UUID) ([]ids.UUID, error) {
	if s.mayClaim == nil {
		return nil, nil
	}
	var out []ids.UUID
	for _, colleague := range colleagues {
		may, err := s.mayClaim(ctx, tx, colleague)
		if err != nil {
			return nil, fmt.Errorf("webforms: reading who may claim a form's leads: %w", err)
		}
		if may {
			out = append(out, colleague)
		}
	}
	return out, nil
}

// holdRoles keeps every role as it is until the form that names somebody is saved.
// It comes before the form's own lock, as in a change of a member.
func (s *Store) holdRoles(ctx context.Context, tx pgx.Tx, owner *ids.UUID, claimants []ids.UUID) error {
	if s.mayClaim == nil || owner == nil && len(claimants) == 0 {
		return nil
	}
	return auth.LockAssigneeRoles(ctx, tx)
}

// checkLeadRights refuses a colleague the change adds who could not work the
// leads. So the gap shows when the form is saved, not on a visitor's post.
// One who lost the right since stays, or they would block every other change.
func (s *Store) checkLeadRights(ctx context.Context, tx pgx.Tx, current, next Form) error {
	added := slices.DeleteFunc(slices.Clone(next.ClaimantIDs), func(id ids.UUID) bool { return slices.Contains(current.ClaimantIDs, id) })
	if next.OwnerID != nil && !sameID(current.OwnerID, next.OwnerID) {
		added = append(added, *next.OwnerID)
	}
	// The lock keeps a colleague from being removed until the form names them.
	active, err := activeColleagues(ctx, tx, added, "FOR KEY SHARE OF u")
	if err != nil {
		return err
	}
	able, err := s.withLeadRights(ctx, tx, active)
	if err != nil {
		return err
	}
	for _, id := range next.ClaimantIDs {
		if slices.Contains(added, id) && !slices.Contains(able, id) {
			return refuseColleague(ctx, tx, colClaimantIDs, id)
		}
	}
	if next.OwnerID == nil || !slices.Contains(added, *next.OwnerID) {
		return nil
	}
	if unable, err := s.ownerLacksRights(ctx, tx, *next.OwnerID); err != nil || !unable {
		return err
	}
	return refuseColleague(ctx, tx, colOwnerID, *next.OwnerID)
}

// refuseColleague says why: they are not active, or their role or seat could not
// work a lead. An owner may be named before they first sign in.
func refuseColleague(ctx context.Context, tx pgx.Tx, field string, colleague ids.UUID) error {
	var name string
	var inactive bool
	err := tx.QueryRow(ctx, `SELECT u.display_name, NOT (`+workforce.LiveMemberSQL("u")+`) FROM app_user u WHERE u.id = $1`, colleague).Scan(&name, &inactive)
	if errors.Is(err, pgx.ErrNoRows) {
		return badInput(field, "%s is no colleague", colleague)
	}
	if err != nil {
		return fmt.Errorf("webforms: naming a refused colleague: %w", err)
	}
	return &colleagueRefusedError{field: field, name: name, inactive: inactive && field == colClaimantIDs}
}

// ownerLacksRights says a colleague who may own a new lead has a role that could
// not work it. That covers one who was invited and has not signed in yet.
func (s *Store) ownerLacksRights(ctx context.Context, tx pgx.Tx, owner ids.UUID) (bool, error) {
	if s.mayClaim == nil {
		return false, nil
	}
	if may, err := mayOwnNewLead(ctx, tx, owner); err != nil || !may {
		return false, err
	}
	able, err := s.withLeadRights(ctx, tx, []ids.UUID{owner})
	return len(able) == 0, err
}

// MarkIdle notes on each form which of its named colleagues can take no lead now.
func (s *Store) MarkIdle(ctx context.Context, forms []Form) error {
	var named []ids.UUID
	for _, form := range forms {
		named = append(named, form.named()...)
	}
	if named = distinct(named); len(named) == 0 {
		return nil
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		active, err := activeColleagues(ctx, tx, named, "")
		if err != nil {
			return err
		}
		able, err := s.withLeadRights(ctx, tx, active)
		if err != nil {
			return err
		}
		for i, form := range forms {
			forms[i].IdleIDs = slices.DeleteFunc(slices.Clone(form.named()), func(id ids.UUID) bool { return slices.Contains(able, id) })
			if form.OwnerID == nil || slices.Contains(active, *form.OwnerID) {
				continue
			}
			invited, err := mayOwnNewLead(ctx, tx, *form.OwnerID)
			if err != nil {
				return err
			}
			if !invited {
				continue
			}
			if unable, err := s.ownerLacksRights(ctx, tx, *form.OwnerID); err != nil {
				return err
			} else if !unable {
				forms[i].IdleIDs = nil
			}
		}
		return nil
	})
}

// mayOwnNewLead asks what the lead writer asks of a new lead's owner. It also
// admits an invited colleague who has not signed in yet.
func mayOwnNewLead(ctx context.Context, tx pgx.Tx, owner ids.UUID) (bool, error) {
	err := auth.EnsureNewRecordOwner(ctx, tx, owner)
	if _, refused := errors.AsType[*auth.AssigneeNotAllowedError](err); refused {
		return false, nil
	}
	return err == nil, err
}
