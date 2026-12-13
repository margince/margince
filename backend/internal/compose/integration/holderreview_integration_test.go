// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// A newer exchange on an open deal that the deal owner may not open has a
// holder. The holder is asked once to share it or to say it is not about the
// deal. The pass is the recompute of the deal's standing. Every capture,
// share, relink, decline and closing already queues it.

import (
	"context"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/dealstanding"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	hiddenSubject = "Confidential pricing for the Q3 renewal"
	hiddenBody    = "our walk-away number is 41000"
	hiddenSender  = "dana.buyer@counterparty.example"
	reviewSource  = "holder_review"
)

type holderReviewEnv struct {
	e        *integration.Env
	passes   *dealstanding.Passes
	system   context.Context
	deal     ids.UUID
	pipeline ids.PipelineID
	open     ids.StageID
	won      ids.StageID
	contact  ids.UUID
	now      time.Time
	unseated map[ids.UUID]bool
}

func newHolderReviewEnv(t *testing.T, owner func(*integration.Env) ids.UUID) *holderReviewEnv {
	t.Helper()
	e := integration.Setup(t)
	now := clocktest.Now(t).UTC()
	unseated := map[ids.UUID]bool{}
	seat := func(_ context.Context, _ pgx.Tx, user ids.UUID) (context.Context, bool, error) {
		if unseated[user] {
			return nil, false, nil
		}
		return e.As(user, []ids.UUID{e.Team1}, integration.AccountRepPerms), true, nil
	}
	svc := dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()), func() time.Time { return now })
	stored := dealstatus.NewStoredStandings(svc, e.Deals, seat)
	reviews := dealstanding.NewHolderReviews(seat, e.Deals, e.Deals, e.Activities)
	pipeline, open, won := integration.DealFixture(t, e)
	ownerID := owner(e)
	deal := e.SeedDeal(t, "Renewal", pipeline, open, &ownerID)
	return &holderReviewEnv{
		e: e, deal: deal, pipeline: pipeline, open: open, won: won, now: now, unseated: unseated,
		contact: e.SeedContact(t, "Dana Buyer", &ownerID),
		system:  principal.SystemActing(e.Admin(), "system:deal-standing"),
		passes:  dealstanding.NewPasses(e.Pool, stored, e.Deals, slog.New(slog.NewTextHandler(io.Discard, nil))).WithHolderReviews(reviews).WithClock(func() time.Time { return now }),
	}
}

func (h *holderReviewEnv) recompute(t *testing.T) {
	t.Helper()
	if _, err := h.passes.Recompute(h.system, []ids.UUID{h.deal}); err != nil {
		t.Fatalf("recomputing the deal: %v", err)
	}
}

// capture files a mail on the deal the way a mailbox import does. Each holder
// gets one import row, and the first holder's mailbox holds the mail back.
func (h *holderReviewEnv) capture(t *testing.T, thread string, ago time.Duration, holders ...ids.UUID) ids.ActivityID {
	t.Helper()
	at := h.now.Add(-ago)
	logged, _, err := h.e.Activities.LogActivity(h.e.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: new(hiddenSubject), Body: new(hiddenBody), Direction: new("inbound"), OccurredAt: &at,
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: h.contact}, {EntityType: "deal", EntityID: h.deal}},
	})
	if err != nil {
		t.Fatalf("filing the mail: %v", err)
	}
	mail := ids.From[ids.ActivityKind](ids.UUID(logged.Id))
	h.e.WsExec(t, `UPDATE activity SET thread_key = $2 WHERE id = $1`, mail, thread)
	for i, holder := range holders {
		posture := "held"
		if i > 0 {
			posture = "shared"
		}
		h.e.WsExec(t, `INSERT INTO capture_import (activity_id, user_id, posture_at_import, imported_at)
			VALUES ($1, $2, $3, now() + $4 * interval '1 second')`, mail, holder, posture, i)
	}
	if err := database.WithTx(h.system, h.e.Pool, func(tx pgx.Tx) error {
		return activities.RecomputeAudienceTx(h.system, tx, mail)
	}); err != nil {
		t.Fatalf("deriving the audience: %v", err)
	}
	return mail
}

