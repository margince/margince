// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package assignments

// Making, moving and ending a responsibility.
//
// Every verb here takes its authority from the PARENT record, never from a
// permission of this module's own: being allowed to edit a deal is what being
// allowed to staff it means. The role is locked while it is validated, so a
// retirement committing mid-write cannot slip a withdrawn role through.

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	assignmentsapi "github.com/margince/margince/backend/internal/contracts/assignments"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

const assignmentTable = "record_assignment"

// CreateAssignmentInput is the create call's arguments. The parent is a
// (type, id) pair from the route; the store resolves it to the typed FK arm.
type CreateAssignmentInput struct {
	RecordType  assignmentsapi.AssignmentRecordType
	RecordID    ids.UUID
	SubjectKind assignmentsapi.AssignmentSubjectKind
	SubjectID   ids.UUID
	RoleID      ids.UUID
	// Source names what wrote the assignment; empty is a human in the UI. The
	// HTTP handler never sets it, so a request cannot claim to be Margince.
	Source string
}

// UpdateAssignmentInput is the reassign call's arguments; a nil field is one
// the request did not mention. The parent is deliberately absent: an assignment
// never moves between records, because moving one is indistinguishable from
// ending it here and starting it there, and the latter keeps the history.
type UpdateAssignmentInput struct {
	SubjectKind *assignmentsapi.AssignmentSubjectKind
	SubjectID   *ids.UUID
	RoleID      *ids.UUID
}

// CreateAssignment makes a colleague or team responsible for a record.
func (s *Store) CreateAssignment(
	ctx context.Context, in CreateAssignmentInput,
) (assignmentsapi.RecordAssignment, error) {
	var out assignmentsapi.RecordAssignment
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = CreateAssignmentTx(ctx, tx, in)
		return err
	})
	return out, err
}

