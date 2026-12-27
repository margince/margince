// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The open-promise read: task activities nobody has ticked off, earliest due
// date first and undated ones last.
//
// WHY IT IS NOT ListActivities WITH TWO MORE FILTERS. The timeline list
// answers "what happened, newest first" and pages on occurred_at. A promise
// is the opposite question in every dimension that matters to the query: it
// is ordered by when it comes DUE, it is bounded to the one kind that has a
// due date, and the rows that matter most are the ones whose date has already
// passed. Bolting an is_done filter onto the timeline would have given the
// right rows in the wrong order behind a cursor that cannot express the
// right one — and would have widened a contract endpoint's vocabulary for a
// caller the contract does not have.
//
// It has an index of its own: idx_activity_tasks is
// (workspace_id, assignee_id, due_at) WHERE kind = 'task' AND is_done =
// false AND archived_at IS NULL — this read's predicate exactly, written
// into core 0008 before anything asked it. It supplies the ORDER too for
// the narrowed sweep, where assignee_id is bound to one owner; the
// workspace-wide sweep matches the partial predicate and then sorts, since
// assignee_id leads the key and id is not in it at all. Both are bounded
// reads, which is what keeps the second affordable.
//
// ONE READ, TWO CALLERS. review_commitments asks it workspace-wide or for
// one owner; prepare_handoff asks it for one project. Both want the same
// rows judged the same way, so there is one derivation rather than two that
// agree until someone changes one.

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// TaskAbout is one record an open task is about, named as a human would
// recognize it.
type TaskAbout struct {
	EntityType string
	EntityID   ids.UUID
	Name       string
}

// OpenTask is one promise still outstanding: what was undertaken, by when,
// by whom, and about what.
type OpenTask struct {
	systemText *systemtext.Message
	ID         ids.UUID
	Subject    string
	// DueAt is absent for a task nobody dated. That is a real state and a
	// distinct one — an undated promise is not an overdue one — so it stays
	// a pointer the whole way to the wire rather than collapsing to a zero
	// time somewhere in the middle.
	DueAt *time.Time
	// DueHasTime is true when DueAt names a time of day rather than a day.
	DueHasTime bool
	DueIntent  *commonapi.IntentTime
	// Overdue is whether the task is late at the sweep's AsOf. The rule is
	// storekit.TaskDueBeforeSQL: a chosen date is late once that date is over.
	Overdue bool
	// AssigneeID and AssigneeName are absent together for an unassigned
	// task: a promise with no owner, which is the single most useful thing
	// this read surfaces.
	AssigneeID   *ids.UUID
	AssigneeName string
	CreatedAt    time.Time
	About        []TaskAbout
	// Version is the task row's, which a write to the task names.
	Version int64
	// SourceSystem and SourceActivityID say what the task was filed from. A
	// reminder for a buyer's mail request has the mail as its source.
	SourceSystem     string
	FollowUpMove     *commonapi.WorklistMove
	sourceKey        string
	SourceActivityID *ids.UUID
}

