// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealseats

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	assignmentsapi "github.com/margince/margince/backend/internal/contracts/assignments"
	"github.com/margince/margince/backend/internal/modules/assignments"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Source is what a seat Margince added carries as its source, on the
// stakeholder edge and on the assignment alike. The card reads it to mark the
// seat.
const Source = assignments.AutomaticSource

// teamRoleKey is the built-in role a colleague is seated in. An administrator
// who turns the role off turns off seating colleagues.
const teamRoleKey = "deal_team"

// seat writes everyone the deal names who has never held a seat on it. A seat
// someone removed is archived, not deleted, so it still counts as held and the
// contact or colleague is not added back. The activity that fired, if any, is
// always read, however old it is.
func (t *Trigger) seat(ctx context.Context, tx pgx.Tx, dealID, fired ids.UUID) error {
	if err := storekit.LockWriteIdentity(ctx, tx, Source, dealID.String()); err != nil {
		return err
	}
	d, err := readDeal(ctx, tx, dealID)
	d.fired = fired
	if err != nil || !d.open {
		return err
	}
	f, err := readFound(ctx, tx, d)
	if err != nil {
		return err
	}
	newContacts, err := neverSeated(ctx, tx, `SELECT contact_id FROM relationship
		WHERE kind = 'deal_stakeholder' AND deal_id = $1`, d.id, f.contacts)
	if err != nil {
		return err
	}
	for _, contact := range newContacts {
		if err := t.seatContact(ctx, tx, d.id, contact); err != nil {
			return err
		}
	}
	return t.seatColleagues(ctx, tx, d, f.colleagues)
}

func (t *Trigger) seatContact(ctx context.Context, tx pgx.Tx, dealID, contact ids.UUID) error {
	contactID := ids.From[ids.ContactKind](contact)
	dealRef := ids.From[ids.DealKind](dealID)
	return refusalSkips(ctx, tx, func(tx pgx.Tx) error {
		_, err := t.contacts.CreateRelationshipTx(ctx, tx, contacts.CreateRelationshipInput{
			Kind: "deal_stakeholder", ContactID: &contactID, DealID: &dealRef, Source: Source,
		})
		return err
	})
}

func (t *Trigger) seatColleagues(ctx context.Context, tx pgx.Tx, d deal, found []ids.UUID) error {
	var role ids.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM record_role
		WHERE key = $1 AND active AND 'deal' = ANY(record_types) AND 'user' = ANY(assignee_kinds)`, teamRoleKey).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("dealseats: reading the team role: %w", err)
	}
	newColleagues, err := neverSeated(ctx, tx, `SELECT user_id FROM record_assignment
		WHERE deal_id = $1 AND user_id IS NOT NULL`, d.id, found)
	if err != nil {
		return err
	}
	for _, colleague := range newColleagues {
		if d.ownerID != nil && *d.ownerID == colleague {
			continue
		}
		err := refusalSkips(ctx, tx, func(tx pgx.Tx) error {
			_, err := assignments.CreateAssignmentTx(ctx, tx, assignments.CreateAssignmentInput{
				RecordType: assignmentsapi.AssignmentRecordTypeDeal, RecordID: d.id,
				SubjectKind: assignmentsapi.AssignmentSubjectKindUser, SubjectID: colleague,
				RoleID: role, Source: Source,
			})
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// neverSeated leaves out of found everyone the query answers for the deal,
// archived rows included.
func neverSeated(ctx context.Context, tx pgx.Tx, held string, dealID ids.UUID, found []ids.UUID) ([]ids.UUID, error) {
	if len(found) == 0 {
		return nil, nil
	}
	had, err := idList(ctx, tx, held, dealID)
	if err != nil {
		return nil, err
	}
	seen := map[ids.UUID]bool{}
	for _, id := range had {
		seen[id] = true
	}
	var out []ids.UUID
	for _, id := range found {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

// refusalSkips runs one seat write under a savepoint. A seat the deal refuses,
// such as one on a deal under legal hold, is left out and the others still
// land. Any other failure fails the whole reading, so the event is redelivered.
func refusalSkips(ctx context.Context, tx pgx.Tx, write func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, tx, write)
	for _, skipped := range []error{apperrors.ErrPermissionDenied, apperrors.ErrNotFound, apperrors.ErrArchived, apperrors.ErrConflict} {
		if errors.Is(err, skipped) {
			return nil
		}
	}
	return err
}