// CreateAssignmentTx is CreateAssignment inside a transaction the caller holds.
func CreateAssignmentTx(
	ctx context.Context, tx pgx.Tx, in CreateAssignmentInput,
) (assignmentsapi.RecordAssignment, error) {
	// captured_by comes from the authenticated principal, never from the request
	// body: who staffed a record is a fact about the session, and a caller who
	// could name someone else as the actor could forge that history.
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return assignmentsapi.RecordAssignment{}, err
	}
	source := in.Source
	if source == "" {
		source = sourceHuman
	}
	// Authority first, and on the parent: a caller who cannot write the
	// record learns nothing about it, not even whether it exists.
	if err := ensureParentWritable(ctx, tx, in.RecordType, in.RecordID); err != nil {
		return assignmentsapi.RecordAssignment{}, err
	}
	if err := ensureAssignableRole(ctx, tx, in.RoleID, in.RecordType, in.SubjectKind); err != nil {
		return assignmentsapi.RecordAssignment{}, err
	}
	if err := ensureSubjectAssignable(ctx, tx, in.SubjectKind, in.SubjectID); err != nil {
		return assignmentsapi.RecordAssignment{}, err
	}
	id := ids.NewV7()
	company, deal, project := parentArms(in.RecordType, in.RecordID)
	user, team := subjectArms(in.SubjectKind, in.SubjectID)
	_, err = tx.Exec(ctx,
		`INSERT INTO record_assignment
		   (id, company_id, deal_id, project_id, user_id, team_id, role_id, source, captured_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		id, company, deal, project, user, team, in.RoleID, source, by)
	if storekit.IsUniqueViolation(err) {
		// The live-uniqueness index fired: this subject already holds this
		// role on this record. It is already there.
		return assignmentsapi.RecordAssignment{}, apperrors.ErrConflict
	}
	if err != nil {
		return assignmentsapi.RecordAssignment{}, fmt.Errorf("insert record assignment: %w", err)
	}
	auditID, err := storekit.Audit(ctx, tx, "create", "record_assignment", id, nil,
		map[string]any{
			"record_type":    string(in.RecordType),
			"record_id":      in.RecordID.String(),
			fieldSubjectKind: string(in.SubjectKind),
			"subject_id":     in.SubjectID.String(),
			"role_id":        in.RoleID.String(),
		})
	if err != nil {
		return assignmentsapi.RecordAssignment{}, err
	}
	out, err := readAssignment(ctx, tx, id)
	if err != nil {
		return assignmentsapi.RecordAssignment{}, err
	}
	return out, storekit.EmitEvent(ctx, tx, auditID, id, eventsapi.InternalEventRecordAssignmentCreated{})
}

// UpdateAssignment hands a responsibility to someone else, or changes its role.
func (s *Store) UpdateAssignment(ctx context.Context, id ids.UUID, in UpdateAssignmentInput) (assignmentsapi.RecordAssignment, error) {
	var out assignmentsapi.RecordAssignment
	err := s.tx(ctx, func(tx pgx.Tx) error {
		before, err := lockAssignment(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := auth.RefuseArchived(ctx, tx, assignmentTable, before.ID); err != nil {
			return err
		}
		out, err = updateAssignmentTx(ctx, tx, before, in)
		return err
	})
	return out, err
}

func updateAssignmentTx(ctx context.Context, tx pgx.Tx, before assignmentRow, in UpdateAssignmentInput) (assignmentsapi.RecordAssignment, error) {
	var out assignmentsapi.RecordAssignment
	var err error
	// Authority follows the stored parent, so a supplied record cannot admit a different assignment.
	kind, subject := before.SubjectKind, before.SubjectID
	if in.SubjectKind != nil {
		kind = *in.SubjectKind
	}
	if in.SubjectID != nil {
		subject = *in.SubjectID
	}
	role := before.RoleID
	if in.RoleID != nil {
		role = *in.RoleID
	}
	if err := ensureAssignableRole(ctx, tx, role, before.RecordType, kind); err != nil {
		return out, err
	}
	if err := ensureSubjectAssignable(ctx, tx, kind, subject); err != nil {
		return out, err
	}
	user, team := subjectArms(kind, subject)
	patch := storekit.NewPatch()
	beforeUser, beforeTeam := subjectArms(before.SubjectKind, before.SubjectID)
	patch.Set("user_id", beforeUser, user)
	patch.Set("team_id", beforeTeam, team)
	patch.Set("role_id", before.RoleID, role)
	if patch.Empty() {
		out, err = readAssignment(ctx, tx, before.ID)
		return out, err
	}
	if err := patch.ApplyWithVersion(ctx, tx, assignmentTable, before.ID, before.Version); err != nil {
		// The live-uniqueness index fires when the reassignment would put a
		// subject where that subject already holds this role. "Already
		// there" is a conflict the caller can act on, not a server fault.
		if storekit.IsUniqueViolation(err) {
			return out, apperrors.ErrConflict
		}
		return out, err
	}
	auditID, err := storekit.Audit(ctx, tx, "update", "record_assignment", before.ID,
		patch.Before(), patch.After())
	if err != nil {
		return out, err
	}
	out, err = readAssignment(ctx, tx, before.ID)
	if err != nil {
		return out, err
	}
	return out, storekit.EmitEvent(ctx, tx, auditID, before.ID, eventsapi.InternalEventRecordAssignmentUpdated{})
}

// ArchiveAssignment ends a responsibility, keeping it in history. There is no
// delete: who was responsible when is exactly the question an archived row
// exists to answer.
func (s *Store) ArchiveAssignment(ctx context.Context, id ids.UUID) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		before, err := lockAssignment(ctx, tx, id)
		if err != nil {
			return err
		}
		return archiveAssignmentTx(ctx, tx, before, nil)
	})
}

func archiveAssignmentTx(ctx context.Context, tx pgx.Tx, before assignmentRow, evidence map[string]any) error {
	// A repeat leaves the moment responsibility ended as it was.
	if archived, err := auth.ArchivedAlready(ctx, tx, assignmentTable, before.ID); err != nil || archived {
		return err
	}
	patch := storekit.NewPatch()
	patch.Set("archived_at", nil, time.Now())
	if err := patch.ApplyWithVersion(ctx, tx, assignmentTable, before.ID, before.Version); err != nil {
		return err
	}
	auditID, err := storekit.AuditWithEvidence(ctx, tx, "archive", "record_assignment", before.ID,
		patch.Before(), patch.After(), evidence)
	if err != nil {
		return err
	}
	return storekit.EmitEvent(ctx, tx, auditID, before.ID, eventsapi.InternalEventRecordAssignmentArchived{})
}

// parentArms turns the logical parent into the three typed FK columns, exactly
// one of which is non-null.
func parentArms(rt assignmentsapi.AssignmentRecordType, id ids.UUID) (company, deal, project *ids.UUID) {
	switch rt {
	case assignmentsapi.AssignmentRecordTypeCompany:
		return &id, nil, nil
	case assignmentsapi.AssignmentRecordTypeDeal:
		return nil, &id, nil
	default:
		return nil, nil, &id
	}
}

// subjectArms does the same for the assignee.
func subjectArms(kind assignmentsapi.AssignmentSubjectKind, id ids.UUID) (user, team *ids.UUID) {
	if kind == assignmentsapi.AssignmentSubjectKindTeam {
		return nil, &id
	}
	return &id, nil
}

// ensureAssignableRole refuses a role that is retired, or that does not apply
// to this record type or this kind of assignee.
//
// The row is LOCKED, not merely read: a retirement committing between this
// check and the insert would otherwise admit a role the administrator had just
// withdrawn — true when it ran, false by the time it mattered.
func ensureAssignableRole(
	ctx context.Context, tx pgx.Tx,
	roleID ids.UUID, rt assignmentsapi.AssignmentRecordType, kind assignmentsapi.AssignmentSubjectKind,
) error {
	return readAssignableRole(ctx, tx, roleID, rt, kind, true)
}

func readAssignableRole(
	ctx context.Context, tx pgx.Tx,
	roleID ids.UUID, rt assignmentsapi.AssignmentRecordType, kind assignmentsapi.AssignmentSubjectKind, lock bool,
) error {
	if err := admitSubjectKind(kind); err != nil {
		return err
	}
	var active bool
	var recordTypes, assigneeKinds []string
	query := `SELECT active, record_types, assignee_kinds FROM record_role WHERE id = $1`
	if lock {
		query += " FOR UPDATE"
	}
	err := tx.QueryRow(ctx, query, roleID).Scan(&active, &recordTypes, &assigneeKinds)
	if err != nil {
		return roleLookupError(err)
	}
	if !active {
		return &values.ParseError{
			Field: fieldRoleID, Code: "retired_role",
			Message: "that role has been retired and cannot be newly assigned",
		}
	}
	if !contains(recordTypes, string(rt)) {
		return &values.ParseError{
			Field: fieldRoleID, Code: "role_not_applicable",
			Message: fmt.Sprintf("that role cannot be held on a %s", rt),
		}
	}
	if !contains(assigneeKinds, string(kind)) {
		return &values.ParseError{
			Field: fieldRoleID, Code: "role_wrong_assignee_kind",
			Message: fmt.Sprintf("that role cannot be held by a %s", kind),
		}
	}
	return nil
}

// admitSubjectKind refuses a kind the contract does not declare, naming the
// field the caller can correct.
//
// The role's own check answers whether a declared kind may hold that role.
//
// So a kind outside the vocabulary fell through to it and blamed `role_id`. An
// absent kind read as a role that cannot be held by a blank.
func admitSubjectKind(kind assignmentsapi.AssignmentSubjectKind) error {
	if kind == "" {
		return &values.ParseError{
			Field: fieldSubjectKind, Code: "required",
			Message: "name the subject kind: user or team",
		}
	}
	if !kind.Valid() {
		return &values.ParseError{
			Field: fieldSubjectKind, Code: "invalid_enum",
			Message: fmt.Sprintf("%s is not a subject kind: name user or team", kind),
		}
	}
	return nil
}

func contains(haystack []string, needle string) bool {
	return slices.Contains(haystack, needle)
}
