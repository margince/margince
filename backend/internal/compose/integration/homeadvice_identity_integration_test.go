// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// rowAs is Home's row for the deal as the given seat reads it.
func (w *homeSentenceWorld) rowAs(t *testing.T, user ids.UUID) crmcontracts.HomeDealRow {
	t.Helper()
	svc := compose.NewAttentionService(w.e.Pool, approvals.NewService(w.e.DB()), func() time.Time { return w.now })
	// A sign-in puts the saved language on the principal, so this does too.
	ctx := w.e.As(user, []ids.UUID{w.e.Team1}, w.x.perms)
	actor, _ := principal.Actor(ctx)
	actor.Locale = scalar[string](t, w.e, `SELECT COALESCE(locale, '') FROM app_user WHERE id = $1`, user)
	out, err := svc.HomeDeals(principal.WithActor(ctx, actor))
	if err != nil {
		t.Fatalf("reading Home's deals: %v", err)
	}
	row, ok := homeRowsOf(out)[w.deal]
	if !ok {
		t.Fatal("Home lists no row for the deal")
	}
	return row
}

// A sentence rests on everything the model was shown. A reader who may not
// open one of those mails must not read it, whichever mail the model cited.
func TestASentenceIsHiddenWhenTheReaderLosesAMailTheModelSawButDidNotCite(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	// A colleague's shared mailbox holds the older mail, which the reader may open.
	colleague := newHomeMail(t, w.e, w.e.Rep2)
	older := colleague.ask(w.deal, "Our budget is fixed at forty thousand.", w.sent.Add(30*time.Second))
	w.mail.ask(w.deal, "Could you also send the reference list?", w.sent.Add(time.Minute))
	w.x.recompute(t, []ids.UUID{w.deal})
	w.rewrite(t)
	if w.row(t).Sentence.MadeBy != crmcontracts.HomeDealSentenceMadeByModel {
		t.Fatal("the fixture's sentence is not shown, so the refusal below proves nothing")
	}
	seen := scalar[int](t, w.e, `SELECT cardinality(seen) FROM deal_advice WHERE deal_id = $1`, w.deal)
	cited := scalar[int](t, w.e, `SELECT cardinality(evidence) FROM deal_advice WHERE deal_id = $1`, w.deal)
	if seen < 2 || cited != 1 {
		t.Fatalf("the row keeps %d seen and %d cited activities, want the mails shown and the one cited", seen, cited)
	}
	if !scalar[bool](t, w.e, `SELECT $2::uuid = ANY(seen) AND NOT $2::uuid = ANY(evidence) FROM deal_advice WHERE deal_id = $1`, w.deal, older) {
		t.Fatal("the older mail is not recorded as seen and uncited, so the fixture does not state the case")
	}
	// The model was shown a mail the reader cannot open and cited another one.
	// The standing reader has its own tests for how access is lost. Here the
	// unreadable id goes into the seen list as the row would hold it.
	w.e.WsExec(t, `UPDATE deal_advice SET seen = seen || ARRAY[$2::uuid] WHERE deal_id = $1`, w.deal, ids.NewV7())
	if got := w.row(t).Sentence.MadeBy; got != crmcontracts.HomeDealSentenceMadeByRule {
		t.Fatalf("a sentence whose seen mails the reader cannot all open is made by %q, want the rules", got)
	}
}

// A handover leaves the former owner's row behind, and Home reads only the
// row of the deal's owner as of the read.
func TestAHandoverHidesTheFormerOwnersSentenceAndAStaleRewriteChangesNothing(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.rewrite(t)
	if w.row(t).Sentence.MadeBy != crmcontracts.HomeDealSentenceMadeByModel {
		t.Fatal("the fixture's sentence is not shown, so the handover below proves nothing")
	}
	stale := scalar[string](t, w.e, `SELECT fingerprint FROM deal_advice WHERE deal_id = $1`, w.deal)
	w.e.WsExec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, w.deal, w.e.Rep2)
	if got := w.rowAs(t, w.e.Rep2).Sentence.MadeBy; got != crmcontracts.HomeDealSentenceMadeByRule {
		t.Fatalf("the new owner reads a sentence made by %q on the day of the handover, want the rules", got)
	}
	// The new owner's own sentence is written once the floor has passed.
	w.now = w.now.Add(10 * time.Minute)
	w.rewrite(t)
	if got := scalar[int](t, w.e, `SELECT count(*) FROM deal_advice WHERE deal_id = $1 AND owner_id = $2`, w.deal, w.e.Rep2); got != 1 {
		t.Fatalf("the new owner has %d sentence rows, want 1", got)
	}
	// A rewrite that started for the former owner finishes now. It stores
	// nothing and removes nothing.
	former := generatedsummary.DealAdvice{
		DealID: w.deal, ReaderID: w.e.Rep1, Fingerprint: stale, Language: "en", WrittenAt: w.now,
		Text: "A late sentence.", Evidence: []ids.UUID{}, Seen: []ids.UUID{}, InputKey: "k", RoutingKey: "r",
	}
	standing := func(ctx context.Context) (string, error) {
		return generatedsummary.DealAdviceStanding(stale, w.e.Rep1), nil
	}
	if err := generatedsummary.SaveDealAdvice(w.ctx, w.e.Pool, former, standing); err != nil {
		t.Fatalf("a stale rewrite failed instead of storing nothing: %v", err)
	}
	if got := scalar[int](t, w.e, `SELECT count(*) FROM deal_advice WHERE deal_id = $1 AND owner_id = $2 AND text = 'A late sentence.'`, w.deal, w.e.Rep1); got != 0 {
		t.Fatalf("a stale rewrite stored %d rows for the former owner", got)
	}
	if got := scalar[int](t, w.e, `SELECT count(*) FROM deal_advice WHERE deal_id = $1 AND owner_id = $2`, w.deal, w.e.Rep2); got != 1 {
		t.Fatalf("a stale rewrite left %d rows for the current owner, want the one it had", got)
	}
}

