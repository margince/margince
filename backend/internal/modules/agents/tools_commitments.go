// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

// review_commitments: the open promises this workspace has made, earliest due
// date first, each with the contact who owes it and the record it was made
// about.
//
// MOST OVERDUE FIRST, and the order is kernel/owedwork's — the same ranking the
// contact and company pages apply, so an agent and a reader looking at one
// account agree about what is most overdue. Among late promises the one whose
// deadline passed LAST leads, because that is the one still recoverable; then
// the rest by nearest deadline, with undated ones behind them.
//
// The order matters more than a display choice would, because the bound cuts
// against it: read earliest-first and truncated, a bounded answer holds the
// oldest promises and drops the one that slipped yesterday.
//
// A promise here is EITHER a task nobody ticked off or a commitment an
// extractor read out of a captured conversation. The two are unlinked rows, so
// one promise both said and typed appears twice; what is absent is a promise
// made where nothing was captured at all. The description says both, and the
// tool refuses to imply more than the rows support.
//
// THE TOOL IS CLOCK-FREE. The seam stamps the instant it swept at, and
// everything below is a pure function of (due date, that instant) — which is
// what makes the state of every row reproducible in a test without a real
// clock, and what stops two rows in one answer being judged against two
// different "nows".

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/elapsed"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// CommitmentAbout is one record an open promise was made about.
type CommitmentAbout struct {
	EntityType string   `json:"entity_type"`
	EntityID   ids.UUID `json:"entity_id"`
	// Name is what a human calls that record. Empty where the record has no
	// name of its own — a lead captured as an email address and nothing else
	// — which a reader shows as the id rather than as a blank.
	Name string `json:"name,omitempty"`
}

// OpenCommitment is one outstanding promise as the seam read it, from either
// of the two places a promise gets written down.
//
// EXACTLY ONE OF TaskID AND ClaimID. A promise that became a task arrives as
// its task; a claim arrives only while no task holds it. A task a rep typed
// beside an extracted promise is still a second row — guessing which pairs
// mean one promise would be this surface inventing a fact.
type OpenCommitment struct {
	// Source is `task` or `conversation`, and says which of the two ids below
	// is set.
	Source string
	// TaskID is the task activity, for a task-sourced promise.
	TaskID *ids.UUID
	// ClaimID is the extracted commitment, and SourceActivityID is the message
	// it was read from — which is what a reader opens to check it.
	ClaimID          *ids.UUID
	SourceActivityID *ids.UUID
	// Quote is the sentence the promise was made in. Claims only: a task
	// carries what somebody retyped and has nothing to quote.
	Quote   string
	Subject string
	DueAt   *time.Time
	// DueHasTime is true when DueAt names a time of day; a claim never does.
	DueHasTime bool
	DueIntent  *commonapi.IntentTime
	// Overdue is the task's own lateness under the one due-day rule, set by a
	// reader that judged it. Nil means judge DueAt as an instant.
	Overdue *bool
	// FiledAt is when the promise was made: a task's creation, a claim's
	// message. It breaks ties between two promises sharing a deadline, so the
	// answer does not depend on which source a seam happened to read first.
	FiledAt      time.Time
	AssigneeID   *ids.UUID
	AssigneeName string
	About        []CommitmentAbout
}

// The two places a promise is recorded, as this surface names them.
const (
	// CommitmentFromTask is a promise somebody typed as a task.
	CommitmentFromTask = "task"
	// CommitmentFromConversation is a promise an extractor read out of a
	// captured conversation and nobody typed.
	CommitmentFromConversation = "conversation"
)

// CommitmentSweep is ONE reading of the open-promise set: the rows, the
// instant they are judged against, and whether the sweep stopped at its
// bound.
//
// AsOf travels with the rows rather than being taken by the tool, so the
// answer states the instant its own states were derived from. A reader
// handed states without the instant cannot tell a stale answer from a fresh
// one, and "overdue" is a claim that is only true relative to a moment.
type CommitmentSweep struct {
	AsOf time.Time
	// TimeZone is the installation's zone, where a due date is a day.
	TimeZone    string
	Commitments []OpenCommitment
	Truncated   bool
}

// CommitmentQuery narrows one sweep to what the caller asked for.
type CommitmentQuery struct {
	AssigneeID *ids.UUID
	// WithinProjectID keeps the promises filed under this project or under
	// none; ones filed under another project drop out.
	WithinProjectID *ids.UUID
	Limit           int
}