// ListOpenTasksInput narrows one sweep. Every field is optional except the
// bound: an empty input is the whole workspace's open promises, which is
// what "who owes what" asks for.
type ListOpenTasksInput struct {
	ExcludePastSuggestions bool
	// AsOf pins automatic admission to the composite read; zero uses the store clock.
	AsOf       time.Time
	AssigneeID *ids.UUID
	// EntityType and EntityID narrow to the promises made about ONE record,
	// spelled with the same vocabulary the timeline filter uses. Both or
	// neither; one alone is ignored, exactly as in the timeline list.
	EntityType *string
	EntityID   *ids.UUID
	// WithinProjectID keeps the promises filed under ONE project, plus the
	// ones filed under none — the timeline list's own rule (ActivityWithinProject),
	// applied as a co-filter over whatever else narrowed the sweep. Distinct
	// from naming the project as EntityType/EntityID, which keeps only the
	// promises filed under it.
	WithinProjectID *ids.ProjectID
	// Limit bounds the sweep. A caller passing zero or less gets
	// openTasksDefaultLimit rather than an unbounded read.
	Limit int
	// ExcludeSystemMinted drops the tasks the product wrote for its own
	// reasons — the clock's check-in and renewal reminders. A caller that
	// reads the rows as PROMISES sets it, because a reminder the system
	// minted is nobody's commitment; a caller that lists open work leaves it
	// false, because the reminder is still real work.
	ExcludeSystemMinted bool
	// OnlySourceSystems keeps only the tasks written by one of these
	// source_system values, so a caller can find one family of work that
	// already exists. It is applied before the limit.
	OnlySourceSystems []string
	// KeepSourceSystem keeps the system-minted tasks of this source when
	// ExcludeSystemMinted drops the rest.
	KeepSourceSystem string
	// AssignedToDealOwner, in a per-deal read, keeps the tasks assigned to the
	// deal's owner or to nobody. Only the batched deal read honours it. A
	// read that names one deal sets AssignedToOrNobody to the owner instead.
	AssignedToDealOwner bool
	// InactiveDealOwners, in a per-deal read, are deal owners who are suspended,
	// deactivated or archived. A reply reminder one of them holds on their own
	// deal counts by their addresses. Only the batched deal read honours it.
	InactiveDealOwners []ids.UUID
	// AssignedToOrNobody keeps the tasks assigned to this seat or to nobody.
	AssignedToOrNobody *ids.UUID
	// MostRecentlySlippedFirst orders the overdue promises by the deadline
	// that passed LAST rather than by the earliest deadline.
	//
	// It exists because the LIMIT decides what a caller can see. A caller that
	// RANKS the rows — asking which promise slipped most recently — and reads
	// them earliest-first gets a page holding the oldest promises, with the one
	// that slipped yesterday truncated away: it then names the least
	// recoverable promise on the record, and the read looks like it worked. A
	// caller that DISPLAYS a queue wants the earliest deadline at the top and
	// leaves this false.
	MostRecentlySlippedFirst bool
	// DayZone is the IANA zone a chosen due date is judged and ordered in.
	// Empty is the installation's zone. Only a member's own list sets it.
	DayZone string
}

// openTasksOrder is how one sweep is ranked, and the choice is the caller's
// because the LIMIT below it decides what they can see.
//
// `now()` rather than a bound instant in the slipped ordering: the clause only
// SEPARATES late from not-late for the sort, and every caller re-judges each
// row against one instant of its own. A row landing on the wrong side at the
// boundary changes its position in an over-long list, never the verdict shown.
func openTasksOrder(slippedFirst bool, zoneSQL string) string {
	order := storekit.TaskDueOrderInSQL("a", zoneSQL)
	if slippedFirst {
		slipped := storekit.TaskDueBeforeInSQL("a", "now()", zoneSQL)
		return slipped + ` DESC,
		         CASE WHEN ` + slipped + ` THEN ` + order + ` END DESC,
		         ` + order + ` ASC NULLS LAST, a.created_at ASC, a.id ASC`
	}
	return order + ` ASC NULLS LAST, a.id ASC`
}

// openTasksDefaultLimit and openTasksMaxLimit bound one sweep. The read is a
// review set rather than a report, and a caller that asks for more than the
// ceiling is given the ceiling rather than refused — the truncation flag is
// what makes that honest.
const (
	openTasksDefaultLimit = 50
	openTasksMaxLimit     = 200
)

