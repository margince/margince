// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package projects

// The project write paths: create, archive, and the typed errors the
// transport maps onto contract codes. A project is the body of work a
// client relationship is made of — the deals in this module hang off it,
// which is why it lives in this bounded context rather than one of its own.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// projectObject is this record type's RBAC object and catalog object name,
// spelled once.
const projectObject = "project"

// PhaseInitiative is where every project is born: the ladder's head. A
// project only ever leaves it through AdvanceProjectPhase, which is what
// keeps the phase and its history in one transaction.
const PhaseInitiative = "initiative"

// PhaseClosed is the one phase that demands a reason — closing is a claim
// about the work having ended, and an unexplained claim is not answerable
// later.
const PhaseClosed = "closed"

// CreateProjectInput is one new body of work. captured_by is absent by design:
// it is the signed-in principal's.
type CreateProjectInput struct {
	Name string
	// Key is the key the creator chose, nil to have the server mint one
	// (keymint.go). createProjectTx fills in the stored key for the response.
	Key *string
	// Phase is where the project starts; empty means initiative. A project
	// is never born closed, because closing needs a reason (startPhase).
	Phase string
	// DealID is the deal this project comes from, attached in the create's
	// transaction under the deal-side link's own check (AttachDeal).
	DealID *ids.DealID
	// DealStatuses is which deals DealID may name; an import takes open ones only.
	DealStatuses  DealStatuses
	CompanyID     ids.CompanyID
	OwnerID       *ids.UserID
	Description   *string
	StartedAt     *time.Time
	TargetEndDate *time.Time
	Source        string
	// SourceSystem names the system an import took this project from; nil
	// for one created here, which is what makes it unattributable.
	SourceSystem *string
	// SourceID is this project's id in SourceSystem; the pair is unique.
	SourceID *string
	// Author is who wrote it in the system it came from; zero when unknown.
	Author storekit.SourceAuthorInput
	// CustomFields carries the request body's cf_* keys. A key no active catalog
	// column takes is refused (storekit.CheckCustomValues).
	CustomFields map[string]any
}

// CreateProject opens a project on a company, with its birth phase-history
// row written in the same transaction.
func (s *Store) CreateProject(ctx context.Context, in CreateProjectInput) (projectsapi.Project, error) {
	if err := auth.Require(ctx, projectObject, principal.ActionCreate); err != nil {
		return projectsapi.Project{}, err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return projectsapi.Project{}, err
	}

	var out projectsapi.Project
	err = s.Tx(ctx, func(tx pgx.Tx) error {
		active, err := s.catalogColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		out, err = createProjectTx(ctx, tx, in, by, active, s.createSeams())
		return err
	})
	return out, err
}

