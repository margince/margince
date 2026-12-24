// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/testdb"
)

// Home and the Worklist read one personal review. A paused first deal gives up
// its place on Home, so it must not keep the top of the Worklist either.
func secondReviewDeal(t *testing.T, re *runnerEnv, stages apptest.SeededStages) {
	t.Helper()

	if status := re.Call(t, http.MethodPost, "/v1/deals", integration.AnyMap{"name": "Birch renewal", "pipeline_id": stages.PipelineID, "stage_id": stages.Open, "source": "manual"}, nil, nil); status != http.StatusCreated {
		t.Fatalf("create second deal returned %d", status)
	}
}

func TestTheWorklistDropsAPausedFirstDealAsHomeDoes(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	setReviewHours(t, re)
	now := time.Date(2026, time.January, 4, 18, 30, 0, 0, time.UTC)
	stages := apptest.DiscoverSeededPipeline(t, re.AppEnv)
	apptest.CreateOpenDeal(t, re.AppEnv, stages)
	secondReviewDeal(t, re, stages)
	// A close date in the past puts both deals in the Worklist's at-risk lane.
	// The create refuses a past date, so it is set in the table.
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE deal SET expected_close_date = $1 WHERE status = 'open'`, clocktest.Now(t).AddDate(0, 0, -3).Format(time.DateOnly)); err != nil {
		t.Fatal(err)
	}
	if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("Home review permission returned %d", status)
	}
	re.brain.Script(`{"final":{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Call about the first deal.","review":""},{"id":"f2","action":"act","why":"Call about the second deal.","review":""}]}}`)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	var before briefapi.HomeDeals
	if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &before); status != http.StatusOK || before.Review == nil || before.Review.First == nil {
		t.Fatalf("Home returned %d with review %+v", status, before.Review)
	}
	first := strings.TrimPrefix(*before.Review.First, "deal:")
	if order, _ := worklistDealOrder(t, re); order[0] != first {
		t.Fatalf("before the pause the Worklist does not lead with the reviewed first deal %s", first)
	}

	until := clocktest.Now(t).AddDate(0, 0, 30).Format(time.DateOnly)
	if status := re.Call(t, http.MethodPatch, "/v1/deals/"+first, integration.AnyMap{"wait_until": until}, nil, nil); status != http.StatusOK {
		t.Fatalf("pausing the first deal returned %d", status)
	}

	var home briefapi.HomeDeals
	if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &home); status != http.StatusOK {
		t.Fatalf("Home returned %d", status)
	}
	homeOrder := make([]string, len(home.Deals))
	for _, row := range home.Deals {
		homeOrder[row.Rank] = row.Id.String()
	}
	if homeOrder[0] == first {
		t.Fatalf("Home still ranks the paused first deal on top: %v", homeOrder)
	}
	if got, decidedBy := worklistDealOrder(t, re); got[0] == first {
		t.Fatalf("the Worklist ranks the paused first deal %s on top (%v, decided by %q) while Home ranks %v", first, got, decidedBy, homeOrder)
	}
}

// worklistDealOrder is the order of the reader's at-risk deal rows on their own
// Worklist, and the comparator that put the top row above the next.
func worklistDealOrder(t *testing.T, re *runnerEnv) ([]string, briefapi.WorklistComparisonComparator) {
	t.Helper()
	var day briefapi.Worklist
	if status := re.Call(t, http.MethodGet, "/v1/worklist?scope=mine&filter=deals_at_risk&limit=50", nil, nil, &day); status != http.StatusOK {
		t.Fatalf("Worklist returned %d", status)
	}
	var order []string
	var decidedBy briefapi.WorklistComparisonComparator
	for _, row := range day.Queue {
		if row.Subject != nil && row.Subject.Type == "deal" {
			if order == nil && row.AboveNext != nil {
				decidedBy = row.AboveNext.Comparator
			}
			order = append(order, row.Subject.Id.String())
		}
	}
	if len(order) != 2 {
		t.Fatalf("want both at-risk deals on the Worklist, got %d rows: %+v", len(order), day.Queue)
	}
	return order, decidedBy
}

