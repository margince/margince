// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package weeklyplan

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// The bounds a caller may put in front of a reader. A commitment is a line and
// a request for help is a paragraph, not a document.
const (
	labelBound = 500
)

// The parse-error vocabulary this module answers with, and the field name its
// update event carries.
//
// Named rather than typed at each site because a refusal code is what a client
// BRANCHES on: two spellings of one code is a client that stops recognising
// half of it. `week_closed` is the same refusal whether it comes from settling
// a commitment or correcting one, and a reader of either path should land on
// the same constant.
const (
	codeRequired    = "required"
	codeWeekClosed  = "week_closed"
	fieldLabel      = "label"
	fieldWeek       = "week"
	fieldLinkedID   = "linked_record_id"
	fieldLinkedKind = "linked_record_type"
	fieldResponse   = "manager_response"

	// changedCommitments is the field name every write to a plan's commitments
	// reports, so a consumer filtering on it sees all of them.
	changedCommitments = "commitments"
	proseBound         = 2000
	// planCap bounds one week's list. A plan is what a colleague means to do in
	// five days; past this it is a backlog, and a backlog belongs in tasks.
	planCap = 50
)

// The two states a PLAN moves through — distinct from the commitment states
// below, which happen to share a spelling for "open" and mean something else:
// this is whether the week still accepts edits, that is whether one thing on it
// is still to do.
const (
	PlanOpen   = "open"
	PlanClosed = "closed"
)

// The states a commitment moves through.
const (
	StateOpen    = "open"
	StateDone    = "done"
	StateMissed  = "missed"
	StateDropped = "dropped"
)

// WeekStartFunc answers which Monday a moment belongs to.
//
// Injected rather than computed here, because compose/weekly already owns that
// answer and a module may not import it. Two spellings of "which week" is how a
// plan comes to sit beside a review of a different one.
type WeekStartFunc func(ctx context.Context, tx pgx.Tx, now time.Time) (time.Time, error)

// Teammates answers whether the caller may read a named colleague's plan.
//
// The lead's half of this module. Declared here as the one question it asks, so
// the edge is injected by compose rather than imported — identity owns the
// chart, and this module owns the plan.
type Teammates interface {
	SharesLiveTeamWithCaller(ctx context.Context, other ids.UUID) (bool, error)
	// SharesLiveTeamWithCallerAmong is the same answer for a set, one read for all.
	SharesLiveTeamWithCallerAmong(ctx context.Context, others []ids.UUID) ([]ids.UUID, error)
}

// Store owns the plan tables.
type Store struct {
	db        *database.DB
	weekStart WeekStartFunc
	teammates Teammates
	// capacity reads what next week already holds. Nil is a real state — an
	// installation that composed no calendar — and capacityFor is the one
	// place that turns it into "unknown" rather than zero.
	capacity Capacity
}

// NewStore binds the store to db.
func NewStore(db *database.DB, weekStart WeekStartFunc, teammates Teammates) *Store {
	return &Store{db: db, weekStart: weekStart, teammates: teammates}
}

// Plan is one rep's week, as they meant it to go.
type Plan struct {
	ID             ids.UUID
	OwnerID        ids.UUID
	LocalWeekStart time.Time
	Status         string
	Commitments    []Commitment
	// Outcome is what the week came to, stamped at close. Nil while the week
	// is open: there is no outcome yet, and a zero would claim one.
	Outcome *Outcome

	// What the rep expects to get in the way, and what they say about the room
	// they have. Both nil until the rep writes them.
	//
	// Nil is NOT the empty string: a rep who has written nothing has said
	// nothing, and one who cleared the field has said there are no risks. A
	// lead reading "no risks named" against "the rep says there are none" is
	// reading two different weeks, so the two stay tellable apart all the way
	// to the surface.
	Risks        *string
	CapacityNote *string

	// Capacity is what next week's calendar already holds, counted through the
	// seam. Nil when no calendar reader is composed — UNKNOWN, not zero, which
	// is the difference between "nothing is booked" and "nothing has looked".
	Capacity *Committed
}

