// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package projects

// The project partial-update path. `phase` is deliberately absent from the
// input: a transition moves through AdvanceProjectPhase so the row change
// and its history row are written from one transaction, and the move emits
// project.phase_changed rather than a diff a consumer has to interpret.

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// UpdateProjectInput is one project partial update: every field optional.
type UpdateProjectInput struct {
	// Clear names the wire fields to set to NULL. A JSON null decodes to a nil
	// pointer, so the handler lists the null keys here.
	Clear []string
	// Trail names what the audit trail calls this write; zero is an update.
	Trail         storekit.AuditTrail
	Name          *string
	OwnerID       *ids.UserID
	Description   *string
	StartedAt     *time.Time
	TargetEndDate *time.Time
	EndedAt       *time.Time
	IfVersion     *int64
	// CustomFields carries the request body's cf_* keys. A key no active catalog
	// column takes is refused (storekit.CheckCustomValues).
	CustomFields map[string]any
}

// UpdateProject applies a partial update. It cannot move the phase: that
// would write a history row, and only AdvanceProjectPhase does.
func (s *Store) UpdateProject(ctx context.Context, id ids.ProjectID, in UpdateProjectInput) (projectsapi.Project, error) {
	if err := auth.Require(ctx, projectObject, principal.ActionUpdate); err != nil {
		return projectsapi.Project{}, err
	}
	var out projectsapi.Project
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		active, err := s.catalogColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		out, err = s.updateProjectInTx(ctx, tx, id, in, active)
		return err
	})
	return out, err
}

// UpdateProjectTx is UpdateProject on the caller's transaction, for a write
// that must commit or roll back with the caller's own.
func (s *Store) UpdateProjectTx(
	ctx context.Context, tx pgx.Tx, id ids.ProjectID, in UpdateProjectInput, cols CustomColumns,
) (projectsapi.Project, error) {
	if err := auth.Require(ctx, projectObject, principal.ActionUpdate); err != nil {
		return projectsapi.Project{}, err
	}
	return s.updateProjectInTx(ctx, tx, id, in, cols.cols)
}

// updateProjectInTx is the edit both entry points run: the write check, the
// patch, the write, its audit row and its event.
func (s *Store) updateProjectInTx(
	ctx context.Context, tx pgx.Tx, id ids.ProjectID, in UpdateProjectInput, active []fieldcatalog.Column,
) (projectsapi.Project, error) {
	editCtx := auth.ContentEdit(ctx, in.OwnerID != nil, in.Clear)
	if err := auth.EnsureWritable(editCtx, tx, projectObject, id.UUID); err != nil {
		return projectsapi.Project{}, err
	}
	if err := auth.RefuseArchived(editCtx, tx, projectObject, id.UUID); err != nil {
		return projectsapi.Project{}, err
	}
	// current is read with the active columns, so the audit before-image
	// carries the custom-field values as they were.
	current, err := readProject(ctx, tx, id, storekit.LiveOnly, active)
	if err != nil {
		return projectsapi.Project{}, fmt.Errorf("read project before update: %w", err)
	}
	// Handing the project on is an assignment, so the receiver is asked
	// what the bulk handover asks.
	if err := auth.EnsureOwnerHandOn(ctx, tx, (*ids.UUID)(current.OwnerId), in.OwnerID); err != nil {
		return projectsapi.Project{}, err
	}

	in.Clear = storekit.CoreFieldClears(in.Clear, active, in.CustomFields)
	p, err := projectUpdatePatch(current, in)
	if err != nil {
		return projectsapi.Project{}, err
	}
	// A stale version answers 409 before a refused custom field answers 422.
	if err := storekit.EnsureIfMatch(ctx, tx, projectObject, id.UUID, in.IfVersion); err != nil {
		return projectsapi.Project{}, err
	}
	if err := refuseMovedTargetEnd(current, in); err != nil {
		return projectsapi.Project{}, err
	}
	if err := storekit.SetCustomFieldPatchIn(ctx, tx, p, active, in.CustomFields, current.AdditionalProperties); err != nil {
		return projectsapi.Project{}, err
	}
	if p.Empty() {
		if err := storekit.EnsureIfMatch(ctx, tx, projectObject, id.UUID, in.IfVersion); err != nil {
			return projectsapi.Project{}, err
		}
		return s.maskProjectForCaller(ctx, tx, current)
	}
	if err := p.ApplyGuarded(ctx, tx, projectObject, id.UUID, in.IfVersion); err != nil {
		if constraint, ok := storekit.CheckViolation(err); ok {
			if refusal := projectCheckError(constraint, submittedDateField(in.StartedAt, in.TargetEndDate, in.EndedAt)); refusal != nil {
				return projectsapi.Project{}, refusal
			}
		}
		return projectsapi.Project{}, fmt.Errorf("apply project patch: %w", err)
	}
	return s.recordProjectUpdate(ctx, tx, id, in.Trail, p, active)
}