func TestHomeReviewRefreshRechecksFactsWithoutRewritingUnchangedAdvice(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	setReviewHours(t, re)
	if got := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, nil); got != http.StatusOK {
		t.Fatalf("grant: %d", got)
	}
	seller := re.asRep(re.sessionUser(t))
	scheduler := sellerday.Scheduler{DB: compose.InstallationDB(re.pool)}
	apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	now := time.Date(2026, 1, 9, 17, 0, 0, 0, time.UTC)
	const answer = `{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Confirm the signing authority.","review":""}]}}`
	tick := func(at time.Time, want time.Time, calls int) {
		t.Helper()
		if err := re.svc.Tick(re.wsCtx, at); err != nil {
			t.Fatal(err)
		}
		var stamp time.Time
		if err := re.Owner.QueryRow(re.wsCtx, "SELECT reviewed_at FROM home_review").Scan(&stamp); err != nil || !stamp.Equal(want) || len(re.brain.Calls()) != calls {
			t.Fatalf("reviewed at %v (%v), %d calls, want %v and %d", stamp, err, len(re.brain.Calls()), want, calls)
		}
	}
	re.brain.Script(answer)
	tick(now, now, 1)
	if err := scheduler.Refresh(seller, now.Add(20*time.Minute)); err != nil {
		t.Fatal(err)
	}
	tick(now.Add(21*time.Minute), now, 1)
	if _, err := re.Owner.Exec(re.wsCtx, "SELECT bump_home_access_version()"); err != nil {
		t.Fatal(err)
	}
	if err := scheduler.Refresh(seller, now.Add(40*time.Minute)); err != nil {
		t.Fatal(err)
	}
	checked := now.Add(41 * time.Minute)
	re.brain.Script(answer)
	tick(checked, checked, 2)
	if err := scheduler.DB.Tx(seller, func(tx pgx.Tx) error {
		saved, err := sellerday.HomeReviewTx(seller, tx, checked)
		if err != nil {
			return err
		}
		if _, visible, err := saved.Result(); err != nil || !visible {
			t.Fatalf("verified review disappeared after access change: %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Kolkata midnight falls at 18:30 UTC.
	if err := scheduler.Refresh(seller, now.Add(89*time.Minute)); err != nil {
		t.Fatal(err)
	}
	re.brain.Script(answer)
	next := now.Add(91 * time.Minute)
	tick(next, next, 3)
}

func TestHomeReviewChangingZonesCannotRefillTheLast24Hours(t *testing.T) {
	t.Parallel()
	var recorder *testdb.StatementRecorder
	re := setupRunnerPool(t, nil, func(cfg *pgxpool.Config) { recorder = testdb.RecordStatements(cfg) })
	deal, first := spendReviewSlots(t, re, false)
	seller := re.asRep(re.sessionUser(t))
	scheduler := sellerday.Scheduler{DB: compose.InstallationDB(re.pool)}
	tick := func(at time.Time) {
		t.Helper()
		if err := re.svc.Tick(re.wsCtx, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := scheduler.Refresh(seller, first.Add(16*time.Hour)); err != nil {
		t.Fatal(err)
	}
	re.brain.Script(reviewAnswer)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	tick(first.Add(16 * time.Hour))
	if status := re.Call(t, http.MethodPut, "/v1/me/timezone", integration.AnyMap{"timezone": "Pacific/Kiritimati", "source": "chosen"}, nil, nil); status != http.StatusOK {
		t.Fatalf("zone: %d", status)
	}
	at := first.Add(17 * time.Hour)
	checkAdvice(t, re, at, lastAdvice, 1)
	readMail := func(now time.Time, want bool) {
		t.Helper()
		recorder.Start()
		tick(now)
		statements, _, _ := recorder.Recorded()
		got := strings.Contains(strings.Join(statements, "\n"), "SELECT waiting.*")
		if got != want {
			t.Fatalf("at %s read waiting mail = %t, want %t (%d statements)", now, got, want, len(statements))
		}
	}
	write := reviewWriter(t, re)
	write("UPDATE deal SET name='Changed' WHERE id=$1", deal)
	readMail(at, false)
	write("SELECT bump_home_access_version()")
	readMail(at.Add(time.Minute), true)
	readMail(at.Add(90*time.Second), false)
	checkAdvice(t, re, at, hiddenAdvice, 1)
	write("SELECT bump_home_access_version()")
	readMail(at.Add(2*time.Minute), true)
	checkWaitingPlanReuse(t, re.pool)
	limit, ok := errors.AsType[*sellerday.RefreshLimit](scheduler.Refresh(seller, at))
	if !ok || limit.RetryAfter != 7*time.Hour {
		t.Fatalf("expected wait for first slot to leave the window, got %+v", limit)
	}
	if err := scheduler.Refresh(seller, first.Add(24*time.Hour)); err != nil {
		t.Fatalf("oldest slot did not expire: %v", err)
	}
}

func TestWebsitePitchLeavesPersonalWorklistAfterReview(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	owner := re.sessionUser(t)
	setReviewHours(t, re)
	const site = "https://www.example.com"
	var form struct {
		Key string `json:"form_key"`
	}
	if status := re.Call(t, "POST", "/v1/web-forms", integration.AnyMap{"name": "Website", "owner_id": owner.String(), "sender": "browser", "allowed_origins": []string{site}}, nil, &form); status != http.StatusCreated {
		t.Fatalf("form: %d", status)
	}
	now := clocktest.Now(t)
	body := integration.AnyMap{"email": "pitch@visitor.example", "message": "Would you buy our software?", "_mrg_ts": fmt.Sprint(now.Add(-20 * time.Second).UnixMilli())}
	if status := re.Call(t, "POST", "/v1/public/forms/"+form.Key, body, map[string]string{"Origin": site, "Accept": "application/json"}, nil); status != http.StatusAccepted {
		t.Fatalf("submission: %d", status)
	}
	check := func(want int) {
		t.Helper()
		var work briefapi.Worklist
		if status := re.Call(t, "GET", "/v1/worklist?scope=mine&view=today&filter=website_inquiries", nil, nil, &work); status != http.StatusOK || len(work.Queue) != want {
			t.Fatalf("want %d inquiries: %d %+v", want, status, work.Queue)
		}
	}
	check(1)
	if status := re.Call(t, "PUT", "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("grant: %d", status)
	}
	re.brain.Script(`{"final":{"first":"","decisions":[{"id":"f1","action":"skip","why":"This is a vendor offer.","review":"","lead_intent":"vendor"}]}}`)
	midnight := time.Date(2026, time.January, 4, 18, 30, 0, 0, time.UTC)
	// The form checks live browser time. Move its receipt to the scheduler's test day.
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET created_at=$1,occurred_at=$1 WHERE source_system='web_form'`, midnight.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := re.svc.Tick(re.wsCtx, midnight); err != nil {
		t.Fatal(err)
	}
	var page commonapi.LeadListResponse
	if status := re.Call(t, "GET", "/v1/leads?lead_flow=inbound", nil, nil, &page); status != http.StatusOK || len(page.Data) != 1 || page.Data[0].LeadIntent == nil || *page.Data[0].LeadIntent != commonapi.LeadIntentVendor || page.Data[0].ReplyDue == nil || *page.Data[0].ReplyDue {
		t.Fatalf("reviewed inquiry: %d %+v (%d calls)", status, page.Data, len(re.brain.Calls()))
	}
	check(0)
}

func checkWaitingPlanReuse(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	var reused bool
	for _, conn := range pool.AcquireAllIdle(t.Context()) {
		defer conn.Release()
		var generic, custom, size int
		err := conn.QueryRow(t.Context(), `SELECT coalesce(max(generic_plans),0), coalesce(sum(custom_plans),0), coalesce(max(octet_length(statement)),0)
 FROM pg_prepared_statements WHERE statement LIKE '%SELECT waiting.*%' AND statement NOT LIKE '%pg_prepared_statements%'`, pgx.QueryExecModeExec).Scan(&generic, &custom, &size)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("waiting statement %d bytes, generic uses %d, custom uses %d", size, generic, custom)
		if custom != 0 {
			t.Errorf("waiting mail used %d custom plans", custom)
		}
		reused = reused || generic >= 2
	}
	if !reused {
		t.Fatal("no connection reused the waiting plan across review checks")
	}
}

func spendReviewSlots(t *testing.T, re *runnerEnv, publish bool) (string, time.Time) {
	t.Helper()
	setReviewHours(t, re)
	if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("grant: %d", status)
	}
	seller := re.asRep(re.sessionUser(t))
	scheduler := sellerday.Scheduler{DB: compose.InstallationDB(re.pool)}
	deal := apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	// Midnight in Kolkata, eight hourly slots on shift and two manual requests.
	first := time.Date(2026, 1, 5, 18, 35, 0, 0, time.UTC)
	tick := func(at time.Time) {
		t.Helper()
		if err := re.svc.Tick(re.wsCtx, at); err != nil {
			t.Fatal(err)
		}
	}
	tick(first)
	for hour := 6; hour <= 15; hour++ {
		at := first.Add(time.Duration(hour) * time.Hour)
		if hour >= 14 {
			if err := scheduler.Refresh(seller, at); err != nil {
				t.Fatal(err)
			}
		}
		if hour == 15 && publish {
			re.brain.Script(reviewAnswer)
			re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
		}
		tick(at)
	}
	return deal, first
}