// createProjectTx inserts the project with its birth phase-history row and
// runs the write shape, all inside the caller's transaction.
func createProjectTx(
	ctx context.Context, tx pgx.Tx, in CreateProjectInput, by string,
	active []fieldcatalog.Column, seams createSeams,
) (projectsapi.Project, error) {
	if err := refuseTargetEndBeforeStart(in.StartedAt, in.TargetEndDate, targetEndDateColumn); err != nil {
		return projectsapi.Project{}, err
	}
	var err error
	in, err = admitProjectCreation(ctx, tx, in, storekit.OwnerOrActor(ctx))
	if err != nil {
		return projectsapi.Project{}, err
	}

	id := ids.New[ids.ProjectKind]()
	key, err := insertProjectRow(ctx, tx, id, in, by, active)
	if err != nil {
		return projectsapi.Project{}, err
	}
	in.Key = &key

	// The company rides the SAME transaction as the row, so a project whose
	// company edge failed to land cannot commit alone — a project no company
	// page shows is a project a reader cannot find.
	if err := seams.attachCompany(ctx, tx, id, in.CompanyID, CompanyRoleCustomer, by); err != nil {
		return projectsapi.Project{}, fmt.Errorf("put the project's company on it: %w", err)
	}

	auditID, err := storekit.Audit(ctx, tx, "create", projectObject, id.UUID, nil, map[string]any{projectNameField: in.Name})
	if err != nil {
		return projectsapi.Project{}, fmt.Errorf("audit project create: %w", err)
	}
	// The birth row has from_phase NULL, as deal_stage_history records a deal's
	// first placement. A project's history is complete from row one. The row
	// names the audit row of the same transaction, so the reader can say who
	// created the project.
	if _, err := tx.Exec(ctx,
		`INSERT INTO project_phase_history (project_id, from_phase, to_phase, audit_log_id)
		 VALUES ($1, NULL, $2, $3)`,
		id, in.StartPhase(), auditID); err != nil {
		return projectsapi.Project{}, fmt.Errorf("record project phase history: %w", err)
	}
	created := eventsapi.PublicEventProjectCreated{
		Name:      in.Name,
		CompanyId: openapi_types.UUID(in.CompanyID.UUID),
		Phase:     in.StartPhase(),
	}
	if in.Key != nil {
		created.Key = in.Key
	}
	if in.OwnerID != nil {
		owner := openapi_types.UUID(in.OwnerID.UUID)
		created.OwnerId = &owner
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, created); err != nil {
		return projectsapi.Project{}, fmt.Errorf("emit project.created: %w", err)
	}
	// After the project's own write shape, so the deal's update audit row
	// names a project that already exists in this transaction.
	if in.DealID != nil {
		if err := seams.attachDeal(ctx, tx, *in.DealID, id, in.CompanyID, in.DealStatuses); err != nil {
			return projectsapi.Project{}, err
		}
	}
	out, err := readProject(ctx, tx, id, storekit.LiveOnly, active)
	if err != nil {
		return projectsapi.Project{}, fmt.Errorf("read created project: %w", err)
	}
	// The created project answers with its companies like every other single
	// read. The store-bound spelling is unavailable here because this runs
	// inside a caller-opened transaction, so the seam is threaded in.
	one := []projectsapi.Project{out}
	if err := maskProjects(ctx, tx, one, seams.projectCustomers); err != nil {
		return projectsapi.Project{}, err
	}
	return fillCompanies(ctx, tx, one[0], seams.projectCompanies)
}

// RefuseArchiveProject answers every authority refusal ArchiveProject would
// answer with, and writes nothing. Its sibling on deal says why.
func (s *Store) RefuseArchiveProject(ctx context.Context, id ids.ProjectID) error {
	if err := auth.Require(ctx, projectObject, principal.ActionDelete); err != nil {
		return err
	}
	return s.Tx(ctx, func(tx pgx.Tx) error {
		return auth.EnsureWritable(ctx, tx, projectObject, id.UUID)
	})
}

