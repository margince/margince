// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package weekly

// The weekly retrospective over real migrated Postgres.
//
// The two guarantees this suite exists for are the two the plan calls out, and
// neither is visible from a unit test: a weekly must never become "the latest
// morning brief", and a past week must survive its deals being deleted.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/installseam"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/compose/weekly/narrative"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// weekClock is a Wednesday, so "the week that just closed" is unambiguous and
// the fixture's own week is not the one under review.
var weekClock = time.Date(2026, 6, 10, 9, 0, 0, 0, time.UTC)

type weekEnv struct {
	*recordfixture.Env
	engine *Engine
	repCtx context.Context
}

func setupWeekly(t *testing.T) *weekEnv {
	t.Helper()
	// One test merges two won deals, so the store needs the merge edges.
	e := recordfixture.SetupWith(t, installseam.Deals())
	return &weekEnv{
		Env: e,
		// No membership seam: this suite is about the PER-REP weekly, which is
		// gated on being its own owner and never asks which team a reader is
		// on. A seam bound here would be wiring the tests need and production
		// does not exercise on this path.
		engine: NewEngine(e.Pool, nil),
		repCtx: e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AdminPerms),
	}
}

// THE PLAN'S FIRST GUARANTEE. A weekly row must never be read as the latest
// brief: briefLastView orders brief_run by generated_at to decide the next
// morning's overnight window, so a Friday weekly landing there would silently
// reset what Saturday's brief counts as "changed overnight".
func TestAWeeklyNeverBecomesTheLatestMorningBrief(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)
	owner := testworkspace.OwnerConn(t)

	if _, _, err := e.engine.AssembleFor(e.repCtx, weekClock); err != nil {
		t.Fatalf("assembling the week: %v", err)
	}

	// The weekly wrote NOTHING into the brief's tables. Asserted against the
	// tables rather than against the brief's behaviour, because this is a
	// structural claim: the two aggregates do not share a row.
	var runs int
	if err := owner.QueryRow(context.Background(),
		`SELECT count(*) FROM brief_run`).Scan(&runs); err != nil {
		t.Fatal(err)
	}
	if runs != 0 {
		t.Errorf("assembling a weekly wrote %d brief_run row(s) — a weekly that lands there "+
			"becomes the latest brief and resets the next morning's overnight window", runs)
	}
}

// THE PLAN'S SECOND GUARANTEE. Deleting a deal cascades brief_item rows away,
// which is why the weekly cannot hang off them. A past week that quietly loses
// a line because somebody cleaned up a deal is a record nobody can trust.
func TestAPastWeekSurvivesItsDealsBeingDeleted(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)
	owner := testworkspace.OwnerConn(t)
	ctx := context.Background()

	// A deal won inside the week under review, seeded through the REAL writer:
	// a hand-inserted row is one the product never produces, and a test that
	// supplies its own version of production proves nothing about production.
	pipeline, _, _ := recordfixture.DealFixture(t, e.Env)
	var stage ids.UUID
	if err := owner.QueryRow(ctx,
		`SELECT id FROM stage WHERE pipeline_id = $1 ORDER BY position LIMIT 1`, pipeline).
		Scan(&stage); err != nil {
		t.Fatal(err)
	}
	repOwner := ids.From[ids.UserKind](e.Rep1)
	created, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
		Name: "Weber Rahmenvertrag", PipelineID: pipeline,
		StageID: ids.From[ids.StageKind](stage), Source: "manual", OwnerID: &repOwner,
	})
	if err != nil {
		t.Fatal(err)
	}
	dealID := ids.UUID(created.Id)
	// Closed inside the week. The close itself is a column update because the
	// week under review is in the past and the writer stamps now().
	closedAt := weekClock.AddDate(0, 0, -4)
	if _, err := owner.Exec(ctx, `
		UPDATE deal SET status = 'won', closed_at = $2, amount_minor = 4200000,
		                currency = 'EUR', fx_rate_to_base = 1
		 WHERE id = $1`, dealID, closedAt); err != nil {
		t.Fatal(err)
	}

	review, wrote, err := e.engine.AssembleFor(e.repCtx, weekClock)
	if err != nil {
		t.Fatalf("assembling the week: %v", err)
	}
	if !wrote {
		t.Fatal("the first assembly reported the week already existed")
	}
	if review.Counts.DealsWon != 1 {
		t.Fatalf("the week counts %d won, want 1", review.Counts.DealsWon)
	}
	if len(review.Deals) != 1 || review.Deals[0].Label != "Weber Rahmenvertrag" {
		t.Fatalf("the week's deal lines = %+v, want the won deal by name", review.Deals)
	}

	// Now the deal is deleted outright — the case brief_item cannot survive.
	if _, err := owner.Exec(ctx, `DELETE FROM deal WHERE id = $1`, dealID); err != nil {
		t.Fatalf("deleting the deal: %v", err)
	}

	after, err := e.engine.LatestReview(e.repCtx, nil)
	if err != nil {
		t.Fatalf("reading the review after the deal was deleted: %v", err)
	}
	if after.Counts.DealsWon != 1 {
		t.Errorf("the past week now counts %d won, want 1 — deleting a deal rewrote history",
			after.Counts.DealsWon)
	}
	if len(after.Deals) != 1 {
		t.Fatalf("the past week now has %d deal line(s), want 1 — the line was cascaded away",
			len(after.Deals))
	}
	// And it still says what it said: the label was frozen, not joined.
	if after.Deals[0].Label != "Weber Rahmenvertrag" {
		t.Errorf("the surviving line reads %q, want the name the deal carried that week",
			after.Deals[0].Label)
	}

	// The archive's index reads the same frozen figures as the review.
	weeks, err := e.engine.ListWeeks(e.repCtx, 1)
	if err != nil {
		t.Fatalf("listing the weeks: %v", err)
	}
	want := Money{WonMinor: after.Money.WonMinor, Currency: after.Money.Currency, Known: after.Money.Known}
	if len(weeks) != 1 || weeks[0].DealsWon != 1 || weeks[0].Won != want {
		t.Errorf("the index entry = %+v, want 1 won worth %+v", weeks, want)
	}
}

