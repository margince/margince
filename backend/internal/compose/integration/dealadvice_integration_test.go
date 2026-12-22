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

// review files the quiet-deal review the way the clock does. It runs under the
// system principal, with the reminder identity and a due date. The deal owner holds it.
func (w *adviceWorld) review(deal ids.UUID, due time.Time) ids.UUID {
	w.t.Helper()
	return w.systemTask(deal, due, provenance.NoActivityReminderSource, w.e.Rep1)
}

// systemTask files a task under the system principal with the given source
// identity, held by the given seat.
func (w *adviceWorld) systemTask(deal ids.UUID, due time.Time, source string, holder ids.UUID) ids.UUID {
	w.t.Helper()
	w.serial++
	key := fmt.Sprintf("%s:anchor:%d", deal, w.serial)
	subject := "Review the deal"
	assignee := ids.From[ids.UserKind](holder)
	task, _, err := w.store.LogActivity(principal.SystemActing(w.e.Admin(), "system:time-scan"), activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, AssigneeID: &assignee, Links: w.link(deal),
		SourceSystem: &source, SourceID: &key, Source: provenance.RecordSourceAutomation,
		Origin: activities.OriginSystemRemediation,
	})
	if err != nil {
		w.t.Fatalf("filing the system task %s: %v", source, err)
	}
	return ids.UUID(task.Id)
}

// humanTask files a task a colleague set, held by the given seat.
func (w *adviceWorld) humanTask(deal ids.UUID, due time.Time, holder ids.UUID) ids.UUID {
	w.t.Helper()
	subject := "Call the buyer"
	assignee := ids.From[ids.UserKind](holder)
	task, _, err := w.store.LogActivity(w.reader, activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, AssigneeID: &assignee, Source: "manual", Links: w.link(deal),
	})
	if err != nil {
		w.t.Fatalf("filing the task: %v", err)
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

// sentFile files an outbound mail with one PDF on it and returns the mail and
// the file. The file keeps the category capture gave it.
func (w *adviceWorld) sentFile(deal ids.UUID, name string, at time.Time) (mail, file ids.UUID) {
	return w.mailFile(deal, name, "outbound", at)
}

// mailFile files a mail in the given direction with one PDF on it.
func (w *adviceWorld) mailFile(deal ids.UUID, name, direction string, at time.Time) (mail, file ids.UUID) {
	w.t.Helper()
	w.serial++
	subject := "Mail with " + name
	logged, _, err := w.store.LogActivity(w.reader, activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &direction, ThreadKey: fmt.Sprintf("advice-%d", w.serial), OccurredAt: &at,
		Source: "manual", Links: w.link(deal),
	})
	if err != nil {
		w.t.Fatalf("filing the mail: %v", err)
	}
	file = w.e.CaptureMailFile(w.t, blobstore.NewMemory(), ids.UUID(logged.Id), name, "application/pdf", []byte("%PDF-1.4 "+name))
	return ids.UUID(logged.Id), file
}

// proposalMail files an outbound mail with Proposal.pdf as capture stores it:
// still marked Email attachment, because no user has changed the mark.
func (w *adviceWorld) proposalMail(deal ids.UUID, at time.Time) ids.UUID {
	w.t.Helper()
	mail, _ := w.sentFile(deal, "Proposal.pdf", at)
	return mail
}

func (w *adviceWorld) markOffer(file ids.UUID) {
	w.t.Helper()
	offer := string(crmcontracts.AttachmentCategoryOffer)
	if _, err := w.store.UpdateAttachmentMetadataByUser(w.reader, file, activities.DocumentMetadata{Category: &offer}); err != nil {
		w.t.Fatalf("marking the file as an offer: %v", err)
	}
}

// move is the advice the Home queue reads, through the same adapter the
// Worklist is wired with.
func (w *adviceWorld) move(deal ids.UUID) (crmcontracts.DealStatusCardMove, bool) {
	w.t.Helper()
	moves, err := compose.DealMovesForHomeForTest(w.svc).CurrentMoves(w.reader, []ids.UUID{deal})
	if err != nil {
		w.t.Fatalf("reading the move on Home: %v", err)
	}
	mv, ok := moves[deal]
	return mv, ok
}

