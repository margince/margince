// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// Each person who has a deal on Home reads a sentence of the model. Those are
// the deal's owner and the owner of its account. Each sentence is written from
// what its reader may open.

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/homeadvice"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// withAccountOwner files the deal of rep one on an account of rep two, so
// Home lists it for both.
func (w *homeSentenceWorld) withAccountOwner(t *testing.T) {
	t.Helper()
	company := w.e.SeedCompany(t, "An account of rep two", &w.e.Rep2)
	w.e.WsExec(t, `UPDATE deal SET company_id = $2 WHERE id = $1`, w.deal, company)
	if role := w.rowAs(t, w.e.Rep2).ReaderRole; role != crmcontracts.HomeDealRowReaderRoleAccountOwner {
		t.Fatalf("rep two reads the deal as %q, so the fixture does not state the case", role)
	}
}

// keepPrivate leaves an activity to rep one, who captured it.
func (w *homeSentenceWorld) keepPrivate(t *testing.T, activity ids.UUID) {
	t.Helper()
	w.e.WsExec(t, `UPDATE activity SET audience = 'participants', captured_by = $2 WHERE id = $1`, activity, "human:"+w.e.Rep1.String())
}

// sawFor says whether the model was shown the activity for the reader's sentence.
func (w *homeSentenceWorld) sawFor(t *testing.T, reader, activity ids.UUID) bool {
	t.Helper()
	return scalar[bool](t, w.e, `SELECT $3::uuid = ANY(seen) FROM deal_advice WHERE deal_id = $1 AND owner_id = $2`, w.deal, reader, activity)
}

func (w *homeSentenceWorld) wantModelSentence(t *testing.T, who string, reader ids.UUID) {
	t.Helper()
	if got := w.rowAs(t, reader).Sentence; got.MadeBy != crmcontracts.HomeDealSentenceMadeByModel || got.Text == "" {
		t.Fatalf("%s reads %+v, want a sentence of the model", who, got)
	}
}

func TestBothOwnersReadTheModelsSentenceForOneCall(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.withAccountOwner(t)
	w.rewrite(t)
	w.wantModelSentence(t, "the deal's owner", w.e.Rep1)
	w.wantModelSentence(t, "the account's owner", w.e.Rep2)
	if got := w.lane.calls.Load(); got != 1 {
		t.Fatalf("two readers of the same mails in one language cost %d calls, want 1", got)
	}
	if action := w.rowAs(t, w.e.Rep2).Action; action != nil {
		t.Fatalf("the account's owner is offered the action %+v, which is the deal owner's", action)
	}
	if stale := w.stale(t); len(stale) != 0 {
		t.Fatalf("the nightly pass finds %d stale deals after both sentences were written, want none", len(stale))
	}
}

// The nightly pass finds a deal whose owner has a sentence and whose account
// owner has none, as after a change of account owner.
func TestTheNightFindsADealWhoseAccountOwnerHasNoSentence(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.rewrite(t)
	w.withAccountOwner(t)
	if stale := w.stale(t); len(stale) != 1 || stale[0] != w.deal {
		t.Fatalf("the nightly pass finds %v, want the deal", stale)
	}
	// The sentence the owner has was written from the same mails, so no call
	// and no wait for the call floor is needed.
	w.rewrite(t)
	w.wantModelSentence(t, "the new account owner", w.e.Rep2)
	if got := w.lane.calls.Load(); got != 1 {
		t.Fatalf("a second reader of the same mails cost %d calls in all, want 1", got)
	}
}

func TestAColleaguesSentenceIsWrittenWithoutTheMailTheyMayNotOpen(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.withAccountOwner(t)
	private := w.mail.ask(w.deal, "Our budget is fixed at forty thousand. Could you confirm?", w.sent.Add(time.Minute))
	w.keepPrivate(t, private)
	w.x.recompute(t, []ids.UUID{w.deal})
	w.rewrite(t)
	if !w.sawFor(t, w.e.Rep1, private) {
		t.Fatal("the owner's sentence was not written from the private mail, so the fixture does not state the case")
	}
	if w.sawFor(t, w.e.Rep2, private) {
		t.Fatal("the model was shown a mail the account owner may not open for the account owner's sentence")
	}
	w.wantModelSentence(t, "the deal's owner", w.e.Rep1)
	w.wantModelSentence(t, "the account's owner", w.e.Rep2)
}

// Every mail the standing cites is private. The colleague's sentence comes from
// an older mail they may open.
func TestAColleagueWhoMayOpenNoCitedMailGetsASentenceFromTheNewestOneTheyMay(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.withAccountOwner(t)
	open := w.mail.ask(w.deal, "Thank you for the visit and the samples.", w.sent.Add(-72*time.Hour))
	w.e.WsExec(t, `UPDATE activity SET audience = 'participants', captured_by = $2
		WHERE id <> $3 AND id IN (SELECT activity_id FROM activity_link WHERE deal_id = $1)`, w.deal, "human:"+w.e.Rep1.String(), open)
	w.x.recompute(t, []ids.UUID{w.deal})
	// The standing cites only what the colleague may not open.
	w.e.WsExec(t, `UPDATE deal SET standing = jsonb_set(standing, '{evidence}', (
			SELECT jsonb_agg(activity_id) FROM activity_link WHERE deal_id = $1 AND activity_id <> $2))
		WHERE id = $1`, w.deal, open)
	w.rewriter = w.rewriterOn(t, keptStanding{})
	w.rewrite(t)
	if !w.sawFor(t, w.e.Rep2, open) {
		t.Fatal("the account owner's sentence was not written from the mail they may open")
	}
	w.wantModelSentence(t, "the account's owner", w.e.Rep2)
}