// A second run inside the same week reads the first rather than writing a
// second. The dispatcher ticks more than once on purpose so a worker that was
// down still backfills; the constraint is what makes that safe.
func TestASecondAssemblyInOneWeekReadsTheFirst(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)
	owner := testworkspace.OwnerConn(t)

	first, created, err := e.engine.AssembleFor(e.repCtx, weekClock)
	if err != nil || !created {
		t.Fatalf("first assembly: created=%v err=%v", created, err)
	}
	second, createdAgain, err := e.engine.AssembleFor(e.repCtx, weekClock.Add(6*time.Hour))
	if err != nil {
		t.Fatalf("second assembly: %v", err)
	}
	if createdAgain {
		t.Error("the second assembly wrote a second review for one week")
	}
	if second.ID != first.ID {
		t.Errorf("the second assembly returned review %s, want the first (%s)", second.ID, first.ID)
	}

	var reviews int
	if err := owner.QueryRow(context.Background(),
		`SELECT count(*) FROM weekly_review`).Scan(&reviews); err != nil {
		t.Fatal(err)
	}
	if reviews != 1 {
		t.Errorf("%d reviews exist for one rep-week, want 1", reviews)
	}
}

// Another rep's week is never served as mine.
func TestAnotherRepsWeekIsNeverServedAsMine(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)

	if _, _, err := e.engine.AssembleFor(e.repCtx, weekClock); err != nil {
		t.Fatal(err)
	}
	rep2 := e.As(e.Rep2, []ids.UUID{e.Team1}, testworkspace.AdminPerms)
	if _, err := e.engine.LatestReview(rep2, nil); err == nil {
		t.Error("rep2 was served rep1's weekly review")
	}
}

// The review measures the week that CLOSED, not the one being lived. A
// retrospective of a week still in progress would be rewritten every day it
// ran.
func TestTheReviewMeasuresTheWeekThatClosed(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)
	owner := testworkspace.OwnerConn(t)

	review, _, err := e.engine.AssembleFor(e.repCtx, weekClock)
	if err != nil {
		t.Fatal(err)
	}
	var thisWeek time.Time
	if err := owner.QueryRow(context.Background(),
		`SELECT date_trunc('week', $1::timestamptz)::date`, weekClock).Scan(&thisWeek); err != nil {
		t.Fatal(err)
	}
	want := thisWeek.AddDate(0, 0, -7)
	if !review.LocalWeekStart.Equal(want) {
		t.Errorf("the review covers the week of %s, want the closed week of %s",
			review.LocalWeekStart.Format(time.DateOnly), want.Format(time.DateOnly))
	}
}

