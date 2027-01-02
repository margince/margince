// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The open decision on a deal no rule will settle, driven by the nightly pass.

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/assurancetools"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// setupUndecided is the silent-deal fixture with the owner's close switched
// off, so the deal silent for 196 days waits for its owner.
func setupUndecided(t *testing.T) *closeLostEnv {
	t.Helper()
	c := setupCloseLost(t)
	integration.TurnKindOff(c.owner(t), t, approvals.NewService(InstallationDB(c.Pool)), deals.DealCloseLostKind)
	return c
}

// decision is the deal's one decision as "status reason weighted", or "none".
func (c *closeLostEnv) decision(t *testing.T, deal ids.UUID) string {
	t.Helper()
	return c.WsScalar(t, `SELECT coalesce(max(status || ' ' || (observed ->> 'reason') || ' ' || coalesce(affected_minor::text, '-')), 'none')
		FROM assurance_exception WHERE type = 'deal_undecided' AND subject_id = $1`, deal)
}

// answer gives the deal's open decision one answer.
func (c *closeLostEnv) answer(t *testing.T, deal ids.UUID, in assurance.Resolution) {
	t.Helper()
	id := ids.MustParse(c.WsScalar(t,
		`SELECT id::text FROM assurance_exception WHERE type = 'deal_undecided' AND subject_id = $1`, deal))
	if err := assurance.NewStore(c.DB()).WithRetireTask(retireDecisionTask(c.Activities)).Resolve(c.Admin(), id, in, c.now); err != nil {
		t.Fatalf("answering the decision: %v", err)
	}
}

// decisionTasks counts the tasks the decision was ever filed on.
func (c *closeLostEnv) decisionTasks(t *testing.T, deal ids.UUID) int {
	t.Helper()
	return c.WsCount(t, `SELECT count(DISTINCT i.task_activity_id) FROM assurance_task_item i
		JOIN assurance_exception e ON e.id = i.exception_id
		WHERE e.type = 'deal_undecided' AND e.subject_id = $1`, deal)
}

// liveTasks counts the decision's tasks still on somebody's list.
func (c *closeLostEnv) liveTasks(t *testing.T, deal ids.UUID) int {
	t.Helper()
	return c.WsCount(t, `SELECT count(DISTINCT a.id) FROM assurance_task_item i
		JOIN assurance_exception e ON e.id = i.exception_id
		JOIN activity a ON a.id = i.task_activity_id AND a.archived_at IS NULL AND NOT a.is_done
		WHERE e.type = 'deal_undecided' AND e.subject_id = $1`, deal)
}

func (c *closeLostEnv) finishTasks(t *testing.T) {
	t.Helper()
	c.WsExec(t, `UPDATE activity SET is_done = true, done_at = now()
		WHERE kind = 'task' AND id IN (SELECT task_activity_id FROM assurance_task_item)`)
}

const silentOff = "open silent_close_off 475000"

func TestSeveralNightsHoldOneDecisionAndOneTask(t *testing.T) {
	t.Parallel()
	c := setupUndecided(t)
	for range 3 {
		c.check(t)
	}
	c.finishTasks(t)
	c.check(t)

	if got := c.decision(t, c.silent); got != silentOff {
		t.Fatalf("decision = %q, want %q", got, silentOff)
	}
	if n := c.WsCount(t, `SELECT count(*) FROM assurance_exception WHERE type = 'deal_undecided'`); n != 1 {
		t.Errorf("decisions = %d, want 1: the answered deal raises none", n)
	}
	if got := c.decisionTasks(t, c.silent); got != 1 {
		t.Errorf("tasks = %d, want 1 over four nights, a finished one included", got)
	}
}