// Commitment is one thing a rep said they would do.
type Commitment struct {
	ID    ids.UUID
	Label string
	// LinkedRecord is the record this is about, when it names one. Never
	// joined and never resolved here: the client asks the record's own
	// endpoint, so a record the reader may not see simply does not resolve.
	LinkedRecordType string
	LinkedRecordID   ids.UUID
	DueOn            *time.Time
	State            string
	HelpRequested    string
	ManagerResponse  string
	ManagerUserID    *ids.UUID
	RespondedAt      *time.Time
	CompletedAt      *time.Time
	Position         int
	Version          int64
}

// planUser is the acting rep.
//
// A plan is a personal record — whose week it was — so there is no argument by
// which a caller asks for their own. The lead's path is separate and states
// whose week it wants; see PlanFor.
func planUser(ctx context.Context) (ids.UUID, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return ids.Nil, apperrors.ErrPermissionDenied
	}
	return actor.UserID, nil
}

// Current answers the caller's plan for the week containing now, or ErrNotFound
// when they have not started one.
//
// It never writes. A read that created a row would put an empty plan in every
// rep's history the first time they opened the page, and "did this contact plan
// their week" would stop being answerable.
func (s *Store) Current(ctx context.Context, now time.Time) (Plan, error) {
	if err := auth.Require(ctx, "weekly_plan", principal.ActionRead); err != nil {
		return Plan{}, err
	}
	owner, err := planUser(ctx)
	if err != nil {
		return Plan{}, err
	}
	return s.planForOwner(ctx, owner, now)
}

// PlanFor hides whether another reader has a plan unless the shared teammate gate allows access.
func (s *Store) PlanFor(ctx context.Context, owner ids.UUID, now time.Time) (Plan, error) {
	if err := s.requirePlanReader(ctx, owner); err != nil {
		return Plan{}, err
	}
	return s.planForOwner(ctx, owner, now)
}

// PlansFor reads the plans of several owners for the week containing now, in a
// fixed number of statements however many owners there are. Each owner is held
// to the check PlanFor applies: the caller's own plan, or a colleague the
// caller shares a live team with. An owner the caller may not read, or who has
// no plan that week, is absent from the result. Capacity is left nil: the
// callers of a set read commitments only.
func (s *Store) PlansFor(ctx context.Context, owners []ids.UUID, now time.Time) (map[ids.UUID]Plan, error) {
	if err := auth.Require(ctx, "weekly_plan", principal.ActionRead); err != nil {
		return nil, err
	}
	me, err := planUser(ctx)
	if err != nil {
		return nil, err
	}
	readable, err := s.readableOwners(ctx, me, owners)
	if err != nil || len(readable) == 0 {
		return map[ids.UUID]Plan{}, err
	}
	var plans map[ids.UUID]Plan
	err = database.WithTx(ctx, s.db.Pool(), func(tx pgx.Tx) error {
		week, err := s.weekStart(ctx, tx, now)
		if err != nil {
			return err
		}
		plans, err = readPlansOf(ctx, tx, readable, week)
		return err
	})
	return plans, err
}

// readableOwners keeps the owners requirePlanReader would admit. The row-scope
// decision is recorded once for the set, where requireLeadOf records it per owner.
func (s *Store) readableOwners(ctx context.Context, me ids.UUID, owners []ids.UUID) ([]ids.UUID, error) {
	var readable, others []ids.UUID
	for _, owner := range owners {
		if owner == me {
			readable = append(readable, owner)
		} else {
			others = append(others, owner)
		}
	}
	if len(others) == 0 || s.teammates == nil {
		return readable, nil
	}
	actor, ok := principal.Actor(ctx)
	if !ok {
		return readable, nil
	}
	teamScope := auth.Check{RowScope: principal.RowScopeTeam}
	auth.RecordDecision(ctx, teamScope, teamScope.HeldBy(actor))
	if actor.Permissions.RowScope == principal.RowScopeOwn {
		return readable, nil
	}
	shared, err := s.teammates.SharesLiveTeamWithCallerAmong(ctx, others)
	return append(readable, shared...), err
}

