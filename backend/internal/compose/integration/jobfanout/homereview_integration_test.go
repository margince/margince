// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestHomeReviewFollowsThePersonalGrantDayAndChanges(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	withoutProvider := re.svc
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	seller := re.asRep(re.sessionUser(t))
	setReviewHours(t, re)
	now := time.Date(2026, time.January, 4, 18, 30, 0, 0, time.UTC) // Monday midnight in Kolkata.
	tick := func() {
		t.Helper()
		if err := re.svc.Tick(re.wsCtx, now); err != nil {
			t.Fatal(err)
		}
	}
	grant := func(allow bool) {
		t.Helper()
		if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": allow}, nil, nil); status != http.StatusOK {
			t.Fatalf("Home review permission returned %d", status)
		}
	}
	read := func(ctx context.Context, want bool) homereview.Result {
		t.Helper()
		var got homereview.Result
		var found bool
		err := database.WithTx(ctx, re.pool, func(tx pgx.Tx) error {
			review, err := sellerday.HomeReviewTx(ctx, tx, now)
			if err != nil {
				return err
			}
			got, found, err = review.Result()
			return err
		})
		if err != nil || found != want {
			t.Fatalf("Home available %t, want %t at %s: %v", found, want, now, err)
		}
		return got
	}
	reader, err := compose.IdentityService(re.pool).AuthenticateAgentByID(re.wsCtx, re.passportID)
	if err != nil {
		t.Fatal(err)
	}
	service := compose.NewAttentionService(re.pool, approvals.NewService(compose.InstallationDB(re.pool)), func() time.Time { return now })
	home := func(want bool, last string) string {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(principal.WithActor(re.wsCtx, reader.Principal()), http.MethodGet, "/v1/home/deals", nil)
		if last != "" {
			req.Header.Set("If-None-Match", last)
		}
		attention.NewHandlers(service).GetHomeDeals(w, req)
		var result crmcontracts.HomeDeals
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Review == nil || w.Header().Get("ETag") == "" {
			t.Fatalf("expected versioned Home with review, got %d: %.200s", w.Code, w.Body.String())
		}
		if (result.Review.AsOf != nil) != want || (result.Review.First != nil) != want {
			t.Fatalf("Home review %+v, want first %t", result.Review, want)
		}
		if want && (len(result.Deals) != 1 || result.Deals[0].WinProbability == nil || result.Review.Decisions[0].Headline == nil || *result.Review.Decisions[0].Headline != "Check on the next call.") {
			t.Fatalf("missing reviewed facts: %+v", result.Review)
		}
		return w.Header().Get("ETag")
	}
	tick()
	read(seller, false)
	grant(true)
	tick()
	initial := read(seller, true)
	if initial.Day != "2026-01-05" || len(initial.Decisions) != 0 {
		t.Fatal("empty portfolio produced work")
	}
	deal := apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	read(seller, false)
	const answer = `{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Check on the next call.\nConfirm the date internally.","review":""}]}}`
	now = now.Add(5*time.Hour + 29*time.Minute)
	tick()
	read(seller, false)
	now = now.Add(time.Minute)
	if err := withoutProvider.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	now = now.Add(59 * time.Minute)
	tick()
	read(seller, false)
	now = now.Add(time.Minute)
	re.brain.Script(`{"tool":"read_record","args":{"record_type":"deal","id":"r1"}}`, answer, answer)
	tick()
	current := read(seller, true)
	if len(current.Reads) != 1 || len(current.Decisions) != 1 || current.Decisions[0].ID != "deal:"+deal {
		t.Fatalf("work after create: %+v", current)
	}
	read(re.asRep(re.colleague(t, "other@example.test")), false)
	home(true, "")
	count := len(re.brain.Calls())
	tick()
	if read(seller, true).Revision != current.Revision || len(re.brain.Calls()) != count {
		t.Fatal("unchanged tick repeated the assessment")
	}
	// Check both between updates and when the next slot is available.
	other := re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	for _, delay := range []time.Duration{0, time.Hour} {
		now = now.Add(delay)
		if _, err := re.Owner.Exec(re.wsCtx, `SELECT bump_home_day_version_all()`); err != nil {
			t.Fatal(err)
		}
		stale := home(true, "")
		if prior := read(seller, true); !prior.At.Equal(current.At) || prior.Decisions[0].Why != current.Decisions[0].Why {
			t.Fatal("pending refresh lost the last advice")
		}
		tickReviewWorkers(t, re, other, now)
		home(true, stale)
		if len(re.brain.Calls()) != count || read(seller, true).Revision != current.Revision {
			t.Fatal("unrelated change repeated inference")
		}
	}
	if _, err := re.Owner.Exec(re.wsCtx, `SELECT bump_home_access_version()`); err != nil {
		t.Fatal(err)
	}
	read(seller, false)
	tickReviewWorkers(t, re, other, now)
	if restored := read(seller, true); !restored.At.Equal(current.At) || restored.Revision != current.Revision || len(re.brain.Calls()) != count {
		t.Fatal("rechecking unchanged access replaced the last review")
	}
	home(true, "")
	var jobs int
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT count(*) FROM runner_job WHERE agent_spec='home_review'`).Scan(&jobs); err != nil || jobs != 3 {
		t.Fatalf("unrelated changes consumed review slots: jobs=%d, want kickoff, failed attempt and retry: %v", jobs, err)
	}
	now = now.AddDate(0, 0, 1)
	if read(seller, true).Day != current.Day {
		t.Fatal("last advice disappeared before the new day was reviewed")
	}
	tick()
	if read(seller, true).Day == current.Day {
		t.Fatal("next morning kept yesterday's result")
	}
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE deal SET owner_id=NULL WHERE id=$1`, deal); err != nil {
		t.Fatal(err)
	}
	read(seller, false)
	home(false, "")
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE passport SET created_at=now()-interval '2 days',expires_at=now()-interval '1 day'
  WHERE id=(SELECT passport_id FROM agent_standing_grant WHERE agent_spec='home_review')`); err != nil {
		t.Fatal(err)
	}
	read(seller, false)
	home(false, "")
	var retained bool
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT EXISTS (SELECT FROM home_review)`).Scan(&retained); err != nil || retained {
		t.Fatalf("expired review retained: %t, %v", retained, err)
	}
	grant(false)
	read(seller, false)
	tick()
	read(seller, false)
}