// The count and the list must agree. A deal that closed this week also has a
// stage change that closed it — counting that as a move told the rep one thing
// twice, and the list already excluded it, so the number and the lines
// disagreed by exactly the deals that mattered most.
func TestTheMovedCountAgreesWithTheMovedLines(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)
	owner := testworkspace.OwnerConn(t)
	ctx := context.Background()

	pipeline, _, _ := recordfixture.DealFixture(t, e.Env)
	var first, second ids.UUID
	rows, err := owner.Query(ctx,
		`SELECT id FROM stage WHERE pipeline_id = $1 ORDER BY position LIMIT 2`, pipeline)
	if err != nil {
		t.Fatal(err)
	}
	stages := []ids.UUID{}
	for rows.Next() {
		var id ids.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		stages = append(stages, id)
	}
	rows.Close()
	if len(stages) < 2 {
		t.Fatalf("the fixture seeds %d stages, this test needs 2", len(stages))
	}
	first, second = stages[0], stages[1]

	repOwner := ids.From[ids.UserKind](e.Rep1)
	deal, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
		Name: "Closed after moving", PipelineID: pipeline,
		StageID: ids.From[ids.StageKind](first), Source: "manual", OwnerID: &repOwner,
	})
	if err != nil {
		t.Fatal(err)
	}
	dealID := ids.UUID(deal.Id)
	inWeek := weekClock.AddDate(0, 0, -4)
	// It moved AND closed inside the week — the shape that double-counted.
	if _, err := owner.Exec(ctx, `
		INSERT INTO deal_stage_history (deal_id, from_stage_id, to_stage_id, changed_by, changed_at)
		VALUES ($1, $2, $3, 'human:x', $4)`, dealID, first, second, inWeek); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `
		UPDATE deal SET status = 'won', closed_at = $2, amount_minor = 1000,
		                currency = 'EUR', fx_rate_to_base = 1
		 WHERE id = $1`, dealID, inWeek); err != nil {
		t.Fatal(err)
	}

	review, _, err := e.engine.AssembleFor(e.repCtx, weekClock)
	if err != nil {
		t.Fatal(err)
	}
	var movedLines int
	for _, line := range review.Deals {
		if line.Outcome == OutcomeMoved {
			movedLines++
		}
	}
	if review.Counts.DealsMoved != movedLines {
		t.Errorf("the week counts %d moved but lists %d moved line(s) — the number and the "+
			"list disagree by the deals that also closed",
			review.Counts.DealsMoved, movedLines)
	}
	if review.Counts.DealsWon != 1 {
		t.Errorf("the closed deal counts %d won, want 1", review.Counts.DealsWon)
	}
}

// Delivered is scoped to what was promised. Counting everything finished in the
// week against everything due in it can print "4 of 2", which is not a number
// anybody can act on.
func TestDeliveredNeverExceedsPromised(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)
	owner := testworkspace.OwnerConn(t)

	// A task due BEFORE the week but finished inside it: real work, and not
	// part of this week's promise.
	before := weekClock.AddDate(0, 0, -20)
	inWeek := weekClock.AddDate(0, 0, -4)
	id := testworkspace.SeedIDRow(t, owner, `
		INSERT INTO activity (id, kind, subject, occurred_at, due_at, is_done, done_at,
		                      assignee_id, source, captured_by)
		VALUES ($1, 'task', 'older promise', $2, $2, true, $3, $4, 'manual', 'human:x')`,
		before, inWeek, e.Rep1)
	_ = id

	review, _, err := e.engine.AssembleFor(e.repCtx, weekClock)
	if err != nil {
		t.Fatal(err)
	}
	if review.Counts.TasksDone > review.Counts.TasksDue {
		t.Errorf("the week reports %d done of %d due — a ratio over one is not a reading",
			review.Counts.TasksDone, review.Counts.TasksDue)
	}
}

// The sentence is a SECOND write onto a committed review, and it is
// idempotent by replacement: a later pass is a correction, not an addition.
func TestTheWeeksSentenceIsWrittenAndReplaced(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)

	review, _, err := e.engine.AssembleFor(e.repCtx, weekClock)
	if err != nil {
		t.Fatal(err)
	}
	// Before any pass: no sentence and no stamp, which is what tells the
	// screen nobody looked.
	if review.Narrative != "" || review.NarratedAt != nil {
		t.Fatalf("a freshly measured week already carries a sentence: %+v", review)
	}

	for _, sentence := range []string{"First reading.", "Corrected reading."} {
		if err := e.engine.Narrate(e.repCtx, review.ID, sentence, weekClock); err != nil {
			t.Fatalf("narrating %q: %v", sentence, err)
		}
	}
	after, err := e.engine.LatestReview(e.repCtx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if after.Narrative != "Corrected reading." {
		t.Errorf("the week reads %q, want only the corrected sentence", after.Narrative)
	}
	if after.NarratedAt == nil {
		t.Error("the narrated review carries no stamp")
	}
}

