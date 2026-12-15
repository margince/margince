// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The sentence the model writes under a deal on Home, and the cheap check that
// tells an open Home whether anything changed.

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/homeadvice"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/standingline"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// homeSentenceLane answers each request with one sentence that cites the newest
// activity shown, and counts the calls.
type homeSentenceLane struct {
	calls atomic.Int64
	fail  atomic.Bool
	// during runs while a call is under way, when a test sets it.
	during func()
}

var shownNewest = regexp.MustCompile(`"id":"(a\d+)"`)

func (l *homeSentenceLane) Complete(_ context.Context, req model.Request) (model.Response, error) {
	l.calls.Add(1)
	if l.during != nil {
		l.during()
	}
	if l.fail.Load() {
		return model.Response{}, context.DeadlineExceeded
	}
	ref := shownNewest.FindStringSubmatch(req.Messages[0].Content)[1]
	reply, _ := json.Marshal(map[string]any{"keep_previous": false, "sentences": []map[string]any{{
		"text":     "The buyer asked for the quote and the reference list before Friday.",
		"evidence": []map[string]string{{"entity_type": "activity", "entity_id": ref}},
	}}})
	return model.Response{Text: string(reply)}, nil
}

// standingsOf recomputes the stored standing, as the standing job does.
type standingsOf struct {
	t *testing.T
	x *storedEnv
}

func (s standingsOf) RecomputeOne(_ context.Context, deal ids.UUID) error {
	s.x.recompute(s.t, []ids.UUID{deal})
	return nil
}

// keptStanding leaves the stored standing as the test set it.
type keptStanding struct{}

func (keptStanding) RecomputeOne(context.Context, ids.UUID) error { return nil }

type homeSentenceWorld struct {
	e        *integration.Env
	x        *storedEnv
	mail     *homeMail
	lane     *homeSentenceLane
	rewriter *homeadvice.Rewriter
	routing  string
	deal     ids.UUID
	now      time.Time
	sent     time.Time
	ctx      context.Context
}

func newHomeSentenceWorld(t *testing.T) *homeSentenceWorld {
	t.Helper()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	w := &homeSentenceWorld{e: e, lane: &homeSentenceLane{}, sent: time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)}
	w.now = w.sent.Add(2 * time.Hour)
	w.x = newStoredEnv(t, e, w.now)
	w.mail = newHomeMail(t, e, e.Rep1)
	w.deal = e.SeedDeal(t, "Asked for a quote", pipeline, open, &e.Rep1)
	w.rewriter = w.rewriterOn(t, standingsOf{t, w.x})
	w.ctx = principal.SystemActing(e.Admin(), "system:home-advice")
	w.mail.ask(w.deal, "Could you send me the quote and the reference list before Friday?", w.sent)
	w.mail.classify(w.now)
	w.x.recompute(t, []ids.UUID{w.deal})
	return w
}

// rewriterOn is the rewriter over the given standings, on the test's clock.
func (w *homeSentenceWorld) rewriterOn(t *testing.T, standings homeadvice.Standings) *homeadvice.Rewriter {
	t.Helper()
	seat := func(_ context.Context, _ pgx.Tx, reader ids.UUID) (context.Context, bool, error) {
		return w.e.As(reader, []ids.UUID{w.e.Team1}, w.x.perms), true, nil
	}
	return homeadvice.NewRewriter(w.e.Pool, standings, seat, w.e.Activities, w.lane, func() string { return w.routing }, func() time.Time { return w.now })
}

func (w *homeSentenceWorld) row(t *testing.T) crmcontracts.HomeDealRow {
	t.Helper()
	row, ok := homeRowsOf(homeDealsAt(t, w.e, w.x.perms, w.now))[w.deal]
	if !ok {
		t.Fatal("Home lists no row for the deal")
	}
	return row
}

func (w *homeSentenceWorld) rewrite(t *testing.T) homeadvice.Outcome {
	t.Helper()
	out, err := w.rewriter.Rewrite(w.ctx, w.deal)
	if err != nil {
		t.Fatalf("rewriting the sentence: %v", err)
	}
	return out
}

