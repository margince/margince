// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"slices"
	"testing"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAFollowUpRowSaysWhoWroteLastAndHowLongAgo(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 9, 6, 9, 0, 0, 0, time.UTC)
	sent := ids.NewV7()
	row := classifyAwaiting(AwaitedReply{
		ActivityID: sent, Subject: "the proposal we discussed", SentAt: at.Add(-3 * 24 * time.Hour),
		ContactID: ids.NewV7(), EmailSummary: &commonapi.EmailSummary{},
	}, at, time.UTC).item

	if row.SourceRecord == nil || row.SourceRecord.Type != "activity" || ids.UUID(row.SourceRecord.Id) != sent {
		t.Fatalf("message source = %+v", row.SourceRecord)
	}
	if row.Source != sourceAwaitingReply || row.Category != "tasks" {
		t.Fatalf("row filed as %s/%s, want %s/tasks", row.Source, row.Category, sourceAwaitingReply)
	}
	if len(row.Because) != 2 || row.Because[0].Kind != "you_wrote_last" || row.Because[1].Kind != "no_reply_days" {
		t.Fatalf("because = %+v, want you_wrote_last then no_reply_days", row.Because)
	}
	if row.Move == nil || row.Move.Action != commonapi.WorklistMoveActionDraftReply ||
		row.Move.ActivityId == nil || ids.UUID(*row.Move.ActivityId) != sent {
		t.Fatalf("move = %+v, want a follow-up drafted from the sent message", row.Move)
	}
	if !slices.Contains(row.Actions, briefapi.WorklistItemActionsReply) {
		t.Fatalf("actions = %v, want reply on a message the reader may read", row.Actions)
	}
}

// The composer drafts from the message. A row whose message the reader may not
// read offers no reply. Neither does a row that names no record to file under.
func TestAFollowUpOffersReplyOnlyWhenTheComposerCanDraftIt(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 9, 6, 9, 0, 0, 0, time.UTC)
	for name, awaited := range map[string]AwaitedReply{
		"no summary": {ActivityID: ids.NewV7(), SentAt: at, ContactID: ids.NewV7()},
		"no record":  {ActivityID: ids.NewV7(), SentAt: at, EmailSummary: &commonapi.EmailSummary{}},
	} {
		row := classifyAwaiting(awaited, at, time.UTC).item
		if slices.Contains(row.Actions, briefapi.WorklistItemActionsReply) {
			t.Errorf("%s: actions = %v, want no reply", name, row.Actions)
		}
	}
}

// The rows are the reader's own sends. A manager reading a colleague's queue
// or the unassigned one must not see them there. The team and all views
// include the reader's own day and keep them.
func TestFollowUpsAreReadOnlyWhereTheReadersOwnDayIs(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 9, 6, 9, 0, 0, 0, time.UTC)
	reader := &countingAwaiting{rows: []AwaitedReply{{ActivityID: ids.NewV7(), SentAt: at}}}
	for _, scope := range []TaskScope{TasksOwnedBy, TasksUnassigned} {
		s := &Service{awaiting: reader, taskScope: scope}
		scoped, refusals := s.readingAwaiting(context.Background(), at, time.UTC)
		if len(refusals) != 0 || len(scoped.followUps.rows) != 0 || scoped.followUps.read {
			t.Errorf("scope %v read %d follow-ups, want none", scope, len(scoped.followUps.rows))
		}
	}
	if reader.calls != 0 {
		t.Fatalf("the reader was asked %d times outside the reader's own day", reader.calls)
	}
	for _, scope := range []TaskScope{TasksMine, TasksVisible} {
		s := &Service{awaiting: reader, taskScope: scope, now: func() time.Time { return at }}
		scoped, refusals := s.readingAwaiting(context.Background(), at, time.UTC)
		if refusals[0] != nil || len(scoped.followUps.rows) != 1 {
			t.Errorf("scope %v read %d follow-ups, want the reader's one", scope, len(scoped.followUps.rows))
		}
	}
}

type countingAwaiting struct {
	rows  []AwaitedReply
	calls int
}

func (c *countingAwaiting) AwaitingReplies(context.Context, time.Time) ([]AwaitedReply, bool, error) {
	c.calls++
	return c.rows, false, nil
}

func TestAFollowUpToADayEmailSaysItsTimeIsADate(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 9, 6, 9, 0, 0, 0, time.UTC)
	awaited := AwaitedReply{
		ActivityID: ids.NewV7(), SentAt: at.Add(-3 * 24 * time.Hour), ContactID: ids.NewV7(),
		Precision: commonapi.OccurredPrecisionOccurredPrecisionDay,
	}
	if got := classifyAwaiting(awaited, at, time.UTC).item.OccurredPrecision; got != commonapi.OccurredPrecisionOccurredPrecisionDay {
		t.Errorf("precision = %q, want day", got)
	}
	awaited.Precision = ""
	if got := classifyAwaiting(awaited, at, time.UTC).item.OccurredPrecision; got != commonapi.OccurredPrecisionOccurredPrecisionInstant {
		t.Errorf("precision = %q, want instant", got)
	}
}