// A pass that ran and found the week unremarkable writes the STAMP with no
// sentence. Collapsing that into "no sentence" would make an honest quiet week
// indistinguishable from a week nobody looked at.
func TestAPassThatFoundNothingStillStampsTheWeek(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)

	review, _, err := e.engine.AssembleFor(e.repCtx, weekClock)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.engine.Narrate(e.repCtx, review.ID, "", weekClock); err != nil {
		t.Fatalf("narrating an empty sentence: %v", err)
	}
	after, err := e.engine.LatestReview(e.repCtx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if after.Narrative != "" {
		t.Errorf("an empty sentence was stored as %q, want none", after.Narrative)
	}
	if after.NarratedAt == nil {
		t.Error("a pass that ran and found nothing left no stamp — indistinguishable from one that never ran")
	}
}

// Another rep's review is never narratable, even with its id in hand.
func TestAnotherRepsWeekCannotBeNarrated(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)

	review, _, err := e.engine.AssembleFor(e.repCtx, weekClock)
	if err != nil {
		t.Fatal(err)
	}
	rep2 := e.As(e.Rep2, []ids.UUID{e.Team1}, testworkspace.AdminPerms)
	if err := e.engine.Narrate(rep2, review.ID, "not yours to say", weekClock); err == nil {
		t.Error("rep2 wrote a sentence onto rep1's week")
	}
	// And rep1's week is untouched.
	after, err := e.engine.LatestReview(e.repCtx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if after.Narrative != "" || after.NarratedAt != nil {
		t.Errorf("the refused write still landed: %+v", after)
	}
}

// The writer refuses prose the column cannot hold, in characters rather than
// bytes — a caller that reaches Narrate without going through the parser would
// otherwise learn the ceiling from a driver error at 06:00 on a Monday.
func TestTheWriterRefusesProseTheColumnCannotHold(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)

	review, _, err := e.engine.AssembleFor(e.repCtx, weekClock)
	if err != nil {
		t.Fatal(err)
	}
	// Umlauts: at the ceiling in characters, well over it in bytes. A
	// byte-counted check would refuse this, and the column would not.
	atCeiling := strings.Repeat("ü", narrative.MaxNarrativeRunes)
	if err := e.engine.Narrate(e.repCtx, review.ID, atCeiling, weekClock); err != nil {
		t.Errorf("the writer refused %d characters the column holds: %v",
			narrative.MaxNarrativeRunes, err)
	}
	if err := e.engine.Narrate(e.repCtx, review.ID, atCeiling+"ü", weekClock); err == nil {
		t.Error("the writer accepted prose past the column's ceiling")
	}
}

// A meeting is the HOST's, whoever filed it.
//
// Read by captured_by alone, a meeting a colleague minuted or a calendar
// connector imported counted for whoever recorded it rather than the rep who
// sat in it — so the same meeting moved between reps' weeks depending on how it
// reached the CRM, and a rep whose calendar syncs automatically showed none.
func TestTheWeekCountsMeetingsByHostRatherThanByWhoFiledThem(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)
	owner := testworkspace.OwnerConn(t)
	inWeek := weekClock.AddDate(0, 0, -3)

	// Hosted by Rep1, filed by somebody else: the connector-import shape.
	testworkspace.SeedIDRow(t, owner, `
		INSERT INTO activity (id, kind, subject, occurred_at, meeting_status,
		                      host_user_id, source, captured_by)
		VALUES ($1, 'meeting', 'Imported', $2, 'held', $3, 'manual', 'human:' || $4::text)`,
		inWeek, e.Rep1, e.Rep3)
	// Hosted by a colleague. Without it the fixture reads 1 either way, and the
	// assertion could not tell host attribution from capturer attribution.
	testworkspace.SeedIDRow(t, owner, `
		INSERT INTO activity (id, kind, subject, occurred_at, meeting_status,
		                      host_user_id, source, captured_by)
		VALUES ($1, 'meeting', 'Not mine', $2, 'held', $3, 'manual', 'human:' || $4::text)`,
		inWeek, e.Rep2, e.Rep3)

	review, _, err := e.engine.AssembleFor(e.repCtx, weekClock)
	if err != nil {
		t.Fatal(err)
	}
	if review.Counts.MeetingsHeld != 1 {
		t.Errorf("counted %d meetings held for a rep who hosted one of the two, want 1",
			review.Counts.MeetingsHeld)
	}
	// The other side of the same question, in the same test: the contact who
	// FILED both meetings hosted neither, and must be credited with none. A
	// broken NULL-guard in the fallback would show up here and nowhere else.
	filer := e.As(e.Rep3, []ids.UUID{e.Team1}, testworkspace.AdminPerms)
	theirs, _, err := e.engine.AssembleFor(filer, weekClock)
	if err != nil {
		t.Fatal(err)
	}
	if theirs.Counts.MeetingsHeld != 0 {
		t.Errorf("the rep who only recorded the meetings was credited with %d of them",
			theirs.Counts.MeetingsHeld)
	}
}