// The prompt, the routing and the owner's language are part of what a
// sentence was written under, so changing one makes it out of date.
func TestAChangeOfRoutingOrLanguageQueuesARewriteAndAnUnchangedInputIsNotAskedAgain(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	w.routing = "route-1"
	w.rewrite(t)
	if len(w.stale(t)) != 0 {
		t.Fatal("the nightly pass finds a deal right after its rewrite")
	}
	w.routing = "route-2"
	if got := w.stale(t); len(got) != 1 {
		t.Fatalf("after a routing change the nightly pass finds %d deals, want 1", len(got))
	}
	w.now = w.now.Add(10 * time.Minute)
	w.rewrite(t)
	if w.lane.calls.Load() != 2 {
		t.Fatalf("a routing change cost %d calls, want a second one", w.lane.calls.Load())
	}
	w.e.WsExec(t, `UPDATE app_user SET locale = 'de' WHERE id = $1`, w.e.Rep1)
	if got := w.stale(t); len(got) != 1 {
		t.Fatalf("after a language change the nightly pass finds %d deals, want 1", len(got))
	}
	// A change the model would not see moves only the fingerprint. The sentence
	// is kept, the model is not asked and Home shows it again.
	w.e.WsExec(t, `UPDATE app_user SET locale = NULL WHERE id = $1`, w.e.Rep1)
	w.e.WsExec(t, `UPDATE activity SET updated_at = updated_at + interval '1 second' WHERE id IN (SELECT activity_id FROM activity_link WHERE deal_id = $1)`, w.deal)
	if w.row(t).Sentence.MadeBy != crmcontracts.HomeDealSentenceMadeByRule {
		t.Skip("the touch did not move the fingerprint, so there is no kept sentence to show")
	}
	w.now = w.now.Add(10 * time.Minute)
	w.rewrite(t)
	if w.lane.calls.Load() != 2 {
		t.Fatalf("an input the model saw before cost %d calls in all, want 2", w.lane.calls.Load())
	}
	if w.row(t).Sentence.MadeBy != crmcontracts.HomeDealSentenceMadeByModel {
		t.Fatal("the kept sentence is not shown again")
	}
}

// One floor per deal. A model call by the deal card holds the Home rewrite
// off. The rewrite's own call is then what the card counts.
func TestACallByTheDealCardHoldsTheHomeRewriteOffForTheFloor(t *testing.T) {
	t.Parallel()
	w := newHomeSentenceWorld(t)
	cardCall := w.now.Add(-time.Minute)
	if err := database.WithTx(w.ctx, w.e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(w.ctx, `INSERT INTO generated_summary (user_id, kind, deal_id, fingerprint, generated_at, generated_by, payload)
			VALUES ($1, 'deal_status_card', $2, 'card', $3, 'model', '{}')`, w.e.Rep1, w.deal, cardCall)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	out := w.rewrite(t)
	if w.lane.calls.Load() != 0 || !out.RunAgainAt.Equal(cardCall.Add(5*time.Minute)) {
		t.Fatalf("after a card call a minute ago: %d calls and run again at %s, want none and the card's floor", w.lane.calls.Load(), out.RunAgainAt)
	}
	w.now = out.RunAgainAt
	w.rewrite(t)
	var last time.Time
	if err := database.WithTx(w.ctx, w.e.Pool, func(tx pgx.Tx) (err error) {
		last, _, err = generatedsummary.LastModelCallTx(w.ctx, tx, w.deal)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if w.lane.calls.Load() != 1 || !last.Equal(w.now.UTC()) {
		t.Fatalf("after the floor: %d calls and the deal's last call at %s, want one call made now", w.lane.calls.Load(), last)
	}
}