// ListOpenTasks answers one page of open promises under the caller's row
// scope, and whether the sweep stopped at its bound.
//
// The truncation flag is returned rather than a cursor. This read exists to
// be judged as a set — "are we behind on our promises" — and a caller handed
// a cursor would page a ranking whose head is the whole answer. Saying the
// bound was hit is what a reviewer needs; the next page is not.
func (s *Store) ListOpenTasks(ctx context.Context, in ListOpenTasksInput) ([]OpenTask, bool, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, false, err
	}
	var tasks []OpenTask
	var truncated bool
	err := s.tx(ctx, func(tx pgx.Tx) (err error) {
		if in.AsOf.IsZero() {
			in.AsOf = s.now()
		}
		tasks, truncated, err = listOpenTasks(ctx, tx, in)
		return err
	})
	return tasks, truncated, err
}

// ListOpenTasksTx is ListOpenTasks inside a caller-opened transaction — the
// composite record read, whose commitments must describe the same instant as
// its other sections. Same gate, same bound; only the transaction is borrowed.
func (s *Store) ListOpenTasksTx(ctx context.Context, tx pgx.Tx, in ListOpenTasksInput) ([]OpenTask, bool, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, false, err
	}
	if in.AsOf.IsZero() {
		in.AsOf = s.now()
	}
	return listOpenTasks(ctx, tx, in)
}

func listOpenTasks(ctx context.Context, tx pgx.Tx, in ListOpenTasksInput) ([]OpenTask, bool, error) {
	if err := ensureNarrowingVisible(ctx, tx, in); err != nil {
		return nil, false, err
	}
	limit := openTasksLimit(in.Limit)
	args := []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	identities, err := storekit.MailSeatIdentitiesSQL(ctx, tx, arg)
	if err != nil {
		return nil, false, err
	}
	where, err := openTasksFilter(ctx, in, identities, arg)
	if err != nil {
		return nil, false, err
	}
	zoneSQL := storekit.DayZoneSQL(in.DayZone, arg)
	columns := openTaskColumns(openTasksMoment(in, arg), zoneSQL)
	rows, err := tx.Query(ctx, `SELECT `+columns+`
		FROM activity a
		LEFT JOIN app_user u ON u.id = a.assignee_id
		WHERE `+joinAnd(where)+
		// NULLS LAST is the ascending default and is spelled anyway: an
		// undated promise sorts after every dated one, and that is a product
		// decision rather than a property of the index it happens to match.
		sprintf(` ORDER BY %s LIMIT %d`, openTasksOrder(in.MostRecentlySlippedFirst, zoneSQL), limit+1), args...)
	if err != nil {
		return nil, false, err
	}
	// Collected rather than streamed: the "about" projection runs a second
	// query on this same transaction, which needs the cursor closed first.
	tasks, err := pgx.CollectRows(rows, scanOpenTask)
	if err != nil {
		return nil, false, err
	}
	truncated := len(tasks) > limit
	if truncated {
		tasks = tasks[:limit]
	}
	if err := attachTaskAbout(ctx, tx, tasks); err != nil {
		return nil, false, err
	}
	if err := attachOpenTaskEvidence(ctx, tx, in.AsOf, tasks); err != nil {
		return nil, false, err
	}
	return tasks, truncated, nil
}

// ensureNarrowingVisible gates the record a sweep was narrowed TO, before any
// promise about it is read.
//
// The activity scope below is an ANY-LINK rule: a task reachable through one
// visible record is readable. So a task linked to both a deal the caller may
// see and a project they may not passes it — and without this check, narrowing
// to that project's id would return the task, which answers "yes, this project
// exists and has promises on it" to someone who may not read it. Whether the
// narrowing record is visible is a different question from whether the task is,
// and it is asked here rather than left to whichever caller remembers.
//
// Out of scope answers ErrNotFound, the same as an id that names nothing —
// existence-hiding, exactly as reading the record directly would.
func ensureNarrowingVisible(ctx context.Context, tx pgx.Tx, in ListOpenTasksInput) error {
	if in.WithinProjectID != nil {
		if err := RequireProjectScope(ctx, tx, *in.WithinProjectID); err != nil {
			return err
		}
	}
	return ensureNarrowingTargetVisible(ctx, tx, in.EntityType, in.EntityID)
}