func (s *Store) requirePlanReader(ctx context.Context, owner ids.UUID) error {
	if err := auth.Require(ctx, "weekly_plan", principal.ActionRead); err != nil {
		return err
	}
	me, err := planUser(ctx)
	if err != nil {
		return err
	}
	if owner != me {
		return s.requireLeadOf(ctx, owner)
	}
	return nil
}

// requireLeadOf refuses a caller who does not lead the named rep.
//
// Fails CLOSED when no membership reader is bound: a lead path with nothing
// answering the question must refuse, never admit. ErrNotFound throughout, so a
// stranger cannot tell an unbound seam from a colleague they do not lead.
func (s *Store) requireLeadOf(ctx context.Context, owner ids.UUID) error {
	if s.teammates == nil {
		return apperrors.ErrNotFound
	}
	// A lead reads a colleague's plan; own-scope reaches only their own, which
	// the caller-equals-owner case above already answered.
	actor, ok := principal.Actor(ctx)
	if !ok {
		return apperrors.ErrNotFound
	}
	// An own-scope seat leads nobody, so this is the row scope's question, and
	// is recorded as the check it is.
	teamScope := auth.Check{RowScope: principal.RowScopeTeam}
	auth.RecordDecision(ctx, teamScope, teamScope.HeldBy(actor))
	if actor.Permissions.RowScope == principal.RowScopeOwn {
		return auth.HideRow(ctx, "weekly_plan")
	}
	shares, err := s.teammates.SharesLiveTeamWithCaller(ctx, owner)
	if err != nil {
		return err
	}
	if !shares {
		return auth.HideRow(ctx, "weekly_plan")
	}
	return nil
}

// planForOwner reads one owner's plan for the week containing now.
func (s *Store) planForOwner(ctx context.Context, owner ids.UUID, now time.Time) (Plan, error) {
	var plan Plan
	err := database.WithTx(ctx, s.db.Pool(), func(tx pgx.Tx) error {
		week, err := s.weekStart(ctx, tx, now)
		if err != nil {
			return err
		}
		plan, err = readPlan(ctx, tx, owner, week)
		if errors.Is(err, apperrors.ErrNotFound) {
			return apperrors.ErrNothingYet
		}
		return err
	})
	if err != nil {
		return Plan{}, err
	}
	// Filled HERE because both readers — the rep's own Current and the lead's
	// PlanFor — come through this one function. Filled at either call site
	// instead, one surface would draw a capacity line and the other would not.
	//
	// Outside the transaction above: the seam reads other modules' tables and
	// opens its own, and holding this one open across it would make a read of
	// the plan wait on a read of the calendar.
	plan.Capacity, err = s.capacityFor(ctx, owner, plan.LocalWeekStart)
	if err != nil {
		return Plan{}, err
	}
	return plan, nil
}

// readPlan reads one plan and its commitments, or reports there is none.
func readPlan(ctx context.Context, tx pgx.Tx, owner ids.UUID, week time.Time) (Plan, error) {
	plans, err := readPlansOf(ctx, tx, []ids.UUID{owner}, week)
	if err != nil {
		return Plan{}, err
	}
	plan, ok := plans[owner]
	if !ok {
		return Plan{}, apperrors.ErrNotFound
	}
	return plan, nil
}

