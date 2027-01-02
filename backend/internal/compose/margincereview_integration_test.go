// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The deal card says why a deal stayed open or unchanged, and each answer
// follows its cause. These drive the real closer and the real nightly pass.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/dealverdict"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func (c *closeLostEnv) review(ctx context.Context, t *testing.T, deal ids.UUID) *dealsapi.DealMarginceReview {
	t.Helper()
	review, err := marginceReviewOf(ctx, c.Pool, deal, c.now)
	if err != nil {
		t.Fatal(err)
	}
	return review
}

func closingWhy(review *dealsapi.DealMarginceReview) string {
	if review == nil || review.Closing == nil {
		return ""
	}
	return string(review.Closing.Why)
}

// reader is a colleague who may read every deal and activity and change none.
func (c *closeLostEnv) reader() context.Context {
	return c.As(c.Rep2, []ids.UUID{c.Team1}, principal.Permissions{
		RoleKeys: []string{"manager"},
		Objects:  map[string]principal.ObjectGrant{"deal": {Read: true}, "activity": {Read: true}},
		RowScope: principal.RowScopeAll,
	})
}

// acceptedWorkshop is a meeting next week the buyer accepted, on deal.
func (c *closeLostEnv) acceptedWorkshop(t *testing.T, deal ids.UUID) ids.UUID {
	t.Helper()
	subject, at := "Rollout workshop", c.now.AddDate(0, 0, 7)
	meeting, _, err := c.Activities.LogActivity(c.Admin(), activities.LogActivityInput{
		Kind: "meeting", Subject: &subject, OccurredAt: &at, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}, {EntityType: "contact", EntityID: c.buyer}},
	})
	if err != nil {
		t.Fatal(err)
	}
	c.WsExec(t, `UPDATE activity_participant SET response = 'accepted' WHERE activity_id = $1 AND contact_id = $2`,
		ids.UUID(meeting.Id), c.buyer)
	return ids.UUID(meeting.Id)
}

func TestAnAcceptedMeetingIsNamedAndStopsHoldingOnceItIsNotAboutTheDeal(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	meeting := c.acceptedWorkshop(t, c.silent)

	owned := c.review(c.owner(t), t, c.silent)
	if closingWhy(owned) != string(closeMeetingAhead) || owned.Closing.Meeting == nil ||
		ids.UUID(owned.Closing.Meeting.Id) != meeting || !owned.Closing.Meeting.Answerable {
		t.Fatalf("owner's review = %+v, want the workshop named and answerable", owned.Closing)
	}
	if _, err := c.Activities.SetDealRelevance(c.owner(t), ids.From[ids.ActivityKind](meeting), c.silent, relstrength.DealUnrelated); err != nil {
		t.Fatal(err)
	}
	if got := closingWhy(c.review(c.owner(t), t, c.silent)); got != string(closeDue) {
		t.Fatalf("after the answer the deal reads %q, want %q", got, closeDue)
	}
}

func TestAReaderWhoMayNotSeeTheMeetingReadsOnlyThatOneIsPlanned(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	meeting := c.acceptedWorkshop(t, c.silent)

	seen := c.review(c.reader(), t, c.silent)
	if closingWhy(seen) != string(closeMeetingAhead) || seen.Closing.Meeting == nil || seen.Closing.Meeting.Answerable {
		t.Fatalf("a colleague who may read it sees %+v, want it named with no answer offered", seen.Closing)
	}
	c.WsExec(t, `UPDATE activity SET audience = 'participants' WHERE id = $1`, meeting)
	for name, ctx := range map[string]context.Context{"the colleague": c.reader(), "the owner": c.owner(t)} {
		hidden := c.review(ctx, t, c.silent)
		if closingWhy(hidden) != string(closeMeetingAhead) || hidden.Closing.Meeting != nil || hidden.Closing.NextOn != nil {
			t.Errorf("%s reads %+v, want only that a meeting is planned", name, hidden.Closing)
		}
	}
}

func TestAMissingMailboxIsNamedUntilItIsReadAgain(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	synced := func(age string) {
		c.WsExec(t, `UPDATE capture_sync_state SET last_success_at = now() - $2::interval
			WHERE connection_id IN (SELECT id FROM capture_connection WHERE user_id = $1)`, c.Rep1, age)
	}
	synced("5 days")
	if got := closingWhy(c.review(c.owner(t), t, c.silent)); got != string(closeMailUnread) {
		t.Fatalf("with the mailbox unread the deal reads %q, want %q", got, closeMailUnread)
	}
	if got := closingWhy(c.review(c.reader(), t, c.silent)); got != "" {
		t.Errorf("a colleague reads %q, want nothing of why", got)
	}
	synced("3 hours")
	if got := closingWhy(c.review(c.owner(t), t, c.silent)); got != string(closeDue) {
		t.Fatalf("with the mailbox read again the deal reads %q, want %q", got, closeDue)
	}
}