// ensureNarrowingTargetVisible is the gate itself, over the (type, id) pair
// alone, so the timeline read and the open-task sweep ask the identical
// question. Held in one place because two spellings of an existence-hiding
// rule is how one of them ends up missing a record type the other has.
func ensureNarrowingTargetVisible(ctx context.Context, tx pgx.Tx, entityType *string, entityID *ids.UUID) error {
	if entityType == nil || entityID == nil {
		return nil
	}
	if linkColumn(*entityType) == "" {
		return &InvalidLinkTypeError{EntityType: *entityType}
	}
	// Row scope reads every deal and company, so a role without the type's
	// read grant would learn which activities a record it cannot open holds.
	if err := auth.Require(ctx, *entityType, principal.ActionRead); err != nil {
		return err
	}
	// The record type IS the table name for every arm of this vocabulary, which
	// is the same identity linkNameCoalesce reads.
	return auth.EnsureVisible(ctx, tx, *entityType, *entityID)
}

// openTasksFilter builds the predicate: the two columns that define an open
// promise, the caller's row scope, and whatever the input narrowed to.
func openTasksFilter(ctx context.Context, in ListOpenTasksInput, identities string, arg func(any) int) (where []string, err error) {
	where = []string{
		// The definition of the set, and the partial index's own predicate.
		"a.kind = 'task'",
		"a.is_done = false",
		activityLive,
	}
	// The timeline's own scope rule: an activity carries no owner, so who may
	// read one is decided by the records it links to. A task is the most
	// personal row on that table — it names what a colleague undertook — so
	// it is scoped exactly as the timeline is, through auth rather than here.
	scope, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return nil, err
	}
	if scope != "" {
		where = append(where, scope)
	}
	if !in.AsOf.IsZero() {
		where = append(where, CurrentTaskClause("a", in.AsOf, identities, arg))
	}
	if in.AssigneeID != nil {
		where = append(where, sprintf("a.assignee_id = $%d", arg(*in.AssigneeID)))
	}
	if in.ExcludePastSuggestions {
		where = append(where, "NOT "+pastDealSuggestionSQL(ctx))
	}
	if in.ExcludeSystemMinted {
		keep := "NOT " + SystemMintedExpr("a")
		if in.KeepSourceSystem != "" {
			keep = "(" + keep + sprintf(" OR a.source_system = $%d)", arg(in.KeepSourceSystem))
		}
		where = append(where, keep)
	}
	if len(in.OnlySourceSystems) > 0 {
		where = append(where, sprintf("a.source_system = ANY($%d)", arg(in.OnlySourceSystems)))
	}
	if in.WithinProjectID != nil {
		where = append(where, ActivityWithinProject(arg(*in.WithinProjectID)))
	}
	if in.EntityType != nil && in.EntityID != nil {
		target, ok := linkTargetOf(*in.EntityType)
		if !ok {
			return nil, &InvalidLinkTypeError{EntityType: *in.EntityType}
		}
		// EXISTS rather than a join: a task linked to both a project and its
		// deal must stay ONE row, or the bound above would count it twice and
		// the reviewer would read the same promise as two.
		where = append(where, "EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = a.id AND "+target.linkedSQL("l", arg(*in.EntityID))+")")
	}
	if in.AssignedToOrNobody != nil {
		where = append(where, sprintf("(a.assignee_id IS NULL OR a.assignee_id = $%d)", arg(*in.AssignedToOrNobody)))
	}
	return where, nil
}