// CommitmentLister serves the row-scoped open-promise set. Compose
// implements it over the activities module's own gated read, so RBAC and the
// timeline's row scope apply exactly as they do on the HTTP surface.
type CommitmentLister func(ctx context.Context, in CommitmentQuery) (CommitmentSweep, error)

// RegisterCommitmentTool wires the open-promise review. No lister, no tool: a
// surface that cannot ground its answer does not pretend to.
func RegisterCommitmentTool(r *Registry, list CommitmentLister) {
	if list == nil {
		return
	}
	r.Register(reviewCommitments{list: list})
}

// The states one promise can be in, and the whole vocabulary of them.
//
// THERE IS NO "DUE TODAY". The three states below need no calendar: a
// promise either has no date, has passed its date, or has not. The exact due
// date rides alongside, with the installation's time_zone for a reader who
// prints it as a day.
const (
	commitmentUndated  = "undated"
	commitmentOverdue  = "overdue"
	commitmentUpcoming = "upcoming"
)

// commitmentsTruncatedMessage is the same rule the other bounded reads on
// this surface state: a set that stopped at its cap is not the whole set, and
// a model told nothing reports it as one. It matters more here than most,
// because the question this tool answers is "is anything being dropped".
const commitmentsTruncatedMessage = "More open commitments exist than are listed here. " +
	"Report these as the most overdue commitments found, not as everything outstanding."

// maxCommitments bounds one call. It is the schema's maximum and the
// server-side ceiling both, so a caller that omits the argument gets a
// bounded read rather than the whole table.
const maxCommitments = 50

// CommitmentSweepLimit is how many promises one call serves, for a seam that
// merges more than one source.
//
// The bound belongs to the TOOL, not to either read behind it. Each source has
// a default of its own — they differ — so a seam that passed the caller's zero
// straight through would return whatever the two happened to add up to, and
// report nothing as cut because neither read had hit its own bound.
func CommitmentSweepLimit(asked int) int {
	if asked <= 0 || asked > maxCommitments {
		return maxCommitments
	}
	return asked
}

type reviewCommitments struct{ list CommitmentLister }

func (t reviewCommitments) Spec() mcp.ToolSpec {
	return mcp.ToolSpec{
		Name: "review_commitments", Title: "Review open commitments", Version: toolVersionV1,
		ProductMadeAnswer: true,
		Description:       reviewCommitmentsCopy.render(),
		Instead:           reviewCommitmentsCopy.Instead,
		RequiredScope:     principal.ScopeRead, Tier: mcp.TierAutoExecute,
		Unlisted:  true,
		OpenAPIOp: "listOpenCommitments",
		InputSchema: schema(`{"type":"object","properties":{
			"assignee_id":{"type":"string","format":"uuid","description":"Narrow to one owner's commitments; omit for everyone's"},
			"project_id":{"type":"string","format":"uuid","description":"Keep only commitments filed under this project or under none"},
			"limit":{"type":"integer","minimum":1,"maximum":50,"description":"Cap the set; omit for 50, the server-side ceiling"}},
			"additionalProperties":false}`),
		OutputSchema: schemaFor[ReviewCommitmentsResult](),
	}
}

func (t reviewCommitments) Handle(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	var args struct {
		AssigneeID *ids.UUID `json:"assignee_id"`
		ProjectID  *ids.UUID `json:"project_id"`
		Limit      int       `json:"limit"`
	}
	if err := decodeArgs(in, &args); err != nil {
		return nil, err
	}
	if err := requireCommitmentLimit(args.Limit); err != nil {
		return nil, err
	}
	sweep, err := t.list(ctx, CommitmentQuery{AssigneeID: args.AssigneeID, WithinProjectID: args.ProjectID, Limit: args.Limit})
	if err != nil {
		return nil, err
	}
	// The items carry task subjects and the names of the records they are
	// about, read off rows this call does not hand over — so the answer is
	// tainted with their content.
	noteDerivedContent(ctx)
	loc, err := loadSweepZone(sweep.TimeZone)
	if err != nil {
		return nil, err
	}
	items := make([]CommitmentItem, 0, len(sweep.Commitments))
	for _, c := range sweep.Commitments {
		item := c.wire(sweep.AsOf, loc)
		noteCommitmentEvidence(ctx, item)
		items = append(items, item)
	}
	if sweep.Truncated {
		noteWarning(ctx, warningSweepTruncated, commitmentsTruncatedMessage)
	}
	return json.Marshal(ReviewCommitmentsResult{AsOf: sweep.AsOf, TimeZone: sweep.TimeZone, Commitments: items})
}