func (h *holderReviewEnv) tasks(t *testing.T, state string) int {
	t.Helper()
	open := map[string]string{"open": "NOT is_done AND archived_at IS NULL", "settled": "is_done", "all": "true"}[state]
	return h.e.WsCount(t, `SELECT count(*) FROM activity WHERE source_system = $1 AND kind = 'task' AND `+open, reviewSource)
}

func TestAHiddenDealMailOpensOneReviewForItsHolderThatShowsTheOwnerNothing(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	mail := h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)

	if h.tasks(t, "open") != 1 {
		t.Fatalf("the holder has %d open reviews, want one", h.tasks(t, "open"))
	}
	task, err := ids.Parse(h.e.WsScalar(t, `SELECT id::text FROM activity WHERE source_system = $1 AND kind = 'task'`, reviewSource))
	if err != nil {
		t.Fatal(err)
	}
	if got := h.e.WsScalar(t, `SELECT assignee_id::text FROM activity WHERE id = $1`, task); got != h.e.Rep2.String() {
		t.Errorf("the review is assigned to %s, want the holder %s", got, h.e.Rep2)
	}
	if got := h.e.WsScalar(t, `SELECT source_activity_id::text FROM activity WHERE id = $1`, task); got != mail.UUID.String() {
		t.Errorf("the review names source %s, want the held mail", got)
	}

	owner := h.e.As(h.e.Rep1, []ids.UUID{h.e.Team1}, integration.AccountRepPerms)
	seen, err := h.e.Activities.GetActivity(owner, ids.From[ids.ActivityKind](task), storekit.LiveOnly)
	if err == nil && (seen.ContentState == nil || *seen.ContentState != crmcontracts.ActivityContentStateWithheld || (seen.Subject != nil && *seen.Subject != "")) {
		t.Errorf("the deal owner reads the holder's review task as %+v, want it withheld with no subject", seen)
	}
	for _, leaked := range []string{hiddenSubject, hiddenBody, hiddenSender, "Confidential", "walk-away"} {
		everything := h.e.WsScalar(t, `SELECT coalesce(string_agg(x, ' '), '') FROM (
			SELECT subject || ' ' || coalesce(body, '') || ' ' || coalesce(system_text::text, '') AS x FROM activity WHERE id = $1
			UNION ALL SELECT coalesce(before::text, '') || coalesce(after::text, '') || coalesce(evidence::text, '') FROM audit_log WHERE entity_id = $1
			UNION ALL SELECT envelope::text FROM event_outbox WHERE envelope::text LIKE '%' || $1::text || '%') s`, task)
		if strings.Contains(everything, leaked) {
			t.Errorf("the review, its audit rows or its events carry %q", leaked)
		}
	}
	if got := h.e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_id = $1 AND action = 'create'`, task); got != 1 {
		t.Errorf("the review has %d create audit rows, want one", got)
	}
	if got := h.e.WsCount(t, `SELECT count(*) FROM event_outbox WHERE envelope::text LIKE '%' || $1::text || '%'`, task); got == 0 {
		t.Error("the review left no event in the outbox")
	}
}

func TestCaptureRunningTwiceOpensTheReviewOnce(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)
	h.recompute(t)
	if h.tasks(t, "all") != 1 {
		t.Errorf("two runs opened %d reviews, want one", h.tasks(t, "all"))
	}
}

func TestAMailItsHolderHoldsWhoOwnsTheDealOpensNoReview(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep2 })
	h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)
	if h.tasks(t, "all") != 0 {
		t.Errorf("a deal owner reading their own held mail got %d reviews, want none", h.tasks(t, "all"))
	}
}

func TestAnOlderHiddenMailBehindANewerReadableOneOpensNoReview(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	h.capture(t, "thread-a", 48*time.Hour, h.e.Rep2)
	newer := h.now.Add(-time.Hour)
	if _, _, err := h.e.Activities.LogActivity(h.e.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: new("Open question"), Body: new("shared"), Direction: new("inbound"), OccurredAt: &newer,
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: h.contact}, {EntityType: "deal", EntityID: h.deal}},
	}); err != nil {
		t.Fatal(err)
	}
	h.recompute(t)
	if h.tasks(t, "all") != 0 {
		t.Errorf("a hidden mail older than the newest readable one got %d reviews, want none", h.tasks(t, "all"))
	}
}

func TestAHolderWhoWasDeactivatedIsNeverAskedAndTheNextHolderIs(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	mail := h.capture(t, "thread-a", time.Hour, h.e.Rep2, h.e.Rep3)
	h.recompute(t)
	if got := h.e.WsScalar(t, `SELECT assignee_id::text FROM activity WHERE source_system = $1`, reviewSource); got != h.e.Rep2.String() {
		t.Fatalf("with two holders the review went to %s, want the one whose mailbox holds the mail back", got)
	}

	h.e.WsExec(t, `UPDATE app_user SET archived_at = now() WHERE id = $1`, h.e.Rep2)
	h.recompute(t)
	if n := h.e.WsCount(t, `SELECT count(*) FROM activity WHERE source_system = $1 AND NOT is_done AND assignee_id = $2`, reviewSource, h.e.Rep2); n != 0 {
		t.Errorf("the deactivated holder still has %d open reviews", n)
	}
	if h.tasks(t, "settled") != 1 {
		t.Errorf("the deactivated holder's review is not settled: %d settled", h.tasks(t, "settled"))
	}
	// Whoever holds the review now may open the mail.
	rows := h.e.WsScalar(t, `SELECT coalesce(string_agg(assignee_id::text, ','), '') FROM activity WHERE source_system = $1 AND NOT is_done`, reviewSource)
	for _, assignee := range strings.Split(rows, ",") {
		if assignee == "" {
			continue
		}
		seat, err := ids.Parse(assignee)
		if err != nil {
			t.Fatal(err)
		}
		var may bool
		if err := database.WithTx(h.system, h.e.Pool, func(tx pgx.Tx) error {
			nobody := ids.Nil
			var err error
			may, err = auth.SeatMayHoldPrivateWorkTx(h.system, tx, mail.UUID, &nobody, seat)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if !may {
			t.Errorf("the review went to %s, who cannot open the mail", assignee)
		}
	}
}

func TestAHolderWhoIsTheOnlyOneAndWasDeactivatedGetsNoReview(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.e.WsExec(t, `UPDATE app_user SET archived_at = now() WHERE id = $1`, h.e.Rep2)
	h.recompute(t)
	if h.tasks(t, "all") != 0 {
		t.Errorf("a mail whose only holder was deactivated got %d reviews, want none", h.tasks(t, "all"))
	}
}

func TestTheReviewIsSettledWhenTheHolderSharesTheMail(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)

	holder := h.e.As(h.e.Rep2, []ids.UUID{h.e.Team1}, integration.AccountRepPerms)
	if _, err := compose.NewThreadAudienceSetter(h.e.Pool).Decide(integration.OnSeat(holder, principal.SeatFull), "thread-a", true); err != nil {
		t.Fatalf("the holder sharing the thread: %v", err)
	}
	h.recompute(t)
	if h.tasks(t, "open") != 0 || h.tasks(t, "settled") != 1 {
		t.Errorf("after the share the holder has %d open and %d settled reviews, want 0 and 1", h.tasks(t, "open"), h.tasks(t, "settled"))
	}
	h.recompute(t)
	if h.tasks(t, "all") != 1 {
		t.Errorf("a recompute after the share left %d reviews, want the settled one only", h.tasks(t, "all"))
	}
}

func TestTheReviewIsSettledWhenTheHolderSaysTheMailIsNotAboutTheDeal(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	mail := h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)

	holder := h.e.As(h.e.Rep2, []ids.UUID{h.e.Team1}, integration.AccountRepPerms)
	if _, err := h.e.Activities.DeclineDeal(holder, mail, &h.deal); err != nil {
		t.Fatalf("the holder saying the mail is not about the deal: %v", err)
	}
	h.recompute(t)
	if h.tasks(t, "open") != 0 || h.tasks(t, "settled") != 1 {
		t.Errorf("after the decline the holder has %d open and %d settled reviews, want 0 and 1", h.tasks(t, "open"), h.tasks(t, "settled"))
	}
}

func TestTheReviewIsSettledWhenTheMailIsUnlinkedFromTheDeal(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	mail := h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)

	holdersDeal := h.e.SeedDeal(t, "Holder's own deal", h.pipeline, h.open, &h.e.Rep2)
	if _, err := h.e.Activities.RelinkActivity(h.e.Admin(), mail, activities.RelinkActivityInput{
		EntityType: "deal", EntityID: holdersDeal, ReplaceExistingOfType: true,
	}); err != nil {
		t.Fatalf("moving the mail to another deal: %v", err)
	}
	if got := h.e.WsCount(t, `SELECT count(*) FROM activity_link WHERE activity_id = $1 AND deal_id = $2`, mail, h.deal); got != 0 {
		t.Fatalf("the mail is still linked to the deal it was moved off")
	}
	h.recompute(t)
	if h.tasks(t, "open") != 0 || h.tasks(t, "settled") != 1 {
		t.Errorf("after the unlink the holder has %d open and %d settled reviews, want 0 and 1", h.tasks(t, "open"), h.tasks(t, "settled"))
	}
}

func TestTheReviewIsSettledWhenTheDealCloses(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)

	if _, err := h.e.Deals.AdvanceDeal(h.e.Admin(), ids.From[ids.DealKind](h.deal), deals.AdvanceDealInput{
		ToStageID: h.won, WonWithoutContractReason: integration.WonByImport(),
	}); err != nil {
		t.Fatalf("winning the deal: %v", err)
	}
	h.recompute(t)
	if h.tasks(t, "open") != 0 || h.tasks(t, "settled") != 1 {
		t.Errorf("after the deal closed the holder has %d open and %d settled reviews, want 0 and 1", h.tasks(t, "open"), h.tasks(t, "settled"))
	}
}

func TestTheWorkspaceCountsTheReviewsItOpenedAndSettled(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	h.capture(t, "thread-a", time.Hour, h.e.Rep2)
	h.recompute(t)
	var open, settled int64
	if err := database.WithTx(h.system, h.e.Pool, func(tx pgx.Tx) error {
		var err error
		open, settled, err = activities.HolderReviewCounts(h.system, tx)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if open != 1 || settled != 0 {
		t.Errorf("the workspace counts %d open and %d settled reviews, want 1 and 0", open, settled)
	}
}

func TestTheHomeRowNamesTheColleagueAskedAboutAHiddenMail(t *testing.T) {
	t.Parallel()
	h := newHolderReviewEnv(t, func(e *integration.Env) ids.UUID { return e.Rep1 })
	h.capture(t, "thread-home", time.Hour, h.e.Rep2, h.e.Rep3)
	holder := func() *crmcontracts.HomeColleagueHolder {
		t.Helper()
		row, ok := homeRowsOf(homeDealsAt(t, h.e, integration.AccountRepPerms, h.now))[h.deal]
		if !ok {
			t.Fatal("the owner's deal is not on Home")
		}
		if row.Colleague == nil {
			return nil
		}
		return row.Colleague.Holder
	}
	h.recompute(t)
	asked := h.e.WsScalar(t, `SELECT assignee_id::text FROM activity WHERE source_system = $1 AND NOT is_done`, reviewSource)
	got := holder()
	if got == nil || ids.UUID(got.By.Id).String() != asked {
		t.Fatalf("the row names %+v, want the colleague who was asked, %s", got, asked)
	}
	if want := h.now.Add(-time.Hour); got.At.Sub(want).Abs() > time.Second {
		t.Errorf("the mail arrived at %s on the row, want %s", got.At, want)
	}
	h.e.WsExec(t, `UPDATE deal SET status = 'won', closed_at = now() WHERE id = $1`, h.deal)
	h.recompute(t)
	if n := h.tasks(t, "open"); n != 0 {
		t.Fatalf("%d reviews stay open on a closed deal", n)
	}
	h.e.WsExec(t, `UPDATE deal SET status = 'open', closed_at = NULL WHERE id = $1`, h.deal)
	if got := holder(); got != nil {
		t.Errorf("the row still names %+v after the review was settled", got)
	}
}
