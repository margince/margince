// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// Deal advice against three rows built like the Home standing fixture.
// The first deal has a review the system filed and nothing else.
// The second had its meeting held yesterday and filed today.
// The third had its proposal sent as a mail attachment.
// Each test states the behaviour the seller saw before the change.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

type adviceWorld struct {
	t        *testing.T
	e        *integration.Env
	reader   context.Context
	store    *activities.Store
	svc      *dealstatus.Service
	pipeline ids.PipelineID
	open     ids.StageID
	serial   int
}

func newAdviceWorld(t *testing.T) *adviceWorld {
	t.Helper()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	clock := func() time.Time { return clocktest.Now(t) }
	return &adviceWorld{
		t: t, e: e, pipeline: pipeline, open: open,
		reader: e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms),
		store:  activities.NewStore(e.DB()).WithTaskRecommendation(compose.TaskRecommendationForTest(e.Pool, clock)),
		svc:    dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()), clock),
	}
}

func (w *adviceWorld) deal(name string) ids.UUID {
	return w.e.SeedDeal(w.t, name, w.pipeline, w.open, &w.e.Rep1)
}

func (w *adviceWorld) link(deal ids.UUID) []activities.ActivityLinkInput {
	return []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}}
}

// review files the quiet-deal review the way the clock does: under the system
// principal, with the reminder identity and a due date.
func (w *adviceWorld) review(deal ids.UUID, due time.Time) ids.UUID {
	w.t.Helper()
	w.serial++
	system, key := provenance.NoActivityReminderSource, fmt.Sprintf("%s:anchor:%d", deal, w.serial)
	subject := "Review the deal"
	owner := ids.From[ids.UserKind](w.e.Rep1)
	task, _, err := w.store.LogActivity(principal.SystemActing(w.e.Admin(), "system:time-scan"), activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, AssigneeID: &owner, Links: w.link(deal),
		SourceSystem: &system, SourceID: &key, Source: provenance.RecordSourceAutomation,
		Origin: activities.OriginSystemRemediation,
	})
	if err != nil {
		w.t.Fatalf("filing the review: %v", err)
	}
	return ids.UUID(task.Id)
}

func (w *adviceWorld) meetingHeld(deal ids.UUID, at time.Time) crmcontracts.Activity {
	w.t.Helper()
	subject, held := "Kick-off call", "held"
	meeting, _, err := w.store.LogActivity(w.reader, activities.LogActivityInput{
		Kind: "meeting", Subject: &subject, OccurredAt: &at, MeetingStatus: &held, Source: "manual", Links: w.link(deal),
	})
	if err != nil {
		w.t.Fatalf("filing the held meeting: %v", err)
	}
	return meeting
}

func (w *adviceWorld) proposalMail(deal ids.UUID, at time.Time) ids.UUID {
	w.t.Helper()
	subject, outbound := "Our proposal", "outbound"
	mail, _, err := w.store.LogActivity(w.reader, activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &outbound, ThreadKey: "advice-proposal", OccurredAt: &at,
		Source: "manual", Links: w.link(deal),
	})
	if err != nil {
		w.t.Fatalf("filing the proposal mail: %v", err)
	}
	w.e.CaptureMailFile(w.t, blobstore.NewMemory(), ids.UUID(mail.Id), "Proposal.pdf", "application/pdf", []byte("%PDF-1.4 proposal"))
	return ids.UUID(mail.Id)
}

func (w *adviceWorld) move(deal ids.UUID) (crmcontracts.DealStatusCardMove, bool) {
	w.t.Helper()
	moves, err := w.svc.CurrentMoves(w.reader, []ids.UUID{deal})
	if err != nil {
		w.t.Fatalf("reading the move: %v", err)
	}
	mv, ok := moves[deal]
	return mv, ok
}

func (w *adviceWorld) card(deal ids.UUID) crmcontracts.DealStatusCard {
	w.t.Helper()
	card, err := w.svc.ReadFacts(w.reader, ids.From[ids.DealKind](deal))
	if err != nil {
		w.t.Fatalf("reading the card: %v", err)
	}
	return card
}

// accept files the task a move names the way the accept button does: through
// the task writer, carrying the move's receipt.
func (w *adviceWorld) accept(mv crmcontracts.DealStatusCardMove) (crmcontracts.Activity, error) {
	w.t.Helper()
	if mv.Arguments == nil {
		w.t.Fatal("the move carries no arguments to accept")
	}
	encoded, err := json.Marshal(*mv.Arguments)
	if err != nil {
		w.t.Fatal(err)
	}
	var request crmcontracts.CreateTaskRequest
	if err := json.Unmarshal(encoded, &request); err != nil {
		w.t.Fatal(err)
	}
	in, err := activities.TaskInputFrom(request)
	if err != nil {
		w.t.Fatal(err)
	}
	task, _, err := w.store.LogActivity(w.reader, in)
	return task, err
}