// attachTaskAbout fills the records each promise is about, in ONE query for
// the whole page.
//
// A link whose target this caller may not read is DROPPED rather than
// projected as a bare id, which is the rule the timeline's own link
// projection keeps and for the same reason: "may I read this task" is an
// any-link question, and answering it yes does not license naming every
// other record the task touches. The rule has one spelling —
// auth.LinkTargetReadableClause, and both readers ask it.
func attachTaskAbout(ctx context.Context, tx pgx.Tx, tasks []OpenTask) error {
	if len(tasks) == 0 {
		return nil
	}
	taskIDs := make([]ids.UUID, len(tasks))
	at := make(map[ids.UUID]int, len(tasks))
	for i, t := range tasks {
		taskIDs[i] = t.ID
		at[t.ID] = i
	}
	args := []any{taskIDs}
	arg := func(v any) int { args = append(args, v); return len(args) }
	visible, err := auth.LinkTargetReadableClause(ctx, "al", arg)
	if err != nil {
		return err
	}
	if visible == "" {
		visible = scopeUnbounded
	}
	rows, err := tx.Query(ctx, `
		SELECT al.activity_id, al.entity_type, `+linkIDCoalesceQualified("al")+`,
			coalesce(`+linkNameCoalesce("al")+`, '')
		FROM activity_link al
		WHERE al.activity_id = ANY($1) AND `+visible+`
		ORDER BY al.activity_id, al.entity_type, al.id`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var taskID ids.UUID
		var about TaskAbout
		if err := rows.Scan(&taskID, &about.EntityType, &about.EntityID, &about.Name); err != nil {
			return err
		}
		if i, ok := at[taskID]; ok {
			tasks[i].About = append(tasks[i].About, about)
		}
	}
	return rows.Err()
}

// TitleIn leaves the recorded subject intact for dismissal and refresh fingerprints.
func (t OpenTask) TitleIn(language string) string {
	if t.systemText == nil {
		return t.Subject
	}
	subject, _ := t.systemText.Displays(t.Subject, "", textlang.Lang(language))
	title, _ := ReaderWords(commonapi.Activity{Subject: &t.Subject, SystemDisplay: &commonapi.SystemDisplay{Subject: subject}})
	return title
}

func scanOpenTask(row pgx.CollectableRow) (OpenTask, error) {
	var t OpenTask
	err := row.Scan(&t.ID, &t.Subject, &t.DueAt, &t.DueHasTime, &t.AssigneeID, &t.AssigneeName, &t.CreatedAt, &t.DueIntent, &t.Version, &t.Overdue, &t.SourceSystem, &t.sourceKey, &t.SourceActivityID, &t.systemText)
	t.DueHasTime = t.DueHasTime && t.DueAt != nil
	return t, err
}

// openTasksLimit resolves one sweep's bound: the caller's ask when it is
// within the ceiling, the default when they named none, the ceiling when
// they asked for more than this read serves.
func openTasksLimit(asked int) int {
	switch {
	case asked <= 0:
		return openTasksDefaultLimit
	case asked > openTasksMaxLimit:
		return openTasksMaxLimit
	default:
		return asked
	}
}

// joinAnd renders the WHERE terms. The terms are always non-empty here — the
// two that define the set are unconditional — so there is no empty-predicate
// case to invent a TRUE for.
func joinAnd(terms []string) string {
	out := terms[0]
	var outSb364 strings.Builder
	for _, term := range terms[1:] {
		outSb364.WriteString(" AND " + term)
	}
	out += outSb364.String()
	return out
}

func openTaskColumns(moment, zoneSQL string) string {
	return "a.id, coalesce(a.subject, ''), " + storekit.TaskDueSQL("a") +
		", a.due_has_time, a.assignee_id, coalesce(u.display_name, ''), a.created_at, " + storekit.IntentWireSQL("a", "due") +
		", a.version, " + storekit.TaskDueBeforeInSQL("a", moment, zoneSQL) +
		", coalesce(a.source_system, ''), coalesce(a.source_id,''), a.source_activity_id, a.system_text"
}

// openTasksMoment is the SQL for the instant a sweep judges lateness against:
// its AsOf, or the database clock when the caller named none.
func openTasksMoment(in ListOpenTasksInput, arg func(any) int) string {
	if in.AsOf.IsZero() {
		return "now()"
	}
	return sprintf("$%d", arg(in.AsOf))
}
