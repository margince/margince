// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// Defects found in review of the Home standing, each held by one test here.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/dealstanding"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// requestWorld captures buyer mail into one mailbox and turns it into requests.
type requestWorld struct {
	t        *testing.T
	e        *integration.Env
	pipeline ids.PipelineID
	open     ids.StageID
	won      ids.StageID
	judge    context.Context
	contact  ids.UUID
	company  ids.UUID
	serial   int
	receiver map[ids.UUID]string
}

func newRequestWorld(t *testing.T, e *integration.Env) *requestWorld {
	t.Helper()
	pipeline, open, won := integration.DealFixture(t, e)
	return &requestWorld{
		t: t, e: e, pipeline: pipeline, open: open, won: won,
		judge:    principal.WithActor(e.Admin(), principal.Principal{Type: principal.PrincipalSystem, ID: "system:owed_verdict", Permissions: principal.Permissions{RowScope: principal.RowScopeAll}}),
		contact:  e.SeedContact(t, "The buyer", &e.Rep1),
		company:  e.SeedCompany(t, "Fix Buyer", &e.Rep1),
		receiver: map[ids.UUID]string{},
	}
}

func (w *requestWorld) deal(name string, owner ids.UUID) ids.UUID {
	return w.e.SeedDeal(w.t, name, w.pipeline, w.open, &owner)
}

// mailbox connects a seat's mailbox once and returns its address.
func (w *requestWorld) mailbox(seat ids.UUID) string {
	if address, done := w.receiver[seat]; done {
		return address
	}
	if err := database.WithTx(w.e.Admin(), w.e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `INSERT INTO capture_connection (user_id, provider, mail_posture, account_label) VALUES ($1, 'gmail', 'shared', (SELECT email FROM app_user WHERE id=$1))`, seat)
		return err
	}); err != nil {
		w.t.Fatal(err)
	}
	w.receiver[seat] = scalar[string](w.t, w.e, `SELECT email FROM app_user WHERE id = $1`, seat)
	return w.receiver[seat]
}

// mail captures one inbound message into the seat's mailbox, files it on the
// deal and records the owed verdict.
func (w *requestWorld) mail(seat, deal ids.UUID, body, verdict string, sent time.Time) ids.UUID {
	w.t.Helper()
	w.serial++
	address := w.mailbox(seat)
	raw := []byte(strings.Join([]string{
		"From: buyer@customer.test", "To: " + address,
		fmt.Sprintf("Subject: Fix %d", w.serial), fmt.Sprintf("Message-ID: <fix-%d@customer.test>", w.serial),
		"Date: " + sent.Format(time.RFC1123Z), "Content-Type: text/plain; charset=utf-8", "", body,
	}, "\r\n"))
	message := captureThrough(w.t, w.e, "gmail", seat, address, raw)
	integration.LinkActivity(w.t, integration.OwnerConn(w.t), message, "contact", w.contact)
	integration.LinkActivity(w.t, integration.OwnerConn(w.t), message, "deal", deal)
	if _, err := w.e.LabelCapture(w.judge, message, "commitment"); err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.e.Activities.SetOwedVerdict(w.judge, message, verdict, "prompts-test", sent); err != nil {
		w.t.Fatal(err)
	}
	return message
}

func (w *requestWorld) classify(asOf time.Time) {
	w.t.Helper()
	classifier := compose.NewOwedClassifier(w.e.Pool, nil, func() time.Time { return asOf }, slog.New(slog.DiscardHandler))
	if err := classifier.RunWorkspace(w.judge, 0); err != nil {
		w.t.Fatal(err)
	}
}

func (w *requestWorld) hours(seat ids.UUID, zone string, start int) {
	w.e.WsExec(w.t, `UPDATE app_user SET timezone = $2, work_start_minute = $3, work_end_minute = $4, work_days = '{1,2,3,4,5}' WHERE id = $1`, seat, zone, start, start+8*60)
}

// reader is a seat that may read deals, mail, tasks and signals, as itself.
func (w *requestWorld) reader(seat ids.UUID) context.Context {
	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(integration.AccountRepPerms.Objects)
	perms.Objects["signal"] = principal.ObjectGrant{Read: true}
	return w.e.As(seat, []ids.UUID{w.e.Team1}, perms)
}