func setReviewHours(t *testing.T, re *runnerEnv) {
	t.Helper()
	if status := re.Call(t, http.MethodPut, "/v1/me/timezone", integration.AnyMap{"timezone": "Asia/Kolkata", "source": "chosen"}, nil, nil); status != http.StatusOK {
		t.Fatalf("timezone: %d", status)
	}
	hours := integration.AnyMap{"start_time": "05:30", "end_time": "21:30", "days": []int{1, 2, 3, 4, 5}}
	if status := re.Call(t, http.MethodPut, "/v1/me/working-hours", hours, nil, nil); status != http.StatusOK {
		t.Fatalf("working hours: %d", status)
	}
}

func TestHomeReviewLimitsAttemptsAcrossWorkersFailuresAndRenewal(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	setReviewHours(t, re)
	grant := func(allow bool) {
		t.Helper()
		if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": allow}, nil, nil); status != http.StatusOK {
			t.Fatalf("permission: %d", status)
		}
	}
	grant(true)
	apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	other := re.newService(re.scriptedPath)
	assertJobs := func(want int) {
		t.Helper()
		var jobs, failed int
		err := re.Owner.QueryRow(re.wsCtx, `SELECT count(*), count(*) FILTER (WHERE status='failed') FROM runner_job WHERE agent_spec='home_review'`).Scan(&jobs, &failed)
		if err != nil || jobs != want || failed != want {
			t.Fatalf("jobs %d, failed %d, want %d, err %v", jobs, failed, want, err)
		}
	}
	// First grant mid-shift uses the first hourly slot. Neither a restart nor replacing
	// the credential makes an extra slot when the provider is unavailable.
	now := time.Date(2026, 1, 5, 0, 25, 0, 0, time.UTC)
	tickReviewWorkers(t, re, other, now)
	assertJobs(1)
	grant(false)
	grant(true)
	tickReviewWorkers(t, re, other, now.Add(59*time.Minute))
	assertJobs(1)
	for i := 1; i <= 10; i++ {
		tickReviewWorkers(t, re, other, now.Add(time.Duration(i)*time.Hour))
		assertJobs(min(1+i, 8))
	}
	// Saturday has only the night review, even if the worker woke up late.
	saturday := time.Date(2026, 1, 9, 18, 33, 0, 0, time.UTC)
	tickReviewWorkers(t, re, other, saturday)
	tickReviewWorkers(t, re, other, saturday.Add(8*time.Hour))
	assertJobs(9)
}