// requireCommitmentLimit refuses a limit the schema already forbids. The
// schema is what a well-behaved client reads; this is what holds for one that
// did not, and it names the bound rather than restating the shape.
func requireCommitmentLimit(limit int) error {
	if limit >= 0 && limit <= maxCommitments {
		return nil
	}
	return &BadArgsError{
		Cause:    fmt.Errorf("limit %d is outside the range this tool serves", limit),
		Guidance: fmt.Sprintf("omit it, or ask for 1..%d", maxCommitments),
	}
}

// RankedDue is the instant the promise is judged and ranked at. A task with a
// chosen date and no time is due at the end of that date in loc.
func (c OpenCommitment) RankedDue(loc *time.Location) *time.Time {
	return deadline.TaskDueOn(c.DueAt, c.DueHasTime, storekit.WallClock(c.DueIntent), loc)
}

// wire turns one swept promise into the item a caller is served, with the
// state it is in as of the sweep's own instant.
func (c OpenCommitment) wire(asOf time.Time, loc *time.Location) CommitmentItem {
	item := CommitmentItem{
		TaskID: c.TaskID, ClaimID: c.ClaimID, Source: c.Source,
		SourceActivityID: c.SourceActivityID,
		Quote:            c.Quote, Subject: c.Subject, DueAt: c.DueAt,
		DueHasTime: c.DueHasTime,
		DueIntent:  c.DueIntent,
		State:      c.state(asOf),
		// Never null: a model handed null reads it as "unknown" where an empty
		// array says "this promise names no record".
		About: c.About,
	}
	if item.About == nil {
		item.About = []CommitmentAbout{}
	}
	if c.AssigneeID != nil {
		item.AssigneeID = c.AssigneeID
		item.AssigneeName = c.AssigneeName
	}
	if days, overdue := c.daysOverdue(asOf, loc); overdue {
		item.DaysOverdue = &days
	} else if c.late() {
		// Late by its chosen date while its instant has not passed yet.
		item.DaysOverdue = new(0)
	}
	return item
}

// daysOverdue counts calendar days late in loc. A task with only a date counts
// from its picked date, the rule that ranks it.
func (c OpenCommitment) daysOverdue(asOf time.Time, loc *time.Location) (int, bool) {
	if wall := storekit.WallClock(c.DueIntent); c.DueAt != nil && !c.DueHasTime && wall != "" && loc != nil {
		if offset, ok := deadline.WallDayOffset(wall, asOf, loc); ok {
			return -offset, offset < 0
		}
	}
	return daysOverdue(c.DueAt, asOf, loc)
}

// late says the reader that built this row judged it overdue by the one task
// rule, which a chosen date cannot get from its instant.
func (c OpenCommitment) late() bool { return c.Overdue != nil && *c.Overdue }

func (c OpenCommitment) state(asOf time.Time) string {
	if c.late() {
		return commitmentOverdue
	}
	return commitmentState(c.DueAt, asOf)
}

// commitmentState judges one promise against the instant the set was swept at.
//
// The boundary is deadline.Passed's, so this surface and every list, card and
// figure the same contact can open agree about the same promise.
func commitmentState(dueAt *time.Time, asOf time.Time) string {
	switch {
	case dueAt == nil:
		return commitmentUndated
	case deadline.Passed(dueAt, asOf):
		return commitmentOverdue
	default:
		return commitmentUpcoming
	}
}

// daysOverdue counts calendar days in loc past the date, as the record cards do.
// The bool says whether the promise is late at all.
func daysOverdue(dueAt *time.Time, asOf time.Time, loc *time.Location) (int, bool) {
	if !deadline.Passed(dueAt, asOf) {
		return 0, false
	}
	if loc == nil {
		loc = time.UTC
	}
	return elapsed.Days(*dueAt, asOf, loc), true
}

// noteCommitmentEvidence records the row a promise was read from, whichever
// kind it is.
//
// Both point at an activity: a task IS an activity row, and a claim quotes the
// message it was extracted from. So the caller's evidence trail lands on
// something they can open either way, which is what the trail is for.
func noteCommitmentEvidence(ctx context.Context, item CommitmentItem) {
	switch {
	case item.TaskID != nil:
		noteEvidence(ctx, datasource.EntityActivity, *item.TaskID)
	case item.SourceActivityID != nil:
		noteEvidence(ctx, datasource.EntityActivity, *item.SourceActivityID)
	}
}

// loadSweepZone resolves the installation zone a sweep names. A caller with no
// zone to offer counts its days on UTC's calendar.
func loadSweepZone(name string) (*time.Location, error) {
	if name == "" {
		return time.UTC, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("the sweep's time zone %q does not resolve: %w", name, err)
	}
	return loc, nil
}