func (w *requestWorld) standing(ctx context.Context, now time.Time, deal ids.UUID) dealstatus.Standing {
	w.t.Helper()
	svc := dealstatus.NewService(w.e.Pool, w.e.Deals, w.e.Activities, dealrooms.NewStore(w.e.DB()), func() time.Time { return now })
	got, err := svc.CurrentStandings(ctx, []ids.UUID{deal})
	if err != nil {
		w.t.Fatalf("reading the standing: %v", err)
	}
	standing, ok := got[deal]
	if !ok {
		w.t.Fatal("the deal has no standing")
	}
	return standing
}

func (w *requestWorld) readiness(deal, message ids.UUID, kind string, at time.Time) {
	w.t.Helper()
	seedReadiness(w.t, w.e, deal, w.company, message, kind, "Passage of "+kind, at)
}

var monday = time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC)

func TestAStatedTimeThatPassedBeforeClassifyingIsStillStored(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	w := newRequestWorld(t, e)
	deal := w.deal("Late classify", e.Rep1)
	sent := monday.Add(8*time.Hour + 40*time.Minute)
	message := w.mail(e.Rep1, deal, "Please call me before 11:00.", activities.OwedVerdictAsksUs, sent)
	noon := monday.Add(12 * time.Hour)
	w.classify(noon)
	want := monday.Add(11 * time.Hour)
	if due := scalar[*time.Time](t, e, `SELECT due_at FROM activity WHERE source_system = 'email_request' AND source_activity_id = $1`, message); due == nil || !due.Equal(want) {
		t.Fatalf("stored due = %v, want %v even though it had passed when the pass ran", due, want)
	}
	got := w.standing(w.reader(e.Rep1), noon, deal)
	if got.State != dealstatus.StateActNow || got.DueAt == nil || !got.DueAt.Equal(want) || !got.DueAt.Before(noon) {
		t.Fatalf("standing = %s due %v, want Act now and overdue since %v", got.State, got.DueAt, want)
	}
}

func TestTheSentDayIsReadInTheSeatsZoneNotTheInstallations(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	w := newRequestWorld(t, e)
	w.hours(e.Rep1, "America/Los_Angeles", 9*60)
	deal := w.deal("Sunday evening", e.Rep1)
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	sent := time.Date(2026, 9, 13, 22, 0, 0, 0, la)
	message := w.mail(e.Rep1, deal, "Please send it next week.", activities.OwedVerdictAsksUs, sent)
	w.classify(sent.Add(time.Hour))
	want := time.Date(2026, 9, 14, 9, 0, 0, 0, la)
	if due := scalar[*time.Time](t, e, `SELECT due_at FROM activity WHERE source_system = 'email_request' AND source_activity_id = $1`, message); due == nil || !due.Equal(want) {
		t.Fatalf("due = %v, want %v: Sunday in the seat's zone is already Monday in the installation's", due, want)
	}
}

func TestTheEarliestRequestShowsEvenWhenNineAreOpen(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	w := newRequestWorld(t, e)
	deal := w.deal("Nine requests", e.Rep1)
	var oldest ids.UUID
	for i := range 9 {
		body := "Please answer by 20:00."
		if i == 0 {
			body = "Please answer by 09:30."
		}
		message := w.mail(e.Rep1, deal, body, activities.OwedVerdictAsksUs, monday.Add(7*time.Hour+time.Duration(i)*time.Minute))
		if i == 0 {
			oldest = message
		}
	}
	w.classify(monday.Add(8 * time.Hour))
	got := w.standing(w.reader(e.Rep1), monday.Add(9*time.Hour), deal)
	if got.Source.ActivityID != oldest || got.DueAt == nil || !got.DueAt.Equal(monday.Add(9*time.Hour+30*time.Minute)) {
		t.Fatalf("the row cites %v due %v, want the request first created and first due", got.Source.ActivityID, got.DueAt)
	}
	if got.MoreRequests < 8 || !got.MoreRequestsAtLeast {
		t.Fatalf("more = %d (floor %v), want at least 8 and a floor", got.MoreRequests, got.MoreRequestsAtLeast)
	}
}