func (w *homeSentenceWorld) stale(t *testing.T) []ids.UUID {
	t.Helper()
	var stale []ids.UUID
	if err := database.WithTx(w.ctx, w.e.Pool, func(tx pgx.Tx) (err error) {
		stale, err = generatedsummary.StaleDealAdviceTx(w.ctx, tx, ids.Nil, 100, standingline.RoutingKey(w.routing), "en")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return stale
}

// unread lists the deals the nightly pass tries again for a reader who had
// nothing to open.
func (w *homeSentenceWorld) unread(t *testing.T) []ids.UUID {
	t.Helper()
	var unread []ids.UUID
	if err := database.WithTx(w.ctx, w.e.Pool, func(tx pgx.Tx) (err error) {
		unread, err = generatedsummary.UnreadDealAdviceTx(w.ctx, tx, ids.Nil, 100)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return unread
}

func TestAModelSentenceIsShownOnlyOnTheEvidenceItWasWrittenFrom(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	if got := w.row(t).Sentence.MadeBy; got != crmcontracts.HomeDealSentenceMadeByRule {
		t.Fatalf("before any rewrite the sentence is made by %q, want the rules", got)
	}
	if out := w.rewrite(t); !out.RunAgainAt.IsZero() {
		t.Fatalf("the first rewrite asks to run again at %s", out.RunAgainAt)
	}
	shown := w.row(t).Sentence
	if shown.MadeBy != crmcontracts.HomeDealSentenceMadeByModel || shown.Text == "" {
		t.Fatalf("after the rewrite Home shows %+v, want the model's sentence", shown)
	}

	// A mail is captured and no job has run: Home is back on the rules.
	w.mail.ask(w.deal, "And please add the price list.", w.sent.Add(time.Minute))
	if got := w.row(t).Sentence.MadeBy; got != crmcontracts.HomeDealSentenceMadeByRule {
		t.Fatalf("with a new mail and no job run the sentence is made by %q, want the rules", got)
	}
	// Inside the five minutes the job waits and the model is not asked.
	w.now = w.now.Add(time.Minute)
	out := w.rewrite(t)
	if out.RunAgainAt.IsZero() || w.lane.calls.Load() != 1 {
		t.Fatalf("inside the window: run again at %s after %d calls, want a later run and one call", out.RunAgainAt, w.lane.calls.Load())
	}
	if got := w.row(t).Sentence.MadeBy; got != crmcontracts.HomeDealSentenceMadeByRule {
		t.Fatalf("inside the window the sentence is made by %q, want the rules", got)
	}
	// When the window ends one rewrite runs and the sentence is back.
	w.now = out.RunAgainAt
	if again := w.rewrite(t); !again.RunAgainAt.IsZero() {
		t.Fatalf("the rewrite at the window's end asks to run again at %s", again.RunAgainAt)
	}
	if w.lane.calls.Load() != 2 || w.row(t).Sentence.MadeBy != crmcontracts.HomeDealSentenceMadeByModel {
		t.Fatalf("after the window: %d calls and %q, want two calls and the model's sentence", w.lane.calls.Load(), w.row(t).Sentence.MadeBy)
	}
}

func TestTenMailsInAThreadWithinAMinuteCauseOneModelCall(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.rewrite(t)
	for i := range 10 {
		w.mail.ask(w.deal, "One more question about the quote.", w.sent.Add(time.Duration(i+1)*5*time.Second))
		w.now = w.now.Add(5 * time.Second)
		w.rewrite(t)
	}
	if got := w.lane.calls.Load(); got != 1 {
		t.Fatalf("ten mails in %s cost %d model calls, want 1", 50*time.Second, got)
	}
}

func TestANightWithNoChangesMakesNoModelCall(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.rewrite(t)
	if stale := w.stale(t); len(stale) != 0 {
		t.Fatalf("the nightly pass finds %d stale deals after a rewrite, want none", len(stale))
	}
	w.now = w.now.Add(24 * time.Hour)
	w.rewrite(t)
	if w.lane.calls.Load() != 1 {
		t.Fatalf("a rewrite of an unchanged deal asked the model again: %d calls", w.lane.calls.Load())
	}
	w.mail.ask(w.deal, "A late question.", w.sent.Add(time.Hour))
	if stale := w.stale(t); len(stale) != 1 || stale[0] != w.deal {
		t.Fatalf("the nightly pass finds %v after a new mail, want the deal", stale)
	}
}

func TestAFailedCallIsStampedSoTheFloorCountsItAndTheNightRetries(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.lane.fail.Store(true)
	if _, err := w.rewriter.Rewrite(w.ctx, w.deal); err == nil {
		t.Fatal("a failed model call returned no error, so River would not retry it")
	}
	out := w.rewrite(t)
	if out.RunAgainAt.IsZero() || w.lane.calls.Load() != 1 {
		t.Fatalf("a retry right after a failure: run again at %s after %d calls, want the floor to hold it", out.RunAgainAt, w.lane.calls.Load())
	}
	if stale := w.stale(t); len(stale) != 1 {
		t.Fatalf("the nightly pass finds %d deals after a failed call, want the deal", len(stale))
	}
}

func TestADealWhoseOwnerMayOpenNoneOfItsEvidenceIsLeftToTheRules(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	setAudience := func(audience string) {
		t.Helper()
		w.e.WsExec(t, `UPDATE activity SET audience = $2 WHERE id IN (SELECT activity_id FROM activity_link WHERE deal_id = $1)`, w.deal, audience)
	}
	// The new owner is not on the mail the standing rests on.
	w.e.WsExec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, w.deal, w.e.Rep2)
	setAudience("participants")
	if out := w.rewrite(t); !out.RunAgainAt.IsZero() || w.lane.calls.Load() != 0 {
		t.Fatalf("with no evidence the owner may open: run again at %s after %d calls, want done and no call", out.RunAgainAt, w.lane.calls.Load())
	}
	if again := w.unread(t); len(again) != 1 || again[0] != w.deal {
		t.Fatalf("the nightly pass tries %v again, want the deal, so access given later is noticed", again)
	}
	setAudience("workspace")
	w.rewrite(t)
	if written := scalar[bool](t, w.e, `SELECT text <> '' FROM deal_advice WHERE deal_id = $1`, w.deal); !written || w.lane.calls.Load() != 1 {
		t.Fatalf("once the owner may open the evidence: sentence written is %t after %d calls, want one call that writes it", written, w.lane.calls.Load())
	}
}

func TestASentenceCitingWhatTheReaderMayNotOpenIsNotShown(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.rewrite(t)
	if w.row(t).Sentence.MadeBy != crmcontracts.HomeDealSentenceMadeByModel {
		t.Fatal("the fixture's sentence is not shown, so the refusal below proves nothing")
	}
	// Access changes after the sentence was written: it now cites an activity
	// the reader cannot open. The fingerprint still stands.
	if err := database.WithTx(w.ctx, w.e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(w.ctx, `UPDATE deal_advice SET seen = seen || ARRAY[$2::uuid] WHERE deal_id = $1`, w.deal, ids.NewV7())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := w.row(t).Sentence.MadeBy; got != crmcontracts.HomeDealSentenceMadeByRule {
		t.Fatalf("a sentence citing an activity the reader cannot open is made by %q, want the rules", got)
	}
}

func TestAnIdleHomeAnswers304FromOneStatementAndACapturedMailChangesTheTag(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	svc := compose.NewAttentionService(w.e.Pool, approvals.NewService(w.e.DB()), func() time.Time { return w.now })
	handlers := attention.NewHandlers(svc)
	reader := w.e.As(w.e.Rep1, []ids.UUID{w.e.Team1}, w.x.perms)
	get := func(ctx context.Context, held string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/v1/home/deals", nil).WithContext(ctx)
		if held != "" {
			req.Header.Set("If-None-Match", held)
		}
		rec := httptest.NewRecorder()
		handlers.GetHomeDeals(rec, req)
		return rec
	}
	first := get(reader, "")
	tag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || tag == "" {
		t.Fatalf("the first read answered %d with the tag %q", first.Code, tag)
	}
	database.ForgetInstallationProof(w.e.Pool)
	metered, meter := database.WithStatementMeter(reader)
	idle := get(metered, tag)
	if idle.Code != http.StatusNotModified || idle.Body.Len() != 0 {
		t.Fatalf("an idle Home answered %d with %d bytes, want 304 and none", idle.Code, idle.Body.Len())
	}
	if cost := meter.Cost(); cost.Statements != 1 {
		t.Fatalf("an idle Home cost %d statements, want 1", cost.Statements)
	}
	w.mail.ask(w.deal, "I have one more question.", w.sent.Add(time.Minute))
	if changed := get(reader, tag); changed.Code != http.StatusOK || changed.Header().Get("ETag") == tag {
		t.Fatalf("after a captured mail Home answered %d with the tag %q it already held", changed.Code, changed.Header().Get("ETag"))
	}
}

func (w *homeSentenceWorld) waiting(t *testing.T) int {
	t.Helper()
	return scalar[int](t, w.e, `SELECT count(*) FROM river_job WHERE kind = 'home_advice_rewrite' AND args @> jsonb_build_object('deal_id', $1::text)`, w.deal)
}

func TestAChangeQueuesOneRewriteForTheDealAndABurstIsOneJob(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	queue, err := jobs.NewTxInserter(slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	trigger := compose.NewHomeAdviceTrigger(w.e.Pool, queue, slog.New(slog.DiscardHandler)).WithClock(func() time.Time { return w.now })
	mail := w.mail.ask(w.deal, "A question about the quote.", w.sent.Add(time.Minute))
	captured := func(eventType string, entity ids.UUID) events.Envelope {
		return events.Envelope{
			EventID: ids.NewV7(), Type: eventType, Version: 1, OccurredAt: w.now,
			Entity: events.EntityRef{Type: "activity", ID: entity},
		}
	}
	for range 10 {
		if err := trigger.HandleEvent(w.ctx, captured("activity.captured", mail)); err != nil {
			t.Fatal(err)
		}
	}
	if got := w.waiting(t); got != 1 {
		t.Fatalf("ten events on one deal queued %d rewrites, want 1", got)
	}
	// An event type the table says changes nothing queues nothing.
	if err := trigger.HandleEvent(w.ctx, events.Envelope{
		EventID: ids.NewV7(), Type: "deal_room.updated", Version: 1, OccurredAt: w.now,
		Entity: events.EntityRef{Type: "deal", ID: w.deal},
	}); err != nil {
		t.Fatal(err)
	}
	if got := w.waiting(t); got != 1 {
		t.Fatalf("an event the table does not count changed the queue to %d jobs", got)
	}
}

func TestACapturedMailHasItsSentenceStoredWithinAMinute(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	seat := func(_ context.Context, _ pgx.Tx, owner ids.UUID) (context.Context, bool, error) {
		return w.e.As(owner, []ids.UUID{w.e.Team1}, w.x.perms), true, nil
	}
	w.rewriter = homeadvice.NewRewriter(w.e.Pool, standingsOf{t, w.x}, seat, w.e.Activities, w.lane, func() string { return w.routing }, time.Now)
	capturedAt := time.Now()
	w.mail.ask(w.deal, "Please call me before 11:00 about the quote.", w.sent.Add(time.Minute))
	w.rewrite(t)
	written := scalar[time.Time](t, w.e, `SELECT written_at FROM deal_advice WHERE deal_id = $1`, w.deal)
	if took := written.Sub(capturedAt); took > time.Minute {
		t.Fatalf("the sentence was stored %s after the capture, want under a minute", took)
	}
}