func TestIncompleteMailCoverageRaisesAndClosesNothing(t *testing.T) {
	t.Parallel()
	c := setupUndecided(t)
	c.WsExec(t, `UPDATE capture_connection SET status = 'reauth_required'`)
	c.check(t)
	if got := c.decision(t, c.silent); got != "none" {
		t.Fatalf("decision = %q over an unread mailbox, want none", got)
	}

	c.WsExec(t, `UPDATE capture_connection SET status = 'connected'`)
	c.check(t)
	c.WsExec(t, `UPDATE capture_connection SET status = 'reauth_required'`)
	c.check(t)
	if got := c.decision(t, c.silent); got != silentOff {
		t.Errorf("decision = %q after the mailbox broke, want it kept as %q", got, silentOff)
	}
}

func TestAnAcceptedMeetingClearsTheDecision(t *testing.T) {
	t.Parallel()
	c := setupUndecided(t)
	c.check(t)

	subject, at := "Workshop", c.now.AddDate(0, 0, 7)
	meeting, _, err := c.Activities.LogActivity(c.Admin(), activities.LogActivityInput{
		Kind: "meeting", Subject: &subject, OccurredAt: &at, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: c.silent}, {EntityType: "contact", EntityID: c.buyer}},
	})
	if err != nil {
		t.Fatal(err)
	}
	c.WsExec(t, `UPDATE activity_participant SET response = 'accepted' WHERE activity_id = $1 AND contact_id = $2`,
		ids.UUID(meeting.Id), c.buyer)
	c.check(t)

	if got := c.WsScalar(t, `SELECT status FROM assurance_exception WHERE type = 'deal_undecided'`); got != assurance.ExceptionConditionCleared {
		t.Errorf("status = %q, want cleared: the buyer accepted a meeting", got)
	}
}

func TestAReplyWeOweRaisesNoDecision(t *testing.T) {
	t.Parallel()
	c := setupUndecided(t)
	c.asksUs(t, c.silent, c.Rep1, c.now.AddDate(0, 0, -3), false)
	c.check(t)
	if got := c.decision(t, c.silent); got != "none" {
		t.Errorf("decision = %q, want none while a reply is owed", got)
	}
}

// A competitor still being evaluated, shown by recent buyer contact, and a low
// win chance alone raise nothing.
func TestADealStillUnderEvaluationRaisesNothing(t *testing.T) {
	t.Parallel()
	c := setupUndecided(t)
	if _, err := c.Deals.UpdateDeal(c.Admin(), ids.From[ids.DealKind](c.supported), deals.UpdateDealInput{WinProbability: new(5)}); err != nil {
		t.Fatal(err)
	}
	c.customerMails(t, c.supported, c.now.AddDate(0, 0, -2))
	c.check(t)
	if got := c.decision(t, c.supported); got != "none" {
		t.Errorf("decision = %q, want none", got)
	}
}

func TestANewReplyAfterADeferralClearsTheDecision(t *testing.T) {
	t.Parallel()
	c := setupUndecided(t)
	c.check(t)
	until := c.now.AddDate(0, 0, 30)
	c.answer(t, c.silent, assurance.Resolution{Outcome: assurance.OutcomeRemindLater, RemindAt: &until})
	c.check(t)
	if got := c.decision(t, c.silent); got != silentOff {
		t.Fatalf("decision = %q under a deferral, want it still open", got)
	}

	c.customerWrites(t, c.silent, c.now.AddDate(0, 0, -1))
	c.check(t)
	if got := c.WsScalar(t, `SELECT status FROM assurance_exception WHERE type = 'deal_undecided'`); got != assurance.ExceptionConditionCleared {
		t.Errorf("status = %q, want cleared by the reply", got)
	}
}