func TestAColleaguesTaskAndReminderDoNotMakeThisSeatsDealActNow(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	w := newRequestWorld(t, e)
	mine, shared := w.deal("Mine", e.Rep1), w.deal("Shared", e.Rep1)
	subject := "Colleague promise"
	due := monday.Add(14 * time.Hour)
	for _, deal := range []ids.UUID{mine, shared} {
		assignee := ids.From[ids.UserKind](e.Rep2)
		if deal == mine {
			assignee = ids.From[ids.UserKind](e.Rep1)
		}
		if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
			Kind: "task", Subject: &subject, DueAt: &due, DueHasTime: true, Source: "manual", AssigneeID: &assignee,
			Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	w.mail(e.Rep2, shared, "Please answer by 15:00.", activities.OwedVerdictAsksUs, monday.Add(8*time.Hour))
	w.classify(monday.Add(9 * time.Hour))
	now := monday.Add(10 * time.Hour)
	if got := w.standing(w.reader(e.Rep1), now, mine); got.State != dealstatus.StateScheduled {
		t.Fatalf("the seat's own task due at 14:00 made the deal %s at 10:00, want Scheduled until its time", got.State)
	}
	if got := w.standing(w.reader(e.Rep1), due, mine); got.State != dealstatus.StateActNow {
		t.Fatalf("the seat's own task made the deal %s at 14:00, want Act now", got.State)
	}
	if got := w.standing(w.reader(e.Rep1), now, shared); got.State == dealstatus.StateActNow {
		t.Fatalf("a colleague's task and reminder made the deal %s %+v, want them left out", got.State, got.Source)
	}
}

func TestTheSuggestedTimeUsesTheDealOwnersHours(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	w := newRequestWorld(t, e)
	w.hours(e.Rep1, "UTC", 13*60)
	deal := w.deal("Owner hours", e.Rep1)
	for i, kind := range []string{buyerreadiness.BudgetConfirmed, buyerreadiness.LegalCleared} {
		message := w.mail(e.Rep1, deal, "Good news.", activities.OwedVerdictInformsUs, monday.Add(time.Duration(i)*time.Minute))
		w.readiness(deal, message, kind, monday.Add(time.Hour+time.Duration(i)*time.Minute))
	}
	got := w.standing(w.reader(e.Rep2), monday.Add(8*time.Hour), deal)
	want := monday.Add(13 * time.Hour)
	if got.State != dealstatus.StateSuggested || got.DueAt == nil || !got.DueAt.Equal(want) {
		t.Fatalf("standing = %s due %v, want Suggested at %v, the owner's first working hour", got.State, got.DueAt, want)
	}
}

func TestReadinessCitingADownloadOrASellersMailIsNotCounted(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	w := newRequestWorld(t, e)
	deal := w.deal("Fake readiness", e.Rep1)
	subject := "Room download"
	download, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "note", Subject: &subject, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
	})
	if err != nil {
		t.Fatal(err)
	}
	outbound := "outbound"
	ours, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &outbound, ThreadKey: "ours", Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
	})
	if err != nil {
		t.Fatal(err)
	}
	w.readiness(deal, ids.UUID(download.Id), buyerreadiness.BudgetConfirmed, monday)
	w.readiness(deal, ids.UUID(ours.Id), buyerreadiness.LegalCleared, monday.Add(time.Minute))
	got := w.standing(w.reader(e.Rep1), monday.Add(8*time.Hour), deal)
	if got.State == dealstatus.StateSuggested || len(got.Readiness) != 0 {
		t.Fatalf("standing = %s with %d pieces, want none counted from a download or our own mail", got.State, len(got.Readiness))
	}
}

func TestAClosedDealIsNotSuggestedFromReadiness(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	w := newRequestWorld(t, e)
	deal := w.deal("Closed", e.Rep1)
	w.readyMessages(deal)
	now := monday.Add(8 * time.Hour)
	if got := w.standing(w.reader(e.Rep1), now, deal); got.State != dealstatus.StateSuggested {
		t.Fatalf("an open deal with two pieces = %s, want Suggested before it closes", got.State)
	}
	e.WsExec(t, `UPDATE deal SET stage_id = $2, status = 'won', closed_at = now() WHERE id = $1`, deal, w.won)
	if got := w.standing(w.reader(e.Rep1), now, deal); got.State == dealstatus.StateSuggested || got.State == dealstatus.StateActNow {
		t.Fatalf("a won deal = %s, want no suggestion", got.State)
	}
}