// readPlansOf reads the plans the named owners have for one week, with their
// commitments, in two statements however many owners there are. An owner with
// no plan that week is absent from the result.
func readPlansOf(ctx context.Context, tx pgx.Tx, owners []ids.UUID, week time.Time) (map[ids.UUID]Plan, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, owner_id, local_week_start, status, commitments_due, commitments_kept,
		       risks, capacity_note
		  FROM weekly_plan
		 WHERE owner_id = ANY($1) AND local_week_start = $2`, owners, week)
	if err != nil {
		return nil, fmt.Errorf("weeklyplan: reading the plan: %w", err)
	}
	defer rows.Close()
	plans := map[ids.UUID]Plan{}
	var planIDs []ids.UUID
	for rows.Next() {
		var plan Plan
		var due, kept *int
		if err := rows.Scan(&plan.ID, &plan.OwnerID, &plan.LocalWeekStart, &plan.Status, &due, &kept,
			&plan.Risks, &plan.CapacityNote); err != nil {
			return nil, fmt.Errorf("weeklyplan: reading the plan: %w", err)
		}
		if due != nil && kept != nil {
			plan.Outcome = &Outcome{Due: *due, Kept: *kept}
		}
		plans[plan.OwnerID] = plan
		planIDs = append(planIDs, plan.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("weeklyplan: reading the plan: %w", err)
	}
	rows.Close()
	if len(planIDs) == 0 {
		return plans, nil
	}
	commitments, err := readCommitmentsOf(ctx, tx, planIDs)
	if err != nil {
		return nil, err
	}
	for owner, plan := range plans {
		plan.Commitments = commitments[plan.ID]
		plans[owner] = plan
	}
	return plans, nil
}

// readCommitments reads one plan's commitments in the order the rep put them in.
func readCommitments(ctx context.Context, tx pgx.Tx, planID ids.UUID) ([]Commitment, error) {
	byPlan, err := readCommitmentsOf(ctx, tx, []ids.UUID{planID})
	return byPlan[planID], err
}

// readCommitmentsOf reads the commitments of several plans in one statement,
// each plan's in the order its rep put them in.
func readCommitmentsOf(ctx context.Context, tx pgx.Tx, planIDs []ids.UUID) (map[ids.UUID][]Commitment, error) {
	rows, err := tx.Query(ctx, `
		SELECT plan_id, id, label, coalesce(linked_record_type, ''), linked_record_id,
		       due_on, state, help_requested, manager_response,
		       manager_user_id, responded_at, completed_at, position, version
		  FROM weekly_plan_commitment
		 WHERE plan_id = ANY($1)
		 ORDER BY position, created_at`, planIDs)
	if err != nil {
		return nil, fmt.Errorf("weeklyplan: reading the commitments: %w", err)
	}
	defer rows.Close()
	out := map[ids.UUID][]Commitment{}
	for rows.Next() {
		var c Commitment
		var planID ids.UUID
		var linkedID *ids.UUID
		if err := rows.Scan(&planID, &c.ID, &c.Label, &c.LinkedRecordType, &linkedID,
			&c.DueOn, &c.State, &c.HelpRequested, &c.ManagerResponse,
			&c.ManagerUserID, &c.RespondedAt, &c.CompletedAt, &c.Position, &c.Version); err != nil {
			return nil, err
		}
		if linkedID != nil {
			c.LinkedRecordID = *linkedID
		}
		out[planID] = append(out[planID], c)
	}
	return out, rows.Err()
}

// bounded trims and checks one field a caller supplied.
func bounded(field, value string, limit int) (string, error) {
	trimmed := strings.TrimSpace(value)
	// RUNES, not bytes. The message below promises characters and the column's
	// CHECK counts characters (Postgres length() does), so len() refused text
	// both of them accept: 1500 accented characters are 3000 bytes, and a
	// German or Vietnamese note hit a ceiling an English one of the same length
	// did not.
	if utf8.RuneCountInString(trimmed) > limit {
		return "", &values.ParseError{
			Field: field, Code: "too_long", Max: limit,
			Message: fmt.Sprintf("%s is at most %d characters", field, limit),
		}
	}
	return trimmed, nil
}