func tickReviewWorkers(t *testing.T, re *runnerEnv, other *compose.RunnerService, now time.Time) {
	t.Helper()
	done := make(chan error, 2)
	for _, service := range []*compose.RunnerService{re.svc, other} {
		go func() { done <- service.Tick(re.wsCtx, now) }()
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

func TestHomeReviewSharesLeadAdviceAndReusesItAcrossDays(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	owner := re.sessionUser(t)
	setReviewHours(t, re)
	now := time.Date(2026, time.January, 4, 18, 30, 0, 0, time.UTC)
	call := func(method, path string, body, out any, want int) {
		t.Helper()
		if status := re.Call(t, method, "/v1/"+path, body, nil, out); status != want {
			t.Fatalf("%s %s returned %d", method, path, status)
		}
	}
	var lead struct{ ID string }
	call(http.MethodPost, "leads", integration.AnyMap{"owner_id": owner.String(), "source": "manual", "email": "buyer@acre.test", "full_name": "Casey Lane"}, &lead, http.StatusCreated)
	note := func(subject string) {
		t.Helper()
		var saved struct{ ID string }
		call(http.MethodPost, "activities", integration.AnyMap{"kind": "note", "subject": subject, "body": subject, "occurred_at": now.Add(-time.Hour).Format(time.RFC3339), "source": "manual", "links": []integration.AnyMap{{"entity_type": "lead", "entity_id": lead.ID}}}, &saved, http.StatusCreated)
		// The scheduler runs on a fixed clock while capture uses the database clock.
		if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET created_at=occurred_at WHERE id=$1`, saved.ID); err != nil {
			t.Fatal(err)
		}
	}
	note("Casey asked about delivery dates.")
	grant := func(active bool) {
		call(http.MethodPut, "me/agent-grants/home_review", integration.AnyMap{"granted": active}, nil, http.StatusOK)
	}
	grant(true)
	tick := func() {
		t.Helper()
		if err := re.svc.Tick(re.wsCtx, now); err != nil {
			t.Fatal(err)
		}
	}
	const advice = "Check delivery dates for Casey."
	re.brain.Script(`{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"` + advice + `","review":"","lead_intent":"prospect"}]}}`)
	tick()
	check := func(want string) {
		t.Helper()
		var item crmcontracts.Lead
		call(http.MethodGet, "leads/"+lead.ID, nil, &item, http.StatusOK)
		var page crmcontracts.LeadListResponse
		call(http.MethodGet, "leads?owner_id="+owner.String(), nil, &page, http.StatusOK)
		if len(page.Data) != 1 {
			t.Fatalf("got %d leads", len(page.Data))
		}
		for _, l := range []crmcontracts.Lead{item, page.Data[0]} {
			if want == advice && (l.LeadIntent == nil || *l.LeadIntent != crmcontracts.LeadIntentProspect) || want == "" && l.LeadIntent != nil {
				t.Fatal("the intent did not follow the personal review grant")
			}
			if l.AssessmentStatus == nil || (want == "" && l.AssessmentReason != nil) || (want != "" && (l.AssessmentReason == nil || *l.AssessmentReason != want)) {
				t.Fatalf("wrong lead assessment for %q: %v", want, l.AssessmentReason)
			}
		}
	}
	check(advice)
	var home crmcontracts.HomeDeals
	call(http.MethodGet, "home/deals", nil, &home, http.StatusOK)
	if len(home.Leads.Rows) != 1 || home.Leads.Rows[0].LeadIntent == nil || *home.Leads.Rows[0].LeadIntent != crmcontracts.LeadIntentProspect || home.Leads.Rows[0].AssessmentReason == nil || *home.Leads.Rows[0].AssessmentReason != advice {
		t.Fatalf("Home lead rows %+v", home.Leads)
	}
	calls := len(re.brain.Calls())
	now = now.AddDate(0, 0, 1)
	tick()
	check(advice)
	if len(re.brain.Calls()) != calls {
		t.Fatal("unchanged lead reached model again")
	}
	now = now.Add(6 * time.Hour)
	note("Casey needs a revised quote.")
	re.brain.Script(`{"final":{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Send Casey the revision.","review":""}]}}`)
	tick()
	check("Send Casey the revision.")
	grant(false)
	check("")
}

// A lead that is no contact yet answers our mail by a reply filed under the
// lead alone. The review then reads our mail as answered, never as waiting.
func TestHomeReviewReadsALeadsReplyAsTheAnswerToOurMail(t *testing.T) {
	t.Parallel()
	for name, replied := range map[string]bool{"unanswered": false, "answered": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			payload := reviewPayloadAfterLeadMail(t, replied)
			// The goal text also says "no reply visible", so read the sent fact's own line.
			if waiting := strings.Contains(payload, "; no reply visible:"); waiting == replied {
				t.Errorf("%s mail to a lead: the review reads it as waiting = %t", name, waiting)
			}
		})
	}
}

// reviewPayloadAfterLeadMail seeds the reader's mail to a lead, four days
// before the first review, and the lead's reply on its thread when replied.
// It returns what the first review sent the model.
func reviewPayloadAfterLeadMail(t *testing.T, replied bool) string {
	t.Helper()
	re := setupReviewer(t)
	owner := re.sessionUser(t)
	var lead struct{ ID string }
	if status := re.Call(t, http.MethodPost, "/v1/leads", integration.AnyMap{"owner_id": owner.String(), "source": "manual", "email": "lead@acre.test", "full_name": "Casey Lane"}, nil, &lead); status != http.StatusCreated {
		t.Fatalf("creating the lead returned %d", status)
	}
	thread := "thread-" + lead.ID
	re.seedMail(t, "lead", lead.ID, "outbound", thread, reviewDay.AddDate(0, 0, -4), mailParty{role: "from", seat: &owner})
	if replied {
		address := "lead@acre.test"
		re.seedMail(t, "lead", lead.ID, "inbound", thread, reviewDay.AddDate(0, 0, -2), mailParty{role: "from", address: &address})
	}
	return re.firstReviewPayload(t)
}