func TestADeferralRetiresTheTaskAndTheReviewDateFilesAFreshOne(t *testing.T) {
	t.Parallel()
	c := setupUndecided(t)
	c.check(t)
	until := c.now.AddDate(0, 0, 30)
	c.answer(t, c.silent, assurance.Resolution{Outcome: assurance.OutcomeRemindLater, RemindAt: &until})
	if got := c.liveTasks(t, c.silent); got != 0 {
		t.Fatalf("live tasks = %d right after the deferral, want 0", got)
	}
	c.check(t)
	if got := c.liveTasks(t, c.silent); got != 0 {
		t.Fatalf("live tasks = %d before the date, want 0", got)
	}

	c.WsExec(t, `UPDATE assurance_resolution SET remind_at = clock_timestamp()`)
	c.check(t)
	c.check(t)
	if live, all := c.liveTasks(t, c.silent), c.decisionTasks(t, c.silent); live != 1 || all != 2 {
		t.Errorf("tasks = %d live of %d after the date passed, want one fresh reminder", live, all)
	}
}

func TestAnArchivedDecisionTaskIsReplaced(t *testing.T) {
	t.Parallel()
	c := setupUndecided(t)
	c.check(t)
	task := ids.MustParse(c.WsScalar(t, `SELECT i.task_activity_id::text FROM assurance_task_item i
		JOIN assurance_exception e ON e.id = i.exception_id WHERE e.type = 'deal_undecided'`))
	if _, err := c.Activities.ArchiveActivity(c.Admin(), ids.From[ids.ActivityKind](task), nil); err != nil {
		t.Fatal(err)
	}
	c.check(t)
	c.check(t)
	if got := c.liveTasks(t, c.silent); got != 1 {
		t.Errorf("live tasks = %d, want one in place of the archived one", got)
	}
}

// A deal with no close date is in no forecast, so its decision shows no value.
func TestADealNoForecastCountsShowsNoValue(t *testing.T) {
	t.Parallel()
	c := setupUndecided(t)
	c.WsExec(t, `UPDATE deal SET expected_close_date = NULL WHERE id = $1`, c.silent)
	c.check(t)
	if got, want := c.decision(t, c.silent), "open silent_close_off -"; got != want {
		t.Errorf("decision = %q, want %q", got, want)
	}
}