func TestEachReadersSentenceIsInTheirOwnLanguage(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.withAccountOwner(t)
	w.e.WsExec(t, `UPDATE app_user SET locale = 'de' WHERE id = $1`, w.e.Rep2)
	w.rewrite(t)
	if got := scalar[string](t, w.e, `SELECT language FROM deal_advice WHERE deal_id = $1 AND owner_id = $2`, w.deal, w.e.Rep2); got != "de" {
		t.Fatalf("the German reader's sentence is written in %q", got)
	}
	if got := w.lane.calls.Load(); got != 2 {
		t.Fatalf("two languages cost %d calls, want one each", got)
	}
	w.wantModelSentence(t, "the English owner", w.e.Rep1)
	w.wantModelSentence(t, "the German account owner", w.e.Rep2)
}

// Home answers 304 while the reader's day version stands, so a new sentence
// has to raise the version of its own reader.
func TestANewSentenceRefreshesTheHomeOfTheAccountOwner(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.withAccountOwner(t)
	w.x.recompute(t, []ids.UUID{w.deal})
	handlers := attention.NewHandlers(compose.NewAttentionService(w.e.Pool, approvals.NewService(w.e.DB()), func() time.Time { return w.now }))
	colleague := w.e.As(w.e.Rep2, []ids.UUID{w.e.Team1}, w.x.perms)
	tag := homeDealsGet(colleague, handlers, "").Header().Get("ETag")
	if idle := homeDealsGet(colleague, handlers, tag); idle.Code != http.StatusNotModified {
		t.Fatalf("an idle Home answered %d, so the refresh below proves nothing", idle.Code)
	}
	w.rewriter = w.rewriterOn(t, keptStanding{})
	w.rewrite(t)
	if after := homeDealsGet(colleague, handlers, tag); after.Code != http.StatusOK || after.Header().Get("ETag") == tag {
		t.Fatalf("after a new sentence the account owner's Home answered %d with the tag it already held", after.Code)
	}
}

// The deal changes hands while the model writes. The event of the handover finds
// the job running and queues nothing, so the run itself asks for the next one.
func TestAHandoverDuringTheCallRunsTheRewriteAgainForTheNewOwner(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.lane.during = func() { w.e.WsExec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, w.deal, w.e.Rep2) }
	out := w.rewrite(t)
	if out.RunAgainAt.IsZero() {
		t.Fatal("the rewrite is done, so the new owner waits for the night")
	}
	w.lane.during = nil
	w.now = w.now.Add(10 * time.Minute)
	w.rewrite(t)
	w.wantModelSentence(t, "the new owner", w.e.Rep2)
}

// A reader who may open nothing keeps the rule sentence and costs no call. The
// night tries again, and finds the access they got since.
func TestAReaderWhoGetsAccessLaterGetsTheirSentence(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.withAccountOwner(t)
	blind, seeing := true, w.x.perms
	none := w.x.perms
	none.Objects = maps.Clone(none.Objects)
	delete(none.Objects, "activity")
	seat := func(_ context.Context, _ pgx.Tx, reader ids.UUID) (context.Context, bool, error) {
		perms := seeing
		if blind && reader == w.e.Rep2 {
			perms = none
		}
		return w.e.As(reader, []ids.UUID{w.e.Team1}, perms), true, nil
	}
	w.rewriter = homeadvice.NewRewriter(w.e.Pool, standingsOf{t, w.x}, seat, w.e.Activities, w.lane, func() string { return w.routing }, func() time.Time { return w.now })
	w.rewrite(t)
	if got := w.rowAs(t, w.e.Rep2).Sentence.MadeBy; got != crmcontracts.HomeDealSentenceMadeByRule || w.lane.calls.Load() != 1 {
		t.Fatalf("a reader with nothing to open reads a sentence made by %q after %d calls, want the rules and the owner's one call", got, w.lane.calls.Load())
	}
	if stale := w.stale(t); len(stale) != 0 {
		t.Fatalf("the reader with nothing to open makes the deal stale: %v", stale)
	}
	var again []ids.UUID
	if err := database.WithTx(w.ctx, w.e.Pool, func(tx pgx.Tx) (err error) {
		again, err = generatedsummary.UnreadDealAdviceTx(w.ctx, tx, ids.Nil, 100)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(again) != 1 || again[0] != w.deal {
		t.Fatalf("the night tries %v again, want the deal", again)
	}
	blind = false
	w.rewrite(t)
	w.wantModelSentence(t, "the reader who got access", w.e.Rep2)
}

func TestANewAccountOwnerQueuesTheRewriteOfTheAccountsDeals(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.withAccountOwner(t)
	company := scalar[ids.UUID](t, w.e, `SELECT company_id FROM deal WHERE id = $1`, w.deal)
	queue, err := jobs.NewTxInserter(slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	trigger := compose.NewHomeAdviceTrigger(w.e.Pool, queue, slog.New(slog.DiscardHandler)).WithClock(func() time.Time { return w.now })
	updated := func(field string) {
		if err := trigger.HandleEvent(w.ctx, events.Envelope{
			EventID: ids.NewV7(), Type: "company.updated", Version: 1, OccurredAt: w.now,
			Entity:  events.EntityRef{Type: "company", ID: company},
			Payload: json.RawMessage(`{"changed_fields":{"` + field + `":{}}}`),
		}); err != nil {
			t.Fatal(err)
		}
	}
	updated("display_name")
	if got := w.waiting(t); got != 0 {
		t.Fatalf("a renamed company queued %d rewrites, want none", got)
	}
	updated("owner_id")
	if got := w.waiting(t); got != 1 {
		t.Fatalf("a new account owner queued %d rewrites, want 1", got)
	}
}