// Mail between two members of the team is filed on the deal. It is no exchange
// with the buyer, and the review never reads it as our last mail to them.
func TestHomeReviewReadsMailBetweenColleaguesAsInternal(t *testing.T) {
	t.Parallel()
	re := setupReviewer(t)
	owner := re.sessionUser(t)
	deal := apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	colleague := re.colleague(t, "colleague@example.test")
	re.seedMail(t, "deal", deal, "outbound", "thread-"+deal, reviewDay.AddDate(0, 0, -2),
		mailParty{role: "from", seat: &owner}, mailParty{role: "to", seat: &colleague})
	payload := re.firstReviewPayload(t)
	if !strings.Contains(payload, "INTERNAL 2026-") || !strings.Contains(payload, ", sent none in the last 25 entries") {
		t.Errorf("a mail to a colleague read as our last mail to the buyer: %s", payload)
	}
}

// A task about a deal the seller lost says so. The review then never sends the
// seller to prepare work for a buyer who said no.
func TestHomeReviewTellsATaskItsDealWasLost(t *testing.T) {
	t.Parallel()
	re := setupReviewer(t)
	owner := re.sessionUser(t)
	deal := apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	task := ids.NewV7()
	for _, step := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE deal SET status = 'lost', closed_at = $2, lost_reason = 'price', fx_rate_to_base = 1 WHERE id = $1`, []any{deal, reviewDay.AddDate(0, 0, -1)}},
		{`INSERT INTO activity (id, kind, subject, occurred_at, due_at, source, captured_by, assignee_id)
			VALUES ($1, 'task', 'Prepare the demo', $2, $3, 'manual', 'human:seed', $4)`, []any{task, reviewDay.AddDate(0, 0, -3), reviewDay.AddDate(0, 0, 1), owner}},
		{`INSERT INTO activity_link (activity_id, entity_type, deal_id) VALUES ($1, 'deal', $2)`, []any{task, deal}},
	} {
		if _, err := re.Owner.Exec(re.wsCtx, step.sql, step.args...); err != nil {
			t.Fatal(err)
		}
	}
	if payload := re.firstReviewPayload(t); !strings.Contains(payload, "(closed as lost)") {
		t.Errorf("the task does not say its deal was lost: %s", payload)
	}
}

// reviewDay is the first review's clock: Monday midnight in Kolkata, the zone
// setupReviewer gives the seller.
var reviewDay = time.Date(2026, time.January, 4, 18, 30, 0, 0, time.UTC)

// setupReviewer is a runner whose seller works Kolkata hours and is reviewed by
// the scripted model.
func setupReviewer(t *testing.T) *runnerEnv {
	t.Helper()
	re := setupRunner(t)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	setReviewHours(t, re)
	return re
}

// mailParty is one participant row of a seeded mail: a seat or a bare address.
type mailParty struct {
	role    string
	seat    *ids.UserID
	address *string
}

// seedMail files a mail under one record of kind entity, as of at.
func (re *runnerEnv) seedMail(t *testing.T, entity, record, direction, thread string, at time.Time, parties ...mailParty) {
	t.Helper()
	mail := ids.NewV7()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := re.Owner.Exec(re.wsCtx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO activity (id, kind, direction, subject, body, occurred_at, created_at, thread_key, source, captured_by)
		VALUES ($1, 'email', $2, 'The proposal', 'Here is the proposal.', $3, $3, $4, 'manual', 'human:seed')`, mail, direction, at, thread)
	for _, p := range parties {
		exec(`INSERT INTO activity_participant (activity_id, role, user_id, address) VALUES ($1, $2, $3, $4)`, mail, p.role, p.seat, p.address)
	}
	exec(`INSERT INTO activity_link (activity_id, entity_type, `+entity+`_id) VALUES ($1, $2, $3)`, mail, entity, record)
}

// firstReviewPayload grants the Home review and returns what its first run on
// reviewDay sent the model.
func (re *runnerEnv) firstReviewPayload(t *testing.T) string {
	t.Helper()
	if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("Home review permission returned %d", status)
	}
	if err := re.svc.Tick(re.wsCtx, reviewDay); err != nil {
		t.Fatal(err)
	}
	calls := re.brain.Calls()
	if len(calls) == 0 {
		t.Fatal("the review never reached the model")
	}
	return string(calls[0].Payload)
}