// ArchiveProject soft-deletes a project and the grouping it provided. It
// deliberately does NOT touch the activities or deals it grouped: the
// grouping dies, the history does not. The deal's project_id is cleared by
// the FK's ON DELETE SET NULL only on a hard delete, so an archived
// project keeps its rollup readable — which is what "the history does not
// die" means in practice.
//
// ifVersion pins the row where the caller's authority named a version. A guard
// refuses the archive of a project a colleague worked on since the import.
func (s *Store) ArchiveProject(ctx context.Context, id ids.ProjectID, ifVersion *int64, guards ...storekit.ArchiveGuard) (projectsapi.Project, error) {
	if err := auth.Require(ctx, projectObject, principal.ActionDelete); err != nil {
		return projectsapi.Project{}, err
	}
	var out projectsapi.Project
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		active, err := s.catalogColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		// The row lock first: a colleague's commit then lands wholly before the
		// authority and guard questions, or after this archive commits. A row the
		// caller cannot see locks nothing and answers not found below.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM project WHERE id = $1 FOR UPDATE`, id); err != nil {
			return fmt.Errorf("lock project: %w", err)
		}
		if err := auth.EnsureWritable(ctx, tx, projectObject, id.UUID); err != nil {
			return err
		}
		archived, err := auth.ArchivedAlready(ctx, tx, projectObject, id.UUID)
		if err != nil {
			return err
		}
		if archived {
			return s.readArchivedProject(ctx, tx, id, active, &out)
		}
		if err := storekit.RefuseIfHumanActedSince(ctx, tx, projectObject, id.UUID, guards...); err != nil {
			return err
		}
		// A liveness probe, not a wire read — no custom columns needed.
		current, err := readProject(ctx, tx, id, storekit.LiveOnly, nil)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		// The archive rides the same guarded patch every other by-id write
		// uses, so the If-Match the contract accepts is actually honored:
		// archiving a project someone else just re-phased is version skew,
		// not a silent overwrite.
		p := storekit.NewPatch()
		p.Set("archived_at", current.ArchivedAt, now)
		if err := p.ApplyGuarded(ctx, tx, projectObject, id.UUID, ifVersion); err != nil {
			return fmt.Errorf("archive project: %w", err)
		}
		// The stakeholder edges are attributes of the grouping, so they go
		// with it — the contacts themselves are untouched.
		if _, err := tx.Exec(ctx,
			`UPDATE relationship SET archived_at = @archived WHERE `+projectArchiveRelationships,
			pgx.StrictNamedArgs{"record": id, "archived": now}); err != nil {
			return fmt.Errorf("archive project stakeholder edges: %w", err)
		}
		var detached storekit.ArchiveCascade
		if err := detached.DropMemberships(ctx, tx, `WITH gone AS (
			DELETE FROM list_member WHERE `+projectArchiveMemberships+`
			RETURNING list_id, entity_type, entity_id, added_by, created_at, note),
		logged AS (
			INSERT INTO list_member_event (list_id, entity_type, entity_id, action, reason, actor)
			SELECT list_id, entity_type, entity_id, 'removed', 'record_archived', @actor FROM gone)
		SELECT list_id, added_by, created_at, note FROM gone`, id.UUID); err != nil {
			return fmt.Errorf("detach list memberships: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`DELETE FROM taggable WHERE `+projectArchiveMemberships, pgx.StrictNamedArgs{"record": id}); err != nil {
			return fmt.Errorf("detach tags: %w", err)
		}

		auditID, err := storekit.Audit(ctx, tx, "archive", projectObject, id.UUID, p.Before(), p.After())
		if err != nil {
			return fmt.Errorf("audit project archive: %w", err)
		}
		if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, eventsapi.PublicEventProjectArchived{}); err != nil {
			return fmt.Errorf("emit project.archived: %w", err)
		}
		return s.readArchivedProject(ctx, tx, id, active, &out)
	})
	return out, err
}

// readArchivedProject reads the archived project back as the caller may see it.
func (s *Store) readArchivedProject(
	ctx context.Context, tx pgx.Tx, id ids.ProjectID, active []fieldcatalog.Column, out *projectsapi.Project,
) error {
	archivedRow, err := readProject(ctx, tx, id, storekit.IncludeArchived, active)
	if err != nil {
		return fmt.Errorf("read archived project: %w", err)
	}
	*out, err = s.maskProjectForCaller(ctx, tx, archivedRow)
	return err
}

// keyRaceLost answers whether this insert failed because another transaction
// took the minted key in between. It is not a user-facing refusal: the caller
// never chose the key, so losing the race means the mint loop tries the next
// number rather than reporting a conflict.
func keyRaceLost(err error) bool {
	if constraint, ok := storekit.UniqueViolation(err); ok {
		return constraint == "uq_project_key"
	}
	// A lock timeout on the insert is the SAME race seen from the other side:
	// the holder of this key has not committed yet, so waiting longer would only
	// hold a pool connection to learn what the next number already answers.
	return storekit.IsLockTimeout(err)
}