// recordProjectUpdate writes the audit row and event of an applied patch, and
// answers the row as the caller may see it.
func (s *Store) recordProjectUpdate(
	ctx context.Context, tx pgx.Tx, id ids.ProjectID, trail storekit.AuditTrail, p *storekit.Patch, active []fieldcatalog.Column,
) (projectsapi.Project, error) {
	auditID, err := storekit.AuditWithTrail(ctx, tx, trail, projectObject, id.UUID, p.Before(), p.After())
	if err != nil {
		return projectsapi.Project{}, fmt.Errorf("audit project update: %w", err)
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, eventsapi.PublicEventProjectUpdated{
		ChangedFields: p.After(),
	}); err != nil {
		return projectsapi.Project{}, fmt.Errorf("emit project.updated: %w", err)
	}
	updated, err := readProject(ctx, tx, id, storekit.LiveOnly, active)
	if err != nil {
		return projectsapi.Project{}, fmt.Errorf("read updated project: %w", err)
	}
	return s.maskProjectForCaller(ctx, tx, updated)
}

// projectUpdatePatch builds the column patch. The owner it can set is gated by
// the caller (auth.EnsureAssignee) rather than here, because the question needs
// a transaction and this builds a patch; the anchor company is not re-pointable
// here at all, because moving a project to another company would silently
// orphan the deals that inherited it.
// The date columns a project carries. Each is read by the patch builder, the
// clearable set and the row read, and a literal repeated across the three is
// how the three come to disagree about which column they mean.
const (
	startedAtColumn     = "started_at"
	targetEndDateColumn = "target_end_date"
	endedAtColumn       = "ended_at"
)

func projectUpdatePatch(current projectsapi.Project, in UpdateProjectInput) (*storekit.Patch, error) {
	p := storekit.NewPatch()
	if err := storekit.ApplyClears(p, in.Clear, clearableProjectColumns(current)); err != nil {
		return nil, err
	}
	if in.Name != nil {
		p.Set("name", current.Name, *in.Name)
	}
	if in.OwnerID != nil {
		p.Set("owner_id", current.OwnerId, *in.OwnerID)
	}
	if in.Description != nil {
		p.Set("description", current.Description, *in.Description)
	}
	if in.StartedAt != nil {
		p.SetDate(startedAtColumn, storekit.PlainDate(current.StartedAt), in.StartedAt)
	}
	if in.TargetEndDate != nil {
		p.SetDate(targetEndDateColumn, storekit.PlainDate(current.TargetEndDate), in.TargetEndDate)
	}
	if in.EndedAt != nil {
		p.SetDate(endedAtColumn, storekit.PlainDate(current.EndedAt), in.EndedAt)
	}
	return p, nil
}

// clearableProjectColumns names the wire fields a project restore may set to
// NULL, against the column holding each.
//
// The KEY is a wire field name and the VALUE is a column: two vocabularies that
// spell the same words here by coincidence. The keys stay literals because
// clearablefields_test.go reads them as the declaration of what this store can
// clear — a constant in their place is invisible to it, and the census then
// under-reports rather than failing.
//
//nolint:goconst // wire field names against column names, each its own vocabulary — see clearableContactColumns in the contacts module
func clearableProjectColumns(current projectsapi.Project) map[string]storekit.Clearable {
	return map[string]storekit.Clearable{
		"description":     {Column: "description", Current: current.Description},
		"owner_id":        {Column: "owner_id", Current: current.OwnerId},
		"started_at":      {Column: startedAtColumn, Current: current.StartedAt},
		"target_end_date": {Column: targetEndDateColumn, Current: current.TargetEndDate},
		"ended_at":        {Column: endedAtColumn, Current: current.EndedAt},
	}
}

// refuseMovedTargetEnd holds the pair a patch leaves on the row when it moves
// either date: the sent one against the stored other. A patch that moves
// neither is let through, so an old project with the pair reversed can still
// be renamed.
func refuseMovedTargetEnd(current projectsapi.Project, in UpdateProjectInput) error {
	if in.StartedAt == nil && in.TargetEndDate == nil {
		return nil
	}
	started := patchedDate(current.StartedAt, in.StartedAt, in.Clear, startedAtColumn)
	targetEnd := patchedDate(current.TargetEndDate, in.TargetEndDate, in.Clear, targetEndDateColumn)
	moved := startedAtColumn
	if in.TargetEndDate != nil {
		moved = targetEndDateColumn
	}
	return refuseTargetEndBeforeStart(started, targetEnd, moved)
}

// patchedDate is the date a patch leaves in one column.
func patchedDate(stored *openapi_types.Date, sent *time.Time, cleared []string, column string) *time.Time {
	switch {
	case sent != nil:
		return sent
	case slices.Contains(cleared, column) || stored == nil:
		return nil
	}
	return &stored.Time
}

// refuseTargetEndBeforeStart refuses a target end date before the start date,
// naming the date the caller sent. A missing date has no order to break.
func refuseTargetEndBeforeStart(startedAt, targetEnd *time.Time, field string) error {
	if startedAt == nil || targetEnd == nil {
		return nil
	}
	if targetEnd.Format(time.DateOnly) < startedAt.Format(time.DateOnly) {
		return &ProjectDateRangeError{Field: field}
	}
	return nil
}