func TestTheMoveActsOnTheRequestTheRowCitesWhenAMeetingIsBooked(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	w := newRequestWorld(t, e)
	deal := w.deal("Request and meeting", e.Rep1)
	request := w.mail(e.Rep1, deal, "Please answer by 15:00.", activities.OwedVerdictAsksUs, monday.Add(8*time.Hour))
	subject, at := "Kickoff", monday.Add(24*time.Hour+10*time.Hour)
	booked := "booked"
	if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "meeting", MeetingStatus: &booked, Subject: &subject, OccurredAt: &at, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
	}); err != nil {
		t.Fatal(err)
	}
	w.classify(monday.Add(9 * time.Hour))
	got := w.standing(w.reader(e.Rep1), monday.Add(10*time.Hour), deal)
	if got.State != dealstatus.StateActNow || got.Source.Kind != dealstatus.SourceRequest || got.Source.ActivityID != request {
		t.Fatalf("standing = %s citing %+v, want Act now on the request", got.State, got.Source)
	}
	named, ok := dealstatus.NamedActivity(got.Move)
	if !ok || named != request {
		t.Fatalf("the move %s names %v, want the request %v the row cites", got.Move.Action, named, request)
	}
}

// readyMessages files two buyer mails on the deal. Each holds the passage its
// readiness piece cites, and the pieces are returned with the messages.
func (w *requestWorld) readyMessages(deal ids.UUID) []ids.UUID {
	var messages []ids.UUID
	for i, kind := range []string{buyerreadiness.BudgetConfirmed, buyerreadiness.LegalCleared} {
		message := w.mail(w.e.Rep1, deal, "Passage of "+kind, activities.OwedVerdictInformsUs, monday.Add(time.Duration(i)*time.Minute))
		w.readiness(deal, message, kind, monday.Add(time.Hour+time.Duration(i)*time.Minute))
		messages = append(messages, message)
	}
	return messages
}

var readinessNow = monday.Add(8 * time.Hour)

// wantPieces fails unless the deal's live standing counts exactly n readiness pieces.
func (w *requestWorld) wantPieces(label string, deal ids.UUID, n int) dealstatus.Standing {
	w.t.Helper()
	got := w.standing(w.reader(w.e.Rep1), readinessNow, deal)
	if len(got.Readiness) != n {
		w.t.Fatalf("%s: %d readiness pieces, want %d (state %s)", label, len(got.Readiness), n, got.State)
	}
	if suggested := n >= 2; (got.State == dealstatus.StateSuggested) != suggested {
		w.t.Fatalf("%s: state %s with %d pieces, Suggested = %v wanted", label, got.State, n, suggested)
	}
	return got
}

// sharedSetup files two readiness mails on the first deal and puts the second
// mail on a second open deal too. Readiness then no longer counts.
func sharedSetup(t *testing.T) (w *requestWorld, first, second, shared ids.UUID) {
	t.Helper()
	e := integration.Setup(t)
	w = newRequestWorld(t, e)
	first, second = w.deal("First", e.Rep1), w.deal("Second", e.Rep1)
	messages := w.readyMessages(first)
	w.wantPieces("on one deal", first, 2)
	integration.LinkActivity(t, integration.OwnerConn(t), messages[1], "deal", second)
	w.wantPieces("on two open deals", first, 1)
	return w, first, second, messages[1]
}

func TestReadinessStopsCountingWhenItsMessageIsFiledOnASecondOpenDeal(t *testing.T) {
	t.Parallel()
	sharedSetup(t)
}

func TestReadinessCountsAgainWhenTheSecondDealCloses(t *testing.T) {
	t.Parallel()
	w, first, second, _ := sharedSetup(t)
	w.e.WsExec(t, `UPDATE deal SET stage_id = $2, status = 'won', closed_at = now() WHERE id = $1`, second, w.won)
	w.wantPieces("second deal closed", first, 2)
}

func TestReadinessStopsAgainWhenTheSecondDealReopens(t *testing.T) {
	t.Parallel()
	w, first, second, _ := sharedSetup(t)
	w.e.WsExec(t, `UPDATE deal SET stage_id = $2, status = 'won', closed_at = now() WHERE id = $1`, second, w.won)
	w.wantPieces("second deal closed", first, 2)
	w.e.WsExec(t, `UPDATE deal SET stage_id = $2, status = 'open', closed_at = NULL WHERE id = $1`, second, w.open)
	w.wantPieces("second deal reopened", first, 1)
}

func TestReadinessCountsAgainWhenTheSecondDealIsArchived(t *testing.T) {
	t.Parallel()
	w, first, second, _ := sharedSetup(t)
	w.e.WsExec(t, `UPDATE deal SET archived_at = now() WHERE id = $1`, second)
	w.wantPieces("second deal archived", first, 2)
}

