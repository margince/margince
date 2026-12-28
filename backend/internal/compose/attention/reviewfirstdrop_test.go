// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"testing"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The Daily front leads with review.first. Without it, it says "No priorities
// right now" above the act and check items it still lists under Up next.
func requireLeadingFirst(t *testing.T, review *briefapi.HomeReview) {
	t.Helper()
	for _, d := range review.Decisions {
		if (d.Action == briefapi.HomeDecisionActionAct || d.Action == briefapi.HomeDecisionActionCheck) && review.First == nil {
			t.Fatalf("review.first is gone while %s is still %s: %+v", d.Obligation, d.Action, review)
		}
	}
}

func TestALeadFirstThatGetsAReplyKeepsAFirstForTheNextAction(t *testing.T) {
	t.Parallel()
	day := leadDay()
	reviewedAt := day.asOf.Add(-time.Hour)
	replyAt := day.asOf.Add(-time.Minute)
	replied := contacts.HomeLead{
		ID: ids.NewV7(), Name: "Replied", HasEmail: true, OwnerID: new(ids.NewV7()), Status: "engaged",
		OwesReply: true, LastInboundAt: &replyAt, LastCaptureAt: &replyAt, CreatedAt: day.asOf.Add(-72 * time.Hour),
	}
	next := dueAttempt("Next", -5, 3)
	first := "lead:" + replied.ID.String()
	day.review = &briefapi.HomeReview{
		AsOf: &reviewedAt, Coverage: briefapi.HomeReviewCoverageComplete, First: &first,
		Decisions: []briefapi.HomeDecision{
			{Obligation: first, Action: briefapi.HomeDecisionActionAct, Why: "Send Replied the quote."},
			{Obligation: "lead:" + next.ID.String(), Action: briefapi.HomeDecisionActionAct, Why: "Call Next back."},
		},
	}

	section := homeLeadSection([]contacts.HomeLead{replied, next}, day)

	if len(section.Rows) != 2 {
		t.Fatalf("both leads owe work today, got rows %v", names(section.Rows))
	}
	requireLeadingFirst(t, day.review)
}

func TestASentFirstThatGetsAReplyKeepsAFirstForTheNextAction(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 9, 6, 9, 0, 0, 0, time.UTC)
	answered, waiting := ids.NewV7(), ids.NewV7()
	contact := ids.NewV7()
	reader := &countingAwaiting{rows: []AwaitedReply{
		{ActivityID: waiting, ContactID: contact, SentAt: at.Add(-48 * time.Hour), EmailSummary: &commonapi.EmailSummary{}},
	}}
	s := Service{
		awaiting:  reader,
		names:     &stubNames{labels: map[ids.UUID]string{contact: "Ari"}},
		employers: employersSaying{asked: new([]ids.UUID), known: map[ids.UUID]commonapi.ContactEmployer{}},
	}
	first := "sent:" + answered.String()
	review := briefapi.HomeReview{
		Coverage: briefapi.HomeReviewCoverageComplete, First: &first,
		Decisions: []briefapi.HomeDecision{
			{Obligation: first, Action: briefapi.HomeDecisionActionAct, Why: "Chase the signed offer."},
			{Obligation: "sent:" + waiting.String(), Action: briefapi.HomeDecisionActionAct, Why: "Follow up with Ari."},
		},
	}
	day := briefapi.Worklist{}

	s.addReviewedOffers(t.Context(), &day, &review, at, time.UTC)

	if len(day.Queue) != 1 || day.Queue[0].Id != waiting.String() {
		t.Fatalf("the unanswered offer is the only reviewed follow-up, got %+v", day.Queue)
	}
	requireLeadingFirst(t, &review)
}

func TestLeadOrderKeepsOtherWorkInItsReviewedSlot(t *testing.T) {
	t.Parallel()
	for _, reviewed := range []bool{false, true} {
		rows := []ranked{
			{item: briefapi.WorklistItem{Id: "a", Level: levelWaiting}, leadPosition: 2},
			{item: briefapi.WorklistItem{Id: "b", Level: levelWaiting}},
			{item: briefapi.WorklistItem{Id: "c", Level: levelWaiting}, leadPosition: 1},
		}
		if reviewed {
			rows[0].reviewRank, rows[1].reviewRank = 3, 2
		}
		sortByRank(rows)
		if rows[0].item.Id != "c" || rows[1].item.Id != "b" || rows[2].item.Id != "a" {
			t.Fatalf("reviewed %t: %s %s %s", reviewed, rows[0].item.Id, rows[1].item.Id, rows[2].item.Id)
		}
	}
}

func TestAPromiseKeepsItsOwnIdentityAndUsesItsDealRankUntilReviewed(t *testing.T) {
	promise := briefapi.WorklistItem{
		Id: "promise", Source: briefapi.WorklistItemSourceConversationClaim,
		Subject: &commonapi.AttentionSubject{Type: subjectDeal},
	}
	ranks := reviewRanks{"deal:" + promise.Subject.Id.String(): 2}
	if workObligation(promise) != "activity:promise" || ranks.work(promise) != 2 {
		t.Fatal("the promise must remain a separate step at its deal's rank")
	}
	ranks["activity:promise"] = 1
	if ranks.work(promise) != 1 {
		t.Fatal("the promise's own decision must take precedence")
	}
	promise.Source = sourceTask
	promise.Id = "unrelated"
	if ranks.work(promise) != 0 {
		t.Fatal("an unrelated task must not inherit its deal's rank")
	}
}