// followUps counts the open tasks on the deal that are not the buyer's request.
func (w *adviceWorld) followUps(deal ids.UUID) int {
	w.t.Helper()
	return w.e.WsCount(w.t, `SELECT count(*) FROM activity a JOIN activity_link l ON l.activity_id = a.id
		WHERE l.deal_id = $1 AND a.kind = 'task' AND a.is_done = false AND a.archived_at IS NULL
		AND coalesce(a.source_system, '') <> $2`, deal, provenance.EmailRequestSource)
}

// Row one: only a review the system filed. Before the change the advice read
// "Agree the next step" with a button that creates a second task.
func TestAdviceOpensTheExistingReviewAndOffersNoCreate(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)
	deal := w.deal("Review only")
	due := clocktest.Now(t).Add(72 * time.Hour)
	review := w.review(deal, due)

	mv, ok := w.move(deal)
	if !ok || mv.Action != dealstatus.ActionOpenTask {
		t.Fatalf("the advice is %q (offered %v), want it to open the existing review", mv.Action, ok)
	}
	if id, named := dealstatus.NamedActivity(mv); !named || id != review {
		t.Fatalf("the advice names task %v, want the review %v", id, review)
	}
	card := w.card(deal)
	if card.Evidence == nil || card.Evidence.Review == nil || ids.UUID(card.Evidence.Review.TaskId) != review {
		t.Fatalf("the card evidence holds no review: %+v", card.Evidence)
	}
	got := card.Evidence.Review
	if got.Origin != crmcontracts.DealAdviceTaskOriginMargince || got.DueAt == nil || !got.DueAt.Equal(due) {
		t.Fatalf("the review is %+v, want an internal review due %v", got, due)
	}
	if card.Evidence.NextSteps != nil {
		t.Errorf("a review is not a step the buyer agreed: %+v", card.Evidence.NextSteps)
	}
}

// Accept twice, accept on Home then on the deal, capture after the accept: one
// follow-up each time. Row one again, with a suggestion read before the review
// existed, and a deal with no task at all.
func TestAcceptingTheAdviceNeverFilesASecondFollowUp(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)

	t.Run("a stale suggestion over an existing review returns the review", func(t *testing.T) {
		deal := w.deal("Stale suggestion")
		suggested, ok := w.move(deal)
		if !ok || suggested.Action != dealstatus.ActionCreateTask {
			t.Fatalf("the deal with nothing filed is advised %q, want a create", suggested.Action)
		}
		review := w.review(deal, clocktest.Now(t).Add(72*time.Hour))
		got, err := w.accept(suggested)
		if err != nil || ids.UUID(got.Id) != review {
			t.Fatalf("the accept returned %v (%v), want the existing review %v", got.Id, err, review)
		}
		if n := w.followUps(deal); n != 1 {
			t.Fatalf("%d follow-ups, want 1", n)
		}
	})

	t.Run("accept twice, then on the deal after Home", func(t *testing.T) {
		deal := w.deal("Accepted twice")
		onHome, _ := w.move(deal)
		onDeal, _ := w.move(deal)
		first, err := w.accept(onHome)
		if err != nil {
			t.Fatalf("the first accept: %v", err)
		}
		again, err := w.accept(onHome)
		if err != nil || again.Id != first.Id {
			t.Fatalf("the same suggestion accepted twice returned %v (%v), want %v", again.Id, err, first.Id)
		}
		other, err := w.accept(onDeal)
		if err != nil || other.Id != first.Id {
			t.Fatalf("the deal's suggestion after Home's returned %v (%v), want %v", other.Id, err, first.Id)
		}
		if n := w.followUps(deal); n != 1 {
			t.Fatalf("%d follow-ups, want 1", n)
		}
	})

	t.Run("a capture after the accept", func(t *testing.T) {
		deal := w.deal("Capture after accept")
		suggested, _ := w.move(deal)
		first, err := w.accept(suggested)
		if err != nil {
			t.Fatalf("the accept: %v", err)
		}
		subject, inbound := "Thanks", "inbound"
		at := clocktest.Now(t)
		if _, _, err := w.store.LogActivity(w.reader, activities.LogActivityInput{
			Kind: "email", Subject: &subject, Direction: &inbound, ThreadKey: "advice-capture", OccurredAt: &at,
			Source: "manual", Links: w.link(deal),
		}); err != nil {
			t.Fatal(err)
		}
		mv, ok := w.move(deal)
		if ok && mv.Action == dealstatus.ActionCreateTask {
			t.Fatalf("the advice after the capture offers a create beside task %v", first.Id)
		}
		if n := w.followUps(deal); n != 1 {
			t.Fatalf("%d follow-ups, want 1", n)
		}
	})
}