func TestASwitchedOffCloseIsNamedUntilItIsOnAgain(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	settings := approvals.NewService(InstallationDB(c.Pool))
	if _, err := settings.SetAutoApply(c.owner(t), deals.DealCloseLostKind, false); err != nil {
		t.Fatal(err)
	}
	if got := closingWhy(c.review(c.owner(t), t, c.silent)); got != string(closeSwitchedOff) {
		t.Fatalf("with the switch off the deal reads %q, want %q", got, closeSwitchedOff)
	}
	if closed := c.run(t); closed != 0 {
		t.Fatalf("closed %d deals with the switch off", closed)
	}
	if _, err := settings.SetAutoApply(c.owner(t), deals.DealCloseLostKind, true); err != nil {
		t.Fatal(err)
	}
	if got := closingWhy(c.review(c.owner(t), t, c.silent)); got != string(closeDue) {
		t.Fatalf("with the switch on the deal reads %q, want %q", got, closeDue)
	}
}

func TestAFormerOwnerReadsNoReasonAfterAReassignment(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	former := c.owner(t)
	c.WsExec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, c.silent, c.Rep2)
	if got := closingWhy(c.review(former, t, c.silent)); got != "" {
		t.Fatalf("the former owner reads %q, want nothing", got)
	}
}

// unplaced is a night whose words could not be placed: another open deal of the
// buyer is there and the words name neither.
func unplaced(t *testing.T) (*dealVerdictEnv, ids.UUID) {
	t.Helper()
	v := setupDealVerdict(t)
	v.pass.topics = &quoteTopic{own: dealTopicUnsure, rest: dealTopicUnsure, confidence: 0.95}
	other := v.openBeside(t, "Cafeteria repaint", false)
	v.run(t)
	return v, other
}

func (v *dealVerdictEnv) review(ctx context.Context, t *testing.T) *dealsapi.DealMarginceReview {
	t.Helper()
	review, err := marginceReviewOf(ctx, v.Pool, v.deal, v.now)
	if err != nil || review == nil {
		t.Fatalf("review = %+v, %v", review, err)
	}
	return review
}

func TestTheOwnerPlacesAnUnclearMessageAndTheNextCheckUsesIt(t *testing.T) {
	t.Parallel()
	v, other := unplaced(t)
	messages := v.review(v.owner(t), t).Messages
	if len(messages) != 1 || messages[0].Activity.Id.String() != v.note || messages[0].Shared ||
		!messages[0].Activity.Answerable || messages[0].Why != dealsapi.DealMarginceMessageWhyUnclearDeal {
		t.Fatalf("messages = %+v, want the note to answer", messages)
	}
	if got := v.review(v.colleague(), t).Messages; len(got) != 0 {
		t.Errorf("a colleague is asked about %+v, want nothing", got)
	}

	v.placeHere(t)
	if got := v.review(v.owner(t), t).Messages; len(got) != 0 {
		t.Fatalf("messages after the answer = %+v, want none", got)
	}
	v.now = v.now.Add(time.Hour)
	v.run(t)
	if got := v.field(t, "amount_minor"); got != "4500000" {
		t.Fatalf("amount = %s, want the placed price", got)
	}
	if n := v.WsCount(t, `SELECT count(*) FROM deal WHERE id = $1 AND amount_minor IS NULL`, other); n != 1 {
		t.Error("the price reached the other deal too")
	}
}

func TestAMessageTheOwnerMayNoLongerReadIsNotShown(t *testing.T) {
	t.Parallel()
	v, _ := unplaced(t)
	v.WsExec(t, `UPDATE activity SET audience = 'participants' WHERE id = $1`, v.note)
	if got := v.review(v.owner(t), t).Messages; len(got) != 0 {
		t.Fatalf("messages = %+v, want none the owner may not read", got)
	}
}

func TestANewOwnerIsNotAskedAboutTheEarlierOwnersVerdict(t *testing.T) {
	t.Parallel()
	v, _ := unplaced(t)
	v.GrantRole(t, v.Rep2, "rep")
	v.WsExec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, v.deal, v.Rep2)
	next, err := dealOwnerAuthority{db: InstallationDB(v.Pool), users: identity.NewService(v.Pool)}.asOwner(v.Admin(), v.Rep2)
	if err != nil {
		t.Fatal(err)
	}
	if got := v.review(next, t).Messages; len(got) != 0 {
		t.Fatalf("messages = %+v, want none prepared for the earlier owner", got)
	}
}

func TestADealNobodyCheckedSaysSo(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	review := v.review(v.owner(t), t)
	if review.CheckedAt != nil || review.Missed != nil {
		t.Fatalf("review = %+v, want no check at all", review)
	}
}