// submittedDateField names the date input a request carried, preferring the
// one most likely to be the mover when several arrived: a caller that sent
// ended_at is closing the project, and that is the date the rule is about.
func submittedDateField(startedAt, targetEnd, endedAt *time.Time) string {
	switch {
	case endedAt != nil:
		return "ended_at"
	case startedAt != nil:
		return "started_at"
	case targetEnd != nil:
		return "target_end_date"
	default:
		return ""
	}
}

// projectCheckError names the schema-side business rules that can still fire
// after the per-path validations, so a breach reads as a 422 about a rule
// rather than an opaque server fault. dateField is the date input this request
// actually carried, so a date-range breach points at the value the caller can
// change; empty when the path submitted none.
//
// A CHECK this module has no message for answers nil, and the caller returns
// the database error itself: httperr's constraint net still answers it as a
// 422 business-rule breach, with the constraint name in the operator's log
// rather than in the client's refusal. A schema identifier tells a caller our
// table's shape and nothing it can act on. TestEveryNamedProjectCheckHasItsOwnRefusal
// is what keeps that net from being the answer for a rule a request can reach.
func projectCheckError(constraint string, dateField string) error {
	switch constraint {
	// Unreachable through a request now that the server mints the key
	// (keymint.go) and TestEveryMintedKeyFitsTheColumnsShape holds every stem
	// this generator can produce to the same shape. It stays because the
	// constraint stays: a CHECK with no refusal of its own answers as an
	// anonymous 422, and the fitness test over the named checks would be
	// satisfied by a net that tells the caller nothing.
	case "project_key_shape":
		return &ProjectKeyShapeError{}
	case "project_closed_reason":
		return &ClosedReasonRequiredError{}
	case "project_dates":
		return &ProjectDateRangeError{Field: dateField}
	case "project_phase_check":
		return &ProjectPhaseError{}
	case "project_source_check":
		return &provenance.RecordSourceError{}
	default:
		return nil
	}
}

// ProjectKeyShapeError maps to 422: the key must be letter-led so it can
// never be a bare number, which would match dates, amounts and order
// numbers in an inbound subject line.
type ProjectKeyShapeError struct{}

func (e *ProjectKeyShapeError) Error() string {
	return "a project key must start with a letter and use only letters, digits, hyphen or underscore (2-24 characters)"
}

// FieldFault refuses a project key outside the contract's shape.
func (e *ProjectKeyShapeError) FieldFault() (field, code, message string) {
	return "key", "invalid_key", e.Error()
}

// ProjectPhaseError maps to 422: the phase is not one the lifecycle admits.
type ProjectPhaseError struct{}

func (e *ProjectPhaseError) Error() string {
	return "a project phase is one of initiative, pursuing, delivering or closed"
}

// FieldFault names the field the caller actually sent.
func (e *ProjectPhaseError) FieldFault() (field, code, message string) {
	return "to_phase", "invalid_phase", e.Error()
}

// ClosedReasonRequiredError maps to 422 closed_reason_required.
type ClosedReasonRequiredError struct{}

func (e *ClosedReasonRequiredError) Error() string {
	return "closing a project requires a reason"
}

// FieldFault refuses closing a project with no reason recorded.
func (e *ClosedReasonRequiredError) FieldFault() (field, code, message string) {
	return "reason", "closed_reason_required", e.Error()
}

// ProjectDateRangeError maps to 422: a project cannot end before it started.
//
// Field names whichever date the CALLER submitted. The rule is enforced by a
// schema CHECK on the resulting pair, so by the time it fires either date could
// be the one that moved — and attributing it to a constant would point a PATCH
// that moved started_at at an ended_at it never sent.
type ProjectDateRangeError struct{ Field string }

func (e *ProjectDateRangeError) Error() string {
	return "A project cannot end before its start date."
}

// FieldFault refuses a date pair whose end precedes its start, naming the date
// the caller moved.
func (e *ProjectDateRangeError) FieldFault() (field, code, message string) {
	field = e.Field
	if field == "" {
		field = "ended_at"
	}
	return field, "invalid_date_range", e.Error()
}