// onDeal is the advice the deal's own card carries, read through the card path.
func (w *adviceWorld) onDeal(deal ids.UUID) (crmcontracts.DealStatusCardMove, bool) {
	w.t.Helper()
	card := w.card(deal)
	if card.Next == nil {
		return crmcontracts.DealStatusCardMove{}, false
	}
	return *card.Next, true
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
		onDeal, offered := w.onDeal(deal)
		if !offered || onDeal.Action != onHome.Action {
			t.Fatalf("the deal card offers %q (%v) where Home offers %q", onDeal.Action, offered, onHome.Action)
		}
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
	if card.Evidence.LastExchange == nil || card.Evidence.LastExchange.WrittenBy == nil ||
		*card.Evidence.LastExchange.WrittenBy != crmcontracts.DealAdviceExchangeWrittenByOurs {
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

// A colleague's reminder and review on the reader's deal are not the reader's
// follow-up. Before the fix the advice opened the colleague's task and a stale
// accept returned it.
func TestAdviceIgnoresAColleaguesTaskAndReview(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)
	deal := w.deal("Team deal")
	stale, ok := w.move(deal)
	if !ok || stale.Action != dealstatus.ActionCreateTask {
		t.Fatalf("the empty deal is advised %q, want a create", stale.Action)
	}
	colleagueReview := w.systemTask(deal, clocktest.Now(t).Add(72*time.Hour), provenance.NoActivityReminderSource, w.e.Rep2)
	colleagueTask := w.humanTask(deal, clocktest.Now(t).Add(48*time.Hour), w.e.Rep2)

	for label, read := range map[string]func(ids.UUID) (crmcontracts.DealStatusCardMove, bool){"Home": w.move, "deal": w.onDeal} {
		mv, ok := read(deal)
		if ok && mv.Action == dealstatus.ActionOpenTask {
			id, _ := dealstatus.NamedActivity(mv)
			t.Errorf("on %s the advice opens task %v of another seat", label, id)
		}
	}
	card := w.card(deal)
	if card.Evidence != nil && (card.Evidence.Review != nil || card.Evidence.NextSteps != nil) {
		t.Errorf("the evidence names another seat's work: %+v", card.Evidence)
	}
	got, err := w.accept(stale)
	if err != nil || ids.UUID(got.Id) == colleagueReview || ids.UUID(got.Id) == colleagueTask {
		t.Fatalf("the accept returned %v (%v), which is a colleague's task", got.Id, err)
	}
}

// Read by a colleague, the owner's own reminder is named as the owner's.
func TestAdviceNamesWhoHoldsAStep(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)
	deal := w.deal("Owner reminder")
	task := w.humanTask(deal, clocktest.Now(t).Add(48*time.Hour), w.e.Rep1)

	check := func(reader context.Context, wantMine bool) {
		card, err := w.svc.ReadFacts(reader, ids.From[ids.DealKind](deal))
		if err != nil {
			t.Fatal(err)
		}
		if card.Evidence == nil || card.Evidence.NextSteps == nil || len(*card.Evidence.NextSteps) != 1 {
			t.Fatalf("the evidence names no step: %+v", card.Evidence)
		}
		step := (*card.Evidence.NextSteps)[0]
		if ids.UUID(step.TaskId) != task || step.AssignedToYou == nil || *step.AssignedToYou != wantMine {
			t.Fatalf("step %+v, want task %v assigned_to_you=%v", step, task, wantMine)
		}
		if !wantMine && (step.AssigneeName == nil || *step.AssigneeName == "") {
			t.Errorf("the colleague's step names no holder: %+v", step)
		}
	}
	check(w.reader, true)
	check(w.e.As(w.e.Rep2, []ids.UUID{w.e.Team1}, integration.AdminPerms), false)
}