func TestAMissedCheckStandsBesideTheLastGoodOne(t *testing.T) {
	t.Parallel()
	for result, err := range map[string]error{missedFailed: errors.New("the model is away"), missedNotRun: ai.ErrBudgetDeferred} {
		t.Run(result, func(t *testing.T) {
			t.Parallel()
			v, _ := unplaced(t)
			good := v.review(v.owner(t), t)
			if good.CheckedAt == nil || good.Missed != nil {
				t.Fatalf("after a good night = %+v", good)
			}
			working := v.pass.brain
			v.pass.brain = completerFunc(func(context.Context, model.Request) (model.Response, error) {
				return model.Response{}, err
			})
			v.now = v.now.Add(time.Hour)
			v.logBuyerMessage(t, "Where do we send the paperwork?")
			v.run(t)
			missed := v.review(v.owner(t), t)
			if missed.Missed == nil || string(missed.Missed.Result) != result ||
				missed.CheckedAt == nil || !missed.CheckedAt.Equal(*good.CheckedAt) || len(missed.Messages) != 1 {
				t.Fatalf("after a %s night = %+v, want the note beside the good check", result, missed)
			}

			v.pass.brain = working
			v.now = v.now.Add(time.Hour)
			v.run(t)
			if again := v.review(v.owner(t), t); again.Missed != nil {
				t.Fatalf("after the next good night = %+v, want the note cleared", again)
			}
		})
	}
}

// A slow pass that gives up must not mark a verdict stored after it.
func TestAnOlderFailureDoesNotMarkANewerVerdict(t *testing.T) {
	t.Parallel()
	v, _ := unplaced(t)
	stale := missedCheck{At: v.now.Add(-time.Hour), Result: missedFailed}
	if err := v.pass.recordMissed(principal.SystemActing(v.Admin(), closeDateSweepActor), v.deal, stale); err != nil {
		t.Fatal(err)
	}
	if review := v.review(v.owner(t), t); review.Missed != nil {
		t.Fatalf("review = %+v, want no missed check", review)
	}
}

func TestAStageThatAsksForNothingSaysWhyItDidNotMove(t *testing.T) {
	t.Parallel()
	v := setupStageMove(t)
	v.WsExec(t, `UPDATE stage_exit_criterion SET archived_at = now() WHERE stage_id = $1`, v.stage)
	v.move.criterion = ""
	v.run(t)
	check, err := latestCheck(v.owner(t), InstallationDB(v.Pool), v.deal)
	if err != nil || check == nil || len(check.Outcomes) != 1 ||
		check.Outcomes[0].Why != dealsapi.DealMarginceCheckOutcomeWhyStageRules {
		t.Fatalf("check = %+v, %v; want the stage held by the stage rules", check, err)
	}
	if got := closingWhy(v.review(v.owner(t), t)); got == "" {
		t.Error("the card names no closing outcome beside it")
	}
}

func TestAnOwnerWhoMayNotEditReadsThatMarginceCannotClose(t *testing.T) {
	t.Parallel()
	c := setupCloseLost(t)
	readOnly := c.As(c.Rep1, []ids.UUID{c.Team1}, principal.Permissions{
		Objects:  map[string]principal.ObjectGrant{"deal": {Read: true}, "activity": {Read: true}},
		RowScope: principal.RowScopeAll,
	})
	if got := closingWhy(c.review(readOnly, t, c.silent)); got != string(closeOwnerCannotEdit) {
		t.Fatalf("a read-only owner reads %q, want %q", got, closeOwnerCannotEdit)
	}
}

// Confirming a message places the message. A passage in it that names other
// work still changes nothing here.
func TestAConfirmedMessageStillKeepsOtherWorksPriceOut(t *testing.T) {
	t.Parallel()
	v, _ := unplaced(t)
	v.placeHere(t)
	v.pass.topics = &quoteTopic{own: dealTopicNotAbout, rest: dealTopicAbout, confidence: 0.95}
	v.now = v.now.Add(time.Hour)
	v.run(t)
	if got := v.outcomes(t); got != everyOutcome(dealverdict.DroppedOtherDeal) {
		t.Fatalf("outcomes = %s, want every change dropped as other work", got)
	}
}

func TestAnOlderMissDoesNotReplaceANewerOne(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	ctx := principal.SystemActing(v.Admin(), closeDateSweepActor)
	for _, missed := range []missedCheck{{At: v.now, Result: missedFailed}, {At: v.now.Add(-time.Hour), Result: missedNotRun}} {
		if err := v.pass.recordMissed(ctx, v.deal, missed); err != nil {
			t.Fatal(err)
		}
	}
	if got := v.review(v.owner(t), t).Missed; got == nil || string(got.Result) != missedFailed {
		t.Fatalf("missed = %+v, want the newer failure", got)
	}
}