func (c *countingAwaiting) ReviewFollowUps(ctx context.Context, at time.Time) ([]AwaitedReply, bool, error) {
	return c.AwaitingReplies(ctx, at)
}

func TestHomeQueuesOnlyReviewedOffersStillWaitingForAReply(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 9, 6, 9, 0, 0, 0, time.UTC)
	sent, quiet, replied := ids.NewV7(), ids.NewV7(), ids.NewV7()
	contact := ids.NewV7()
	offer := AwaitedReply{ActivityID: sent, ContactID: contact, SentAt: at, EmailSummary: &commonapi.EmailSummary{}}
	reader := &countingAwaiting{rows: []AwaitedReply{offer, offer, {ActivityID: quiet, SentAt: at, EmailSummary: &commonapi.EmailSummary{}}}}
	var asked []ids.UUID
	s := Service{awaiting: reader, names: &stubNames{labels: map[ids.UUID]string{contact: "Ari"}}, employers: employersSaying{asked: &asked, known: map[ids.UUID]commonapi.ContactEmployer{contact: {CompanyName: "Buyer"}}}}
	day := briefapi.Worklist{}
	review := briefapi.HomeReview{Decisions: []briefapi.HomeDecision{
		{Obligation: "sent:" + sent.String(), Action: briefapi.HomeDecisionActionAct, Why: "Check the offer."},
		{Obligation: "sent:" + replied.String(), Action: briefapi.HomeDecisionActionAct},
	}}
	first := review.Decisions[1].Obligation
	review.First = &first
	day.Queue = []briefapi.WorklistItem{{Id: "task", Source: sourceTask}}
	s.addReviewedOffers(t.Context(), &day, &review, at, time.UTC)
	if review.First == nil || *review.First != "sent:"+sent.String() || len(review.Decisions) != 1 || review.Coverage != briefapi.HomeReviewCoveragePartial {
		t.Fatalf("stale offer remained: %+v", review)
	}
	homeOrder(briefapi.HomeDeals{AsOf: at, Plan: &briefapi.HomePlan{Items: review.Decisions}, OtherWork: day.Queue})
	if len(day.Queue) != 2 || day.Queue[0].Id != sent.String() || day.Queue[0].Source != sourceAwaitingReply {
		t.Fatalf("unexpected follow-ups: %+v", day.Queue)
	}
	if c := day.Queue[0].Contact; c == nil || c.Label == nil || *c.Label != "Ari" || c.Employer == nil || c.Employer.CompanyName != "Buyer" {
		t.Fatalf("reviewed offer lost the contact or account: %+v", c)
	}
}

func TestPendingHomeRestoresOnlyVisibleUnansweredCommitments(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 9, 6, 9, 0, 0, 0, time.UTC)
	visible := AwaitedReply{ActivityID: ids.NewV7(), DirectCommitment: true, SentAt: at, EmailSummary: &commonapi.EmailSummary{}}
	withheld := AwaitedReply{ActivityID: ids.NewV7(), DirectCommitment: true, EmailSummary: &commonapi.EmailSummary{DisplayStatus: commonapi.EmailAccessStatusWithheld}}
	ordinary := AwaitedReply{ActivityID: ids.NewV7(), EmailSummary: &commonapi.EmailSummary{}}
	reader := &countingAwaiting{rows: []AwaitedReply{ordinary, withheld, visible, visible}}
	s := Service{awaiting: reader}
	for _, coverage := range []briefapi.HomeReviewCoverage{briefapi.HomeReviewCoverageComplete, briefapi.HomeReviewCoverageUnavailable, briefapi.HomeReviewCoveragePending} {
		day := briefapi.Worklist{}
		review := briefapi.HomeReview{Coverage: coverage}
		s.addReviewedOffers(t.Context(), &day, &review, at, time.UTC)
		s.addReviewedOffers(t.Context(), &day, &review, at, time.UTC)
		if coverage != briefapi.HomeReviewCoveragePending {
			if len(day.Queue) != 0 {
				t.Fatalf("unreviewed mail with %s coverage", coverage)
			}
			continue
		}
		if len(day.Queue) != 1 || day.Queue[0].Id != visible.ActivityID.String() || review.First != nil || len(review.Decisions) != 0 {
			t.Fatalf("pending queue %+v, review %+v", day.Queue, review)
		}
	}
}