// Row two: the meeting was held yesterday and filed today. Before the change
// the advice said no meeting was recorded.
func TestAdviceNamesTheHeldMeetingWithBothTimes(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)
	deal := w.deal("Held yesterday")
	heldAt := clocktest.Now(t).Add(-26 * time.Hour).Truncate(time.Minute)
	meeting := w.meetingHeld(deal, heldAt)

	card := w.card(deal)
	if card.Evidence == nil || card.Evidence.LastHeldMeeting == nil {
		t.Fatalf("the card evidence names no held meeting: %+v", card.Evidence)
	}
	held := card.Evidence.LastHeldMeeting
	if held.ActivityId != meeting.Id || !held.At.Equal(heldAt) {
		t.Fatalf("held meeting %v at %v, want %v at %v", held.ActivityId, held.At, meeting.Id, heldAt)
	}
	if held.FiledAt == nil || held.FiledAt.Sub(held.At) < 20*time.Hour {
		t.Fatalf("filed at %v for a meeting held at %v: both times must be named", held.FiledAt, held.At)
	}
	if card.Next == nil || strings.Contains(strings.ToLower(card.Next.Reason), "no meeting is recorded") {
		t.Fatalf("the advice denies the meeting: %+v", card.Next)
	}
	if !strings.Contains(card.Next.Reason, "held") {
		t.Errorf("the advice does not name the meeting as held: %q", card.Next.Reason)
	}
	if card.Evidence.NextMeeting != nil {
		t.Errorf("no meeting is booked: %+v", card.Evidence.NextMeeting)
	}
}

// Row three: the proposal went out as a mail attachment, and a review is set.
func TestAdviceLinksTheSentProposalAndNamesTheReview(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)
	deal := w.deal("Proposal by mail")
	sent := clocktest.Now(t).Add(-48 * time.Hour).Truncate(time.Minute)
	mail := w.proposalMail(deal, sent)
	review := w.review(deal, clocktest.Now(t).Add(7*24*time.Hour))

	card := w.card(deal)
	if card.Evidence == nil || card.Evidence.Proposals == nil || len(*card.Evidence.Proposals) != 1 {
		t.Fatalf("the card evidence lists no sent proposal: %+v", card.Evidence)
	}
	proposal := (*card.Evidence.Proposals)[0]
	if proposal.Filename != "Proposal.pdf" || ids.UUID(proposal.ActivityId) != mail || !proposal.SentAt.Equal(sent) {
		t.Fatalf("proposal %+v, want Proposal.pdf sent %v with mail %v", proposal, sent, mail)
	}
	if card.Evidence.Review == nil || ids.UUID(card.Evidence.Review.TaskId) != review {
		t.Fatalf("the scheduled review is not named: %+v", card.Evidence.Review)
	}
	if card.Evidence.LastExchange == nil || card.Evidence.LastExchange.Direction == nil ||
		*card.Evidence.LastExchange.Direction != crmcontracts.DealAdviceExchangeDirectionOutbound {
		t.Errorf("the last exchange is not named as ours: %+v", card.Evidence.LastExchange)
	}
}

// No sentence on a card says the buyer has not replied, because mail capture is
// never attested complete.
func TestAdviceNeverSaysTheBuyerHasNotReplied(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)
	deal := w.deal("Silent buyer")
	w.proposalMail(deal, clocktest.Now(t).Add(-10*24*time.Hour).Truncate(time.Minute))

	card := w.card(deal)
	var said []string
	if card.Next != nil {
		said = append(said, card.Next.Reason)
	}
	for _, section := range []*crmcontracts.DealStatusCardSection{&card.Story, card.Blocker, card.Buyer} {
		if section != nil {
			for _, s := range section.Sentences {
				said = append(said, s.Text)
			}
		}
	}
	if card.Verdict != nil {
		for _, s := range card.Verdict.Because.Sentences {
			said = append(said, s.Text)
		}
	}
	for _, text := range said {
		lower := strings.ToLower(text)
		if strings.Contains(lower, "not replied") || strings.Contains(lower, "has not answered") || strings.Contains(lower, "never replied") {
			t.Errorf("a sentence claims the buyer has not replied: %q", text)
		}
	}
}