// A task raised after the week closed is not what the meeting produced.
//
// "Left a next step" joins a task to a meeting through a shared record, and the
// join had a lower bound only — so a task created weeks later on the same
// account credited a meeting that had nothing to do with it, and a review of a
// closed week changed its answer every time somebody added a task.
func TestAMeetingsNextStepMustBeRaisedInsideTheWeek(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)
	owner := testworkspace.OwnerConn(t)
	inWeek := weekClock.AddDate(0, 0, -3)

	meeting := testworkspace.SeedIDRow(t, owner, `
		INSERT INTO activity (id, kind, subject, occurred_at, meeting_status,
		                      host_user_id, source, captured_by)
		VALUES ($1, 'meeting', 'The meeting', $2, 'held', $3, 'manual', 'human:x')`,
		inWeek, e.Rep1)
	// A meeting is with a CONTACT — the schema refuses a company link, and says
	// the company sees it through them — so the shared record the join runs
	// over is the attendee.
	contact := testworkspace.SeedIDRow(t, owner,
		`INSERT INTO contact (id, full_name, source, captured_by)
		 VALUES ($1, 'The attendee', 'manual', 'human:x')`)
	linkToContact(t, owner, meeting, contact)

	// Raised AFTER the week closed, on the same account. Real work, and not
	// this meeting's outcome.
	late := testworkspace.SeedIDRow(t, owner, `
		INSERT INTO activity (id, kind, subject, occurred_at, created_at,
		                      assignee_id, source, captured_by)
		VALUES ($1, 'task', 'Weeks later', $2, $2, $3, 'manual', 'human:x')`,
		weekClock.AddDate(0, 0, 14), e.Rep1)
	linkToContact(t, owner, late, contact)

	review, _, err := e.engine.AssembleFor(e.repCtx, weekClock)
	if err != nil {
		t.Fatal(err)
	}
	if review.Counts.MeetingsWithNextStep != 0 {
		t.Errorf("a task raised after the week closed credited the meeting with a next step (%d)",
			review.Counts.MeetingsWithNextStep)
	}
}

// A day meeting began with its date, though it is stored at that date's noon.
// So a task raised from it that morning is its next step.
func TestADayMeetingsNextStepMayBeRaisedTheMorningOfItsDate(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)
	owner := testworkspace.OwnerConn(t)
	year, month, day := weekClock.AddDate(0, 0, -3).UTC().Date()
	noon := time.Date(year, month, day, 12, 0, 0, 0, time.UTC)

	meeting := testworkspace.SeedIDRow(t, owner, `
		INSERT INTO activity (id, kind, subject, occurred_at, occurred_precision, meeting_status,
		                      host_user_id, source, captured_by)
		VALUES ($1, 'meeting', 'The day meeting', $2, 'day', 'held', $3, 'manual', 'human:x')`,
		noon, e.Rep1)
	testworkspace.SeedIDRow(t, owner, `
		INSERT INTO activity (id, kind, subject, occurred_at, created_at, source_activity_id,
		                      assignee_id, source, captured_by)
		VALUES ($1, 'task', 'Send the proposal', $2, $2, $3, $4, 'manual', 'human:x')`,
		noon.Add(-3*time.Hour), meeting, e.Rep1)

	review, _, err := e.engine.AssembleFor(e.repCtx, weekClock)
	if err != nil {
		t.Fatal(err)
	}
	if review.Counts.MeetingsHeld != 1 || review.Counts.MeetingsWithNextStep != 1 {
		t.Errorf("held %d with a next step %d, want 1 and 1: the task came on the meeting's date",
			review.Counts.MeetingsHeld, review.Counts.MeetingsWithNextStep)
	}
}

// linkToContact files one activity under a contact, which is how a meeting and
// the task that follows it are related — there is no meeting_id on a task.
func linkToContact(t *testing.T, owner *pgx.Conn, activity, contact ids.UUID) {
	t.Helper()
	if _, err := owner.Exec(context.Background(), `
		INSERT INTO activity_link (activity_id, entity_type, contact_id)
		VALUES ($1, 'contact', $2)`, activity, contact); err != nil {
		t.Fatalf("linking the activity to its contact: %v", err)
	}
}
