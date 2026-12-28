// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func reviewFacts(due time.Time) (facts, ids.UUID) {
	id := ids.NewV7()
	return facts{
		deal: openDeal(), now: testNow, loc: time.UTC,
		timeline: []commonapi.Activity{act(commonapi.ActivityKindEmail, testNow.AddDate(0, 0, -12))},
		reviews:  []activities.OpenTask{{ID: id, Subject: "Review the deal", DueAt: &due, SourceSystem: provenance.NoActivityReminderSource}},
	}, id
}

func TestAReviewTheProductFiledIsOpenedNotDoubled(t *testing.T) {
	f, id := reviewFacts(testNow.AddDate(0, 0, 3))
	mv := decideMove(f)
	if mv.Action != ActionOpenTask || mv.Recommendation == nil || mv.Recommendation.Rule != string(ruleOpenReview) {
		t.Fatalf("a deal with a review is advised %+v, want to open it", mv)
	}
	if got, named := NamedActivity(mv); !named || got != id {
		t.Fatalf("the advice names %v, want the review %v", got, id)
	}
	if !strings.Contains(mv.Reason, "in 3 days") {
		t.Errorf("the advice does not say when the review is due: %q", mv.Reason)
	}
}

func TestAnEmailRequestReminderIsNotAReview(t *testing.T) {
	due := testNow.AddDate(0, 0, 1)
	reviews := reviewsOf([]activities.OpenTask{
		{ID: ids.NewV7(), Subject: "Answer the buyer", DueAt: &due, SourceSystem: provenance.EmailRequestSource},
		{ID: ids.NewV7(), Subject: "Review", DueAt: &due, SourceSystem: provenance.NoActivityReminderSource},
	})
	if len(reviews) != 1 || reviews[0].SourceSystem != provenance.NoActivityReminderSource {
		t.Fatalf("reviews = %+v, want only the product's own review", reviews)
	}
}

func TestAHeldMeetingIsNamedAsHeldWhenNoNextMeetingIsBooked(t *testing.T) {
	held := act(commonapi.ActivityKindMeeting, testNow.Add(-26*time.Hour))
	f := facts{
		deal: openDeal(), now: testNow, loc: time.UTC, lastHeld: &held, lastExchange: &held, contactChecked: true,
	}
	mv := decideMove(f)
	if strings.Contains(mv.Reason, "No meeting is recorded") || !strings.Contains(mv.Reason, "held yesterday") {
		t.Fatalf("the reason denies or omits the held meeting: %q", mv.Reason)
	}
}

func TestAcceptingAStaleCreateReturnsTheExistingTask(t *testing.T) {
	f, id := reviewFacts(testNow.AddDate(0, 0, 3))
	current, err := assessMove(f, decideMove(f))
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []moveRule{ruleNextStep, ruleMeetingRequest} {
		got, found := existingTaskFor(commonapi.RecommendationReceipt{Rule: string(rule)}, current)
		if !found || got != id {
			t.Errorf("a stale %s accept resolves to %v (%v), want the review %v", rule, got, found, id)
		}
	}
	if _, found := existingTaskFor(commonapi.RecommendationReceipt{Rule: string(ruleAcceptRequest)}, current); found {
		t.Error("a request acceptance must keep its own rules")
	}
}

func TestEvidenceKeepsTheReviewApartFromWhatTheBuyerAgreed(t *testing.T) {
	f, review := reviewFacts(testNow.AddDate(0, 0, 3))
	commitment, own := ids.NewV7(), ids.NewV7()
	f.openTasks = []activities.OpenTask{
		{ID: commitment, Subject: "Send the quote Friday", SourceSystem: provenance.CommitmentTaskSource},
		{ID: own, Subject: "Call back"},
	}
	held := act(commonapi.ActivityKindMeeting, testNow.Add(-26*time.Hour))
	held.CreatedAt = testNow
	f.lastHeld = &held
	out := adviceEvidenceOf(f, ids.UUID{})
	if out.Review == nil || out.Review.TaskId != openapi_types.UUID(review) || out.Review.Origin != dealsapi.DealAdviceTaskOriginMargince {
		t.Fatalf("review = %+v", out.Review)
	}
	if out.NextSteps == nil || len(*out.NextSteps) != 2 ||
		(*out.NextSteps)[0].Origin != dealsapi.DealAdviceTaskOriginBuyerAgreed ||
		(*out.NextSteps)[1].Origin != dealsapi.DealAdviceTaskOriginOwn {
		t.Fatalf("next steps = %+v", out.NextSteps)
	}
	if out.LastHeldMeeting == nil || out.LastHeldMeeting.FiledAt == nil || out.LastHeldMeeting.FiledAt.Equal(out.LastHeldMeeting.At) {
		t.Fatalf("held meeting = %+v, want both its time and its filing time", out.LastHeldMeeting)
	}
	if out.NextMeeting != nil {
		t.Fatalf("no meeting is booked: %+v", out.NextMeeting)
	}
}

func TestTheModelIsToldWhenMailCaptureIsPartial(t *testing.T) {
	f := facts{deal: openDeal(), now: testNow, loc: time.UTC, mailCoverage: &commonapi.MailCaptureCoverage{State: commonapi.MailCaptureCoverageStatePartial}}
	if in := project(f, decideMove(f)); in.MailScope != "partial" {
		t.Fatalf("mail scope = %q, want partial", in.MailScope)
	}
}