// The agent tool and the team weekly carry the owner and the review date too.
func TestEveryReaderOfADecisionGetsItsReviewDate(t *testing.T) {
	t.Parallel()
	c := setupUndecided(t)
	c.check(t)
	until := c.now.AddDate(0, 0, 30)
	c.answer(t, c.silent, assurance.Resolution{Outcome: assurance.OutcomeRemindLater, RemindAt: &until})

	store := assurance.NewStore(c.DB())
	raw, err := assurancetools.InputChecksReader(store, AssuranceExceptionsIn)(c.Admin(), agents.InputChecksArgs{})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"owner_id":"` + c.Rep1.String(), `"review_at":"`} {
		if !strings.Contains(string(raw), field) {
			t.Errorf("the tool's answer lacks %s", field)
		}
	}

	err = database.WithTx(c.Admin(), c.Pool, func(tx pgx.Tx) error {
		found, err := WeeklyAttention{}.TeamExceptions(c.Admin(), tx, ids.NewV7(), []ids.UUID{c.Rep1}, 20)
		for _, check := range found {
			if check.Type == assurance.TypeDealUndecided && (check.ReviewAt == nil || check.OwnerId == nil) {
				t.Errorf("the weekly's decision = review %v, owner %v", check.ReviewAt, check.OwnerId)
			}
		}
		if len(found) == 0 {
			t.Error("the weekly listed no finding")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestKeepingADealOpenHoldsUntilTheAnswerRunsOut(t *testing.T) {
	t.Parallel()
	c := setupUndecided(t)
	c.check(t)
	c.answer(t, c.silent, assurance.Resolution{Outcome: assurance.OutcomeValueCorrect, Reason: "budget comes in spring"})
	c.check(t)
	if got := c.decision(t, c.silent); got != "resolved silent_close_off 475000" {
		t.Fatalf("decision = %q, want the answer to hold", got)
	}
	if got := c.status(t, c.silent); got != string(deals.DealOpen) {
		t.Errorf("deal = %q, want open", got)
	}

	c.WsExec(t, `UPDATE assurance_resolution SET created_at = now() - interval '91 days', expires_at = now() - interval '1 day'`)
	c.check(t)
	if got := c.decision(t, c.silent); got != silentOff {
		t.Errorf("decision = %q after the answer ran out, want %q", got, silentOff)
	}
}

func TestClosingAnUndecidedDealAsLostEndsTheDecision(t *testing.T) {
	t.Parallel()
	c := setupUndecided(t)
	c.check(t)
	lost := ids.From[ids.StageKind](ids.MustParse(c.WsScalar(t, `SELECT s.id::text FROM stage s JOIN deal d ON d.pipeline_id = s.pipeline_id
		WHERE d.id = $1 AND s.semantic = 'lost' LIMIT 1`, c.silent)))
	reason := "no budget"
	if _, err := c.Deals.AdvanceDeal(c.Admin(), ids.From[ids.DealKind](c.silent),
		deals.AdvanceDealInput{ToStageID: lost, LostReason: &reason}); err != nil {
		t.Fatal(err)
	}
	c.check(t)
	if got := c.WsScalar(t, `SELECT status FROM assurance_exception WHERE type = 'deal_undecided'`); got != assurance.ExceptionSubjectDeparted {
		t.Errorf("status = %q, want departed", got)
	}
}

func TestReturningAColdDealAndUndoingIt(t *testing.T) {
	t.Parallel()
	c := setupUndecided(t)
	pipeline := ids.From[ids.PipelineKind](ids.MustParse(c.WsScalar(t, `SELECT pipeline_id::text FROM deal WHERE id = $1`, c.silent)))
	stage := func(offset int) ids.StageID {
		return ids.From[ids.StageKind](ids.MustParse(c.WsScalar(t, `SELECT id::text FROM stage
			WHERE pipeline_id = $1 AND semantic = 'open' AND archived_at IS NULL ORDER BY position OFFSET $2 LIMIT 1`, pipeline, offset)))
	}
	first, second := stage(0), stage(1)
	owner, amount, currency := ids.From[ids.UserKind](c.Rep1), int64(200_000), "EUR"
	created, err := c.Deals.CreateDeal(c.Admin(), deals.CreateDealInput{
		Source: "manual", Name: "Cold outreach", PipelineID: pipeline, StageID: second, OwnerID: &owner,
		AmountMinor: &amount, Currency: &currency, ExpectedClose: &c.closeDate,
	})
	if err != nil {
		t.Fatal(err)
	}
	cold := ids.UUID(created.Id)
	c.WsExec(t, `UPDATE deal SET created_at = $2 WHERE id = $1`, cold, c.now.AddDate(0, 0, -90))
	c.check(t)
	before := c.decision(t, cold)
	if !strings.HasPrefix(before, "open cold_outreach ") || strings.HasSuffix(before, "-") {
		t.Fatalf("decision = %q, want an open cold_outreach with its weighted amount", before)
	}

	move := func(to ids.StageID) {
		if _, err := c.Deals.AdvanceDeal(c.Admin(), ids.From[ids.DealKind](cold), deals.AdvanceDealInput{ToStageID: to}); err != nil {
			t.Fatal(err)
		}
		c.check(t)
	}
	move(first)
	if got := c.WsScalar(t, `SELECT status FROM assurance_exception WHERE type = 'deal_undecided' AND subject_id = $1`, cold); got != assurance.ExceptionConditionCleared {
		t.Fatalf("status = %q after the return, want cleared", got)
	}
	move(second)
	if got := c.WsScalar(t, `SELECT status FROM assurance_exception WHERE type = 'deal_undecided' AND subject_id = $1`, cold); got != "open" {
		t.Errorf("status = %q after the Undo, want open again", got)
	}
	if n := c.WsCount(t, `SELECT count(*) FROM deal_stage_history WHERE deal_id = $1`, cold); n < 2 {
		t.Errorf("stage history rows = %d, want both moves kept", n)
	}
}