func TestReadinessCountsAgainWhenTheLinkToTheSecondDealIsRemoved(t *testing.T) {
	t.Parallel()
	w, first, second, shared := sharedSetup(t)
	if _, err := integration.OwnerConn(t).Exec(context.Background(),
		`DELETE FROM activity_link WHERE activity_id = $1 AND deal_id = $2`, shared, second); err != nil {
		t.Fatal(err)
	}
	w.wantPieces("link removed", first, 2)
}

func TestReadinessCountsAgainWhenTheSecondDealIsMergedIntoTheFirst(t *testing.T) {
	t.Parallel()
	w, first, second, _ := sharedSetup(t)
	if _, err := w.e.Deals.MergeDeal(w.e.Admin(), ids.From[ids.DealKind](second), ids.From[ids.DealKind](first), nil); err != nil {
		t.Fatal(err)
	}
	w.wantPieces("second deal merged away", first, 2)
}

func TestReadinessCitingAPassageNotInTheMailIsNotCounted(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	w := newRequestWorld(t, e)
	deal := w.deal("Unquoted", e.Rep1)
	for i, kind := range []string{buyerreadiness.BudgetConfirmed, buyerreadiness.LegalCleared} {
		message := w.mail(e.Rep1, deal, "Thanks for the call.", activities.OwedVerdictInformsUs, monday.Add(time.Duration(i)*time.Minute))
		w.readiness(deal, message, kind, monday.Add(time.Hour+time.Duration(i)*time.Minute))
	}
	w.wantPieces("passages not in the mail", deal, 0)
}

func TestTheStoredStandingFollowsTheOtherDealsFiling(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	w := newRequestWorld(t, e)
	first, second := w.deal("First", e.Rep1), w.deal("Second", e.Rep1)
	messages := w.readyMessages(first)
	x := newStoredEnv(t, e, readinessNow)
	storedState := func() string {
		t.Helper()
		doc := x.document(t, first)
		return string(doc.State)
	}
	x.recompute(t, []ids.UUID{first})
	if got := storedState(); got != string(dealstatus.StateSuggested) {
		t.Fatalf("stored state before the filing = %s, want Suggested", got)
	}
	integration.LinkActivity(t, integration.OwnerConn(t), messages[1], "deal", second)
	var queued []ids.UUID
	enqueue := func(_ context.Context, _ pgx.Tx, deal ids.UUID) error {
		queued = append(queued, deal)
		return nil
	}
	trigger := dealstanding.New(e.Pool, e.Deals, enqueue, slog.New(slog.DiscardHandler)).WithClock(func() time.Time { return readinessNow })
	created := events.Envelope{
		EventID: ids.NewV7(), Type: "deal.created", OccurredAt: readinessNow,
		Entity: events.EntityRef{Type: "deal", ID: second}, Payload: json.RawMessage(`{}`),
	}
	if err := trigger.HandleEvent(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(queued, first) {
		t.Fatalf("the second deal's event queued %v, want the first deal too", queued)
	}
	x.recompute(t, queued)
	if got := storedState(); got == string(dealstatus.StateSuggested) {
		t.Fatalf("stored state after the second filing = %s, want it not Suggested", got)
	}
}

func TestAContradictionOnAMessageFiledOnTwoOpenDealsIsNotCounted(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	w := newRequestWorld(t, e)
	first, second := w.deal("First", e.Rep1), w.deal("Second", e.Rep1)
	w.readyMessages(first)
	message := w.mail(e.Rep1, first, "We will not go ahead.", activities.OwedVerdictInformsUs, monday.Add(2*time.Hour))
	ctx := principal.SystemActing(context.Background(), "agent:signal-scan")
	err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		_, err := signals.RecordDerived(ctx, tx, signals.DerivedSignal{
			Kind: "risk", CompanyID: w.company, DealID: first, Summary: "Will not go ahead", Severity: "warn",
			Fingerprint: fmt.Sprintf("contradiction:risk:%s:%s", message, first),
			Evidence:    []signals.DerivedEvidence{{ActivityID: message, Snippet: "We will not go ahead."}},
		}, monday.Add(2*time.Hour))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := w.standing(w.reader(e.Rep1), readinessNow, first); got.State == dealstatus.StateSuggested {
		t.Fatalf("with a later contradiction on one deal = %s, want it not Suggested", got.State)
	}
	integration.LinkActivity(t, integration.OwnerConn(t), message, "deal", second)
	w.wantPieces("the contradicting message on two open deals", first, 2)
}