// An ordinary outbound PDF is not a proposal. A file filed as an offer is, and
// the newest sent comes first whatever order the files were stored in.
func TestAdviceListsOnlyOfferFilesNewestSentFirst(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)
	deal := w.deal("Proposals")
	now := clocktest.Now(t)
	newer := w.proposalMail(deal, now.Add(-24*time.Hour).Truncate(time.Minute))
	w.sentFile(deal, "Invoice.pdf", now.Add(-12*time.Hour).Truncate(time.Minute))
	older := w.proposalMail(deal, now.Add(-72*time.Hour).Truncate(time.Minute))

	card := w.card(deal)
	if card.Evidence == nil || card.Evidence.Proposals == nil {
		t.Fatalf("no proposals listed: %+v", card.Evidence)
	}
	got := *card.Evidence.Proposals
	if len(got) != 2 {
		t.Fatalf("%d proposals, want the two offer files and not the invoice: %+v", len(got), got)
	}
	if ids.UUID(got[0].ActivityId) != newer || ids.UUID(got[1].ActivityId) != older {
		t.Fatalf("order %v then %v, want newest sent %v then %v", got[0].ActivityId, got[1].ActivityId, newer, older)
	}
}

// The review is a quiet-deal reminder, not any task the system filed.
func TestAdviceReviewIsOnlyAQuietDealReminder(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)

	t.Run("another system task is not the review", func(t *testing.T) {
		deal := w.deal("Assurance task")
		w.systemTask(deal, clocktest.Now(t).Add(24*time.Hour), provenance.AssuranceTaskSource, w.e.Rep1)
		if card := w.card(deal); card.Evidence != nil && card.Evidence.Review != nil {
			t.Fatalf("an assurance task is read as the review: %+v", card.Evidence.Review)
		}
		if mv, ok := w.move(deal); ok && mv.Action == dealstatus.ActionOpenTask {
			t.Fatalf("the advice opens a task that is not a review")
		}
	})

	t.Run("a completed review is not offered", func(t *testing.T) {
		deal := w.deal("Done review")
		review := w.review(deal, clocktest.Now(t).Add(24*time.Hour))
		w.e.WsExec(t, `UPDATE activity SET is_done = true, done_at = now() WHERE id = $1`, review)
		if card := w.card(deal); card.Evidence != nil && card.Evidence.Review != nil {
			t.Fatalf("a completed review is offered: %+v", card.Evidence.Review)
		}
	})

	t.Run("more than four system tasks still find the review", func(t *testing.T) {
		deal := w.deal("Crowded")
		for range 5 {
			w.systemTask(deal, clocktest.Now(t).Add(time.Hour), provenance.AssuranceTaskSource, w.e.Rep1)
		}
		review := w.review(deal, clocktest.Now(t).Add(96*time.Hour))
		card := w.card(deal)
		if card.Evidence == nil || card.Evidence.Review == nil || ids.UUID(card.Evidence.Review.TaskId) != review {
			t.Fatalf("the review %v is hidden behind other system tasks: %+v", review, card.Evidence)
		}
	})
}

// The deal overview word and the seller's slipping list are two computations.
// Past its first days, a deal with nothing agreed reads as drifting on its card.
// It is neither quiet nor past its close date, so the list does not hold it.
func TestADriftingDealNeedNotBeInTheSlippingList(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)
	deal := w.deal("Unagreed for five days")
	w.e.WsExec(t, `UPDATE deal SET created_at = $2 WHERE id = $1`, deal, clocktest.Now(t).AddDate(0, 0, -5))
	card := w.card(deal)
	if card.Verdict == nil || card.Verdict.Standing != "drifting" {
		t.Fatalf("the card's call is %+v, want drifting for a deal with nothing agreed", card.Verdict)
	}
	list, err := compose.SlippingListerForTest(w.e.Pool)(w.reader, 14, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, slipping := range list {
		if ids.UUID(slipping.DealID) == deal {
			t.Fatalf("the slipping list holds a deal that is neither quiet nor past its close")
		}
	}
}
