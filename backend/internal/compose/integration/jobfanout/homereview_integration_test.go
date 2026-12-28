// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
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
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/aiactivity"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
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
		var result briefapi.HomeDeals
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
		checkReviewTag(t, home, stale, delay)
		if len(re.brain.Calls()) != count || read(seller, true).Revision != current.Revision {
			t.Fatal("unrelated change repeated inference")
		}
	}
	emptyAccessChanges(t, re)
	read(seller, true)
	purgeUnrelatedMessages(t, re)
	home(true, "")
	if saved := read(seller, true); !saved.At.Equal(current.At) || saved.First != current.First || saved.Revision != current.Revision {
		t.Fatal("unrelated mail cleanup interrupted the published review")
	}
	if _, err := re.Owner.Exec(re.wsCtx, `SELECT bump_home_access_version()`); err != nil {
		t.Fatal(err)
	}
	read(seller, false)
	tickReviewWorkers(t, re, other, now)
	if restored := read(seller, true); !restored.At.Equal(current.At) || restored.Revision != current.Revision || len(re.brain.Calls()) != count {
		t.Fatalf("rechecking unchanged access replaced the last review at %s want %s, revision %s want %s, calls %d want %d", restored.At, current.At, restored.Revision, current.Revision, len(re.brain.Calls()), count)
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
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE passport SET created_at=@created,expires_at=@expired
  WHERE id=(SELECT passport_id FROM agent_standing_grant WHERE agent_spec='home_review')`, pgx.StrictNamedArgs{"created": now.AddDate(0, 0, -2), "expired": now.AddDate(0, 0, -1)}); err != nil {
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

func setReviewZone(t *testing.T, re *runnerEnv, zone string) {
	t.Helper()
	if status := re.Call(t, http.MethodPut, "/v1/me/timezone", integration.AnyMap{"timezone": zone, "source": "chosen"}, nil, nil); status != http.StatusOK {
		t.Fatalf("timezone: %d", status)
	}
}

// recentKolkataMidnight is the last one at least age ago. The app reads on the
// real clock and drops a review's words three days after it was made.
func recentKolkataMidnight(t *testing.T, age time.Duration) time.Time {
	t.Helper()
	latest := clocktest.Now(t).Add(-age)
	midnight := time.Date(latest.Year(), latest.Month(), latest.Day(), 18, 30, 0, 0, time.UTC)
	if midnight.After(latest) {
		midnight = midnight.AddDate(0, 0, -1)
	}
	return midnight
}

func setReviewHours(t *testing.T, re *runnerEnv) {
	t.Helper()
	setReviewZone(t, re, "Asia/Kolkata")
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
	// On a day off a failed night review can retry twice, never in a burst.
	saturday := time.Date(2026, 1, 9, 18, 33, 0, 0, time.UTC)
	tickReviewWorkers(t, re, other, saturday)
	tickReviewWorkers(t, re, other, saturday.Add(59*time.Minute))
	assertJobs(9)
	for _, delay := range []time.Duration{time.Hour, 2 * time.Hour, 8 * time.Hour} {
		tickReviewWorkers(t, re, other, saturday.Add(delay))
	}
	assertJobs(11)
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
	t.Run("timeline", func(t *testing.T) { checkSharedLeadAdvice(t, false) })
	t.Run("opened record", func(t *testing.T) { checkSharedLeadAdvice(t, true) })
}

func checkSharedLeadAdvice(t *testing.T, opened bool) {
	t.Helper()
	re := setupRunner(t)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	owner := re.sessionUser(t)
	setReviewZone(t, re, "Asia/Kolkata")
	now := recentKolkataMidnight(t, 30*time.Hour)
	call := func(method, path string, body, out any, want int) {
		t.Helper()
		if status := re.Call(t, method, "/v1/"+path, body, nil, out); status != want {
			t.Fatalf("%s %s returned %d", method, path, status)
		}
	}
	// The last review falls at 06:00 the next day, which can be any weekday.
	call(http.MethodPut, "me/working-hours", integration.AnyMap{"start_time": "05:30", "end_time": "21:30", "days": []int{1, 2, 3, 4, 5, 6, 7}}, nil, http.StatusOK)
	var lead struct{ ID string }
	call(http.MethodPost, "leads", integration.AnyMap{"owner_id": owner.String(), "source": "manual", "email": "buyer@acre.test", "full_name": "Casey Lane"}, &lead, http.StatusCreated)
	note := func(subject string) string {
		t.Helper()
		var saved struct{ ID string }
		call(http.MethodPost, "activities", integration.AnyMap{"kind": "note", "subject": subject, "body": subject, "occurred_at": now.Add(-time.Hour).Format(time.RFC3339), "source": "manual", "links": []integration.AnyMap{{"entity_type": "lead", "entity_id": lead.ID}}}, &saved, http.StatusCreated)
		// The scheduler runs on a fixed clock while capture uses the database clock.
		if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET created_at=occurred_at WHERE id=$1`, saved.ID); err != nil {
			t.Fatal(err)
		}
		return saved.ID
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
	wantReads := 0
	if opened {
		re.brain.Script(`{"tool":"read_record","args":{"record_type":"lead","id":"r1"}}`)
		wantReads = 1
	}
	wantCalls := 1 + wantReads
	const advice = "Check delivery dates for Casey."
	re.brain.Script(`{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"` + advice + `","review":"","lead_intent":"prospect"}]}}`)
	tick()
	check := func(want string) {
		t.Helper()
		var item commonapi.Lead
		call(http.MethodGet, "leads/"+lead.ID, nil, &item, http.StatusOK)
		var page commonapi.LeadListResponse
		call(http.MethodGet, "leads?owner_id="+owner.String(), nil, &page, http.StatusOK)
		if len(page.Data) != 1 {
			t.Fatalf("got %d leads", len(page.Data))
		}
		for _, l := range []commonapi.Lead{item, page.Data[0]} {
			if want == advice && (l.LeadIntent == nil || *l.LeadIntent != commonapi.LeadIntentProspect) || want == "" && l.LeadIntent != nil {
				t.Fatal("the intent did not follow the personal review grant")
			}
			if l.AssessmentStatus == nil || (want == "" && l.AssessmentReason != nil) || (want != "" && (l.AssessmentReason == nil || *l.AssessmentReason != want)) {
				t.Fatalf("wrong lead assessment for %q: %v", want, l.AssessmentReason)
			}
		}
	}
	check(advice)
	var home briefapi.HomeDeals
	call(http.MethodGet, "home/deals", nil, &home, http.StatusOK)
	if len(home.Leads.Rows) != 1 || home.Leads.Rows[0].LeadIntent == nil || *home.Leads.Rows[0].LeadIntent != commonapi.LeadIntentProspect || home.Leads.Rows[0].AssessmentReason == nil || *home.Leads.Rows[0].AssessmentReason != advice {
		t.Fatalf("Home lead rows %+v", home.Leads)
	}
	assertReview := func() {
		t.Helper()
		if got := len(re.brain.Calls()); got != wantCalls {
			t.Fatalf("at %v got %d calls, want %d", now, got, wantCalls)
		}
		ctx := re.asRep(owner)
		if err := database.WithTx(ctx, re.pool, func(tx pgx.Tx) error {
			read, err := sellerday.HomeReviewTx(ctx, tx, now)
			if err != nil {
				return err
			}
			result, found, err := read.Result()
			if err != nil {
				return err
			}
			if !found || !read.Current() || !result.At.Equal(now) || len(result.Reads) != wantReads || result.LeadEvidence["lead:"+lead.ID] == "" {
				t.Errorf("at %v found=%t current=%t reviewed=%v reads=%d", now, found, read.Current(), result.At, len(result.Reads))
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	assertReview()
	now = now.AddDate(0, 0, 1)
	tick()
	check(advice)
	assertReview()
	now = now.Add(6 * time.Hour)
	revision := note("Casey needs a revised quote.")
	re.brain.Script(`{"final":{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Send Casey the revision.","review":""}]}}`)
	tick()
	if len(re.brain.Calls()) != wantCalls+1 {
		t.Fatal("changed lead must be reviewed once")
	}
	check("Send Casey the revision.")
	if _, err := re.Owner.Exec(re.wsCtx, "SELECT bump_home_access_version()"); err != nil {
		t.Fatal(err)
	}
	var dated briefapi.HomeDeals
	call(http.MethodGet, "home/deals", nil, &dated, http.StatusOK)
	if dated.Review == nil || dated.Review.First == nil || *dated.Review.First != "lead:"+lead.ID || len(dated.Review.Decisions) != 1 || dated.Review.Decisions[0].Why == "" || strings.Contains(dated.Review.Decisions[0].Why, "Casey") || dated.Review.Decisions[0].SuggestDeal != nil {
		t.Fatalf("expected the lead priority without shared wording or a qualification suggestion: %+v", dated.Review)
	}
	check("")
	id, err := ids.Parse(revision)
	if err != nil {
		t.Fatal(err)
	}
	purgeActivity(t, re, id, privacy.PurgeMailboxDeletion)
	assertReviewProseScrubbed(t, re)
	check("")
	grant(false)
	check("")
}

func TestHomeKeepsTheReviewsFirstMarkWhenItsDealIsPaused(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	setReviewHours(t, re)
	now := time.Date(2026, time.January, 4, 18, 30, 0, 0, time.UTC)
	stages := apptest.DiscoverSeededPipeline(t, re.AppEnv)
	apptest.CreateOpenDeal(t, re.AppEnv, stages)
	var second commonapi.Deal
	if status := re.Call(t, http.MethodPost, "/v1/deals", integration.AnyMap{"name": "Birch renewal", "pipeline_id": stages.PipelineID, "stage_id": stages.Open, "source": "manual"}, nil, &second); status != http.StatusCreated {
		t.Fatalf("create second deal returned %d", status)
	}
	if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("Home review permission returned %d", status)
	}
	re.brain.Script(`{"final":{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Call about the first deal.","review":""},{"id":"f2","action":"act","why":"Call about the second deal.","review":""}]}}`)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	home := func() briefapi.HomeDeals {
		t.Helper()
		var got briefapi.HomeDeals
		if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &got); status != http.StatusOK || got.Review == nil {
			t.Fatalf("Home returned %d with review %v", status, got.Review)
		}
		return got
	}
	before := home()
	if before.Review.First == nil || len(before.Review.Decisions) != 2 {
		t.Fatalf("review before the pause: %+v", before.Review)
	}
	first := *before.Review.First
	var other string
	for _, d := range before.Review.Decisions {
		if d.Obligation != first {
			other = d.Obligation
		}
	}
	until := clocktest.Now(t).AddDate(0, 0, 30).Format(time.DateOnly)
	if status := re.Call(t, http.MethodPatch, "/v1/deals/"+strings.TrimPrefix(first, "deal:"), integration.AnyMap{"wait_until": until}, nil, nil); status != http.StatusOK {
		t.Fatalf("pausing the first deal returned %d", status)
	}
	after := home().Review
	if after.First == nil || *after.First != first {
		t.Fatalf("the paused first deal lost its first mark: %+v", after)
	}
	rank := map[string]int{}
	for _, row := range home().Deals {
		rank["deal:"+row.Id.String()] = row.Rank
	}
	for _, d := range after.Decisions {
		if d.Obligation == first && d.Action != briefapi.HomeDecisionActionUnknown {
			t.Fatalf("the paused deal keeps action %s", d.Action)
		}
	}
	if rank[other] >= rank[first] {
		t.Fatalf("the other deal ranks %d, the paused first deal %d", rank[other], rank[first])
	}
}

func emptyAccessChanges(t *testing.T, re *runnerEnv) {
	t.Helper()
	for _, statement := range []string{
		"DELETE FROM record_grant WHERE false",
		"UPDATE team_membership SET team_id=team_id WHERE false",
		"DELETE FROM capture_import WHERE false",
		"DELETE FROM contact_consent WHERE false",
	} {
		if _, err := re.Owner.Exec(re.wsCtx, statement); err != nil {
			t.Fatal(err)
		}
	}
}

func createPrivateMail(t *testing.T, re *runnerEnv, attachment bool) ids.UUID {
	t.Helper()
	mail := ids.NewV7()
	if _, err := re.Owner.Exec(re.wsCtx, `INSERT INTO activity (id,kind,subject,body,direction,source_system,source_id,source,captured_by,audience)
 VALUES ($1,'email','Private','Body','inbound','gmail',$2,'gmail:'||$2,'connector:gmail','participants')`, mail, mail.String()); err != nil {
		t.Fatal(err)
	}
	if attachment {
		if _, err := re.Owner.Exec(re.wsCtx, `INSERT INTO attachment(id,entity_type,entity_id,filename,storage_key,bytes_withheld,source,captured_by)
 VALUES ($1,'activity',$2,'example.txt','',true,'gmail','connector:gmail')`, ids.NewV7(), mail); err != nil {
			t.Fatal(err)
		}
	}
	return mail
}

func purgeUnrelatedMessages(t *testing.T, re *runnerEnv) {
	t.Helper()
	purgeUnrelatedMail(t, re, privacy.PurgePersonalVerdict, false)
	purgeUnrelatedMail(t, re, privacy.PurgeOwnerRule, true)
	purgeUnrelatedMail(t, re, privacy.PurgeWorkspaceRule, false)
	purgeUnrelatedMail(t, re, privacy.PurgeMailboxDeletion, false)
	purgeUnrelatedMail(t, re, privacy.PurgeMailboxDeletion, true)
}

func purgeUnrelatedMail(t *testing.T, re *runnerEnv, reason privacy.PurgeReason, attachment bool) {
	t.Helper()
	purgeActivity(t, re, createPrivateMail(t, re, attachment), reason)
}

func purgeActivity(t *testing.T, re *runnerEnv, mail ids.UUID, reason privacy.PurgeReason) {
	t.Helper()
	svc := compose.NewRetentionServiceFor(compose.InstallationDB(re.pool), nil, slog.Default())
	ctx := principal.SystemActing(re.wsCtx, "system:capture-personal-purge")
	n, err := svc.PurgeActivities(ctx, []ids.UUID{mail}, reason)
	if err != nil || n != 1 {
		t.Fatalf("%s purge %d: %v", reason, n, err)
	}
}

func TestHomeReviewVerifiesAChangeDuringInference(t *testing.T) {
	t.Parallel()
	for _, profile := range []string{"legacy", "company", "contact"} {
		t.Run(profile, func(t *testing.T) { verifyChangeDuringInference(t, profile) })
	}
}

func verifyChangeDuringInference(t *testing.T, profile string) {
	re := setupRunner(t)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	setReviewHours(t, re)
	if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("permission: %d", status)
	}
	apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	// The provider ledger commits between sending the evidence and publishing the answer.
	if _, err := re.Owner.Exec(re.wsCtx, `CREATE FUNCTION change_during_review() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN PERFORM bump_home_access_version(); RETURN NULL; END$$;
 CREATE TRIGGER change_during_review AFTER INSERT ON ai_call FOR EACH ROW WHEN (NEW.task='home_review') EXECUTE FUNCTION change_during_review()`); err != nil {
		t.Fatal(err)
	}
	re.brain.Script(`{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Check the contract.","review":""}]}}`)
	now := time.Date(2026, 1, 5, 4, 0, 0, 0, time.UTC)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	var visible bool
	if err := database.WithTx(re.asRep(re.sessionUser(t)), re.pool, func(tx pgx.Tx) error {
		review, err := sellerday.HomeReviewTx(re.asRep(re.sessionUser(t)), tx, now)
		if err != nil {
			return err
		}
		visible = review.Current()
		return nil
	}); err != nil || !visible || len(re.brain.Calls()) != 1 {
		t.Fatalf("verified review current %v, provider calls %d: %v", visible, len(re.brain.Calls()), err)
	}
	// Legacy results and tool reads with unknown sources cannot prove independence.
	if profile != "legacy" {
		payload, err := json.Marshal(homereview.Result{ActivitySources: map[string]bool{}, UsedTools: true, Reads: []homereview.ReadProof{{Kind: profile}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := re.Owner.Exec(re.wsCtx, `UPDATE home_review SET result=@payload::jsonb`, pgx.StrictNamedArgs{"payload": payload}); err != nil {
			t.Fatal(err)
		}
	} else if _, err := re.Owner.Exec(re.wsCtx, `UPDATE home_review SET result=result-'activity_sources'`); err != nil {
		t.Fatal(err)
	}
	purgeUnrelatedMail(t, re, privacy.PurgeMailboxDeletion, true)
	assertReviewProseScrubbed(t, re)
}

func TestHomeReviewKeepsTheCitedBriefWhenOnlyAnotherTaskArrives(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	setReviewHours(t, re)
	now := time.Date(2026, time.January, 5, 1, 0, 0, 0, time.UTC)
	seller := re.sessionUser(t)
	other := re.colleague(t, "account-rep@example.test")
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE app_user SET display_name='Sara Lindqvist' WHERE id=$1`, other); err != nil {
		t.Fatal(err)
	}
	stages := apptest.DiscoverSeededPipeline(t, re.AppEnv)
	company := re.created(t, "/v1/companies", integration.AnyMap{"display_name": "Valves", "source": "manual", "owner_id": seller.String()})
	deal := re.created(t, "/v1/deals", integration.AnyMap{"name": "Machine parts", "pipeline_id": stages.PipelineID, "stage_id": stages.Open, "company_id": company, "owner_id": other.String(), "source": "manual"})
	ctx := principal.WithActor(principal.WithCorrelationID(re.wsCtx, ids.NewV7()), principal.Principal{Type: principal.PrincipalHuman, ID: other.String(), UserID: other.UUID, Permissions: principal.Permissions{
		RowScope: principal.RowScopeAll, Objects: map[string]principal.ObjectGrant{"deal": {Read: true}, "activity": {Read: true, Create: true}},
	}})
	logged := now.AddDate(0, 0, -14)
	note, _, err := activities.NewStore(compose.InstallationDB(re.pool)).LogActivity(ctx, activities.LogActivityInput{
		Kind: "note", Source: "manual", Subject: new("Spending paused"), Body: new("Buyer paused spending until funding is approved."), OccurredAt: &logged,
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: ids.MustParse(deal)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Only the note appears on the deal. Its source remains outside the portfolio.
	parent := createPrivateMail(t, re, true)
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET created_at=occurred_at,source_activity_id=$2 WHERE id=$1`, note.Id, parent); err != nil {
		t.Fatal(err)
	}
	if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("grant: %d", status)
	}
	run := func(answer string) homereview.Result {
		t.Helper()
		re.brain.Script(answer)
		if err := re.svc.Tick(re.wsCtx, now); err != nil {
			t.Fatal(err)
		}
		var result homereview.Result
		err := database.WithTx(re.asRep(seller), re.pool, func(tx pgx.Tx) error {
			read, err := sellerday.HomeReviewTx(re.asRep(seller), tx, now)
			if err != nil {
				return err
			}
			result, _, err = read.Result()
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	initial := run(`{"final":{"first":"","decisions":[{"id":"f1","action":"routine","why":"The buyer paused spending.","evidence":"r2"}]}}`)
	if len(initial.Decisions) != 1 || initial.Decisions[0].Evidence != note.Id.String() || len(initial.DealEvidence) != 1 {
		t.Fatalf("first review: %+v", initial)
	}
	now = now.Add(time.Hour)
	task := re.created(t, "/v1/activities", integration.AnyMap{"kind": "task", "source": "manual", "assignee_id": seller.String(), "subject": "Send the order", "due_at": now.Format(time.RFC3339), "occurred_at": now.Format(time.RFC3339)})
	next := run(`{"final":{"first":"f2","decisions":[{"id":"f2","action":"act","why":"Ask Sara Lindqvist to send the order."}]}}`)
	if next.First != "activity:"+task || len(next.Decisions) != 2 || next.Decisions[0].Why != "Send the order" || next.Decisions[1] != initial.Decisions[0] {
		t.Fatalf("changed portfolio: %+v", next)
	}
	if next.ActivitySources[parent.String()] || !next.ActivitySources[note.Id.String()] {
		t.Fatal("expected the review to see the derived note alone")
	}
	purgeActivity(t, re, parent, privacy.PurgeMailboxDeletion)
	assertReviewProseScrubbed(t, re)
}

func assertReviewProseScrubbed(t *testing.T, re *runnerEnv) {
	t.Helper()
	var retained bool
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT result <> '{"scrubbed":true}'::jsonb FROM home_review`).Scan(&retained); err != nil || retained {
		t.Fatalf("expected dependent review prose scrubbed, retained %v: %v", retained, err)
	}
}

func TestHomeReviewRecoversOnADayOffAndOnlyTheReaderCanRequestIt(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	setReviewHours(t, re)
	const path = "/v1/home/review/refresh"
	request := func(want int) {
		t.Helper()
		if got := re.Call(t, http.MethodPost, path, nil, nil, nil); got != want {
			t.Fatalf("request got %d, want %d", got, want)
		}
	}
	grant := func(on bool) {
		t.Helper()
		if got := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": on}, nil, nil); got != http.StatusOK {
			t.Fatalf("grant: %d", got)
		}
	}
	request(http.StatusForbidden)
	grant(true)
	now := time.Date(2026, 1, 9, 18, 33, 0, 0, time.UTC)
	other := re.newService(re.scriptedPath)
	tickReviewWorkers(t, re, other, now)
	check := func(wantJobs, wantReviews int) {
		t.Helper()
		var jobs, reviews int
		if err := re.Owner.QueryRow(re.wsCtx, `SELECT (SELECT count(*) FROM runner_job WHERE agent_spec='home_review'),(SELECT count(*) FROM home_review)`).Scan(&jobs, &reviews); err != nil || jobs != wantJobs || reviews != wantReviews {
			t.Fatalf("jobs=%d reviews=%d want %d/%d: %v", jobs, reviews, wantJobs, wantReviews, err)
		}
	}
	check(1, 1)
	grant(false)
	tickReviewWorkers(t, re, other, now.Add(time.Hour))
	check(1, 0)
	grant(true)
	tickReviewWorkers(t, re, other, now.Add(2*time.Hour))
	check(2, 1)
	tickReviewWorkers(t, re, other, now.Add(3*time.Hour))
	check(2, 1)
	request(http.StatusAccepted)
	request(http.StatusAccepted)
	check(3, 1)
}

func TestHomeReviewRefreshReplacesOnlyAfterSuccess(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	setReviewHours(t, re)
	if got := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, nil); got != http.StatusOK {
		t.Fatalf("grant: %d", got)
	}
	seller := re.asRep(re.sessionUser(t))
	scheduler := sellerday.Scheduler{DB: compose.InstallationDB(re.pool)}
	service := re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	now := time.Date(2026, 1, 9, 18, 33, 0, 0, time.UTC)
	check := func(want time.Time) {
		t.Helper()
		var got time.Time
		if err := re.Owner.QueryRow(re.wsCtx, `SELECT reviewed_at FROM home_review`).Scan(&got); err != nil || !got.Equal(want) {
			t.Fatalf("prepared %v want %v: %v", got, want, err)
		}
	}
	tick := func(svc *compose.RunnerService, at time.Time) {
		t.Helper()
		if err := svc.Tick(re.wsCtx, at); err != nil {
			t.Fatal(err)
		}
	}
	const answer = `{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Ask about the order.","review":""}]}}`
	re.brain.Script(answer)
	tick(service, now)
	check(now)
	change := func() {
		t.Helper()
		if _, err := re.Owner.Exec(re.wsCtx, "UPDATE deal SET name=name || ' revised' WHERE status='open'"); err != nil {
			t.Fatal(err)
		}
	}
	change()
	failed := now.Add(time.Hour)
	if err := scheduler.Refresh(seller, failed); err != nil {
		t.Fatal(err)
	}
	check(now)
	re.brain.Script("{}", "{}", "{}")
	tick(service, failed)
	check(now)
	var reason string
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT ar.degrade_reason FROM agent_run ar JOIN runner_job j ON j.trigger_ref=ar.trigger_ref WHERE ar.agent_spec='home_review' AND ar.status='degraded' AND j.status='failed'`).Scan(&reason); err != nil || !strings.Contains(reason, "validation") {
		t.Fatalf("expected a safe validation reason: %q, %v", reason, err)
	}
	if err := database.WithTx(seller, re.pool, func(tx pgx.Tx) error {
		read, err := sellerday.HomeReviewTx(seller, tx, failed)
		if err != nil {
			return err
		}
		if state := read.RefreshState(); state != "failed" {
			t.Errorf("after failed refresh, state = %q, want failed", state)
		}
		got, ok, err := read.Result()
		if err == nil && (!ok || got.First == "" || !got.At.Equal(now)) {
			t.Errorf("last reviewed priority or time lost after failed refresh: %t %v", ok, got.At)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if limit, ok := errors.AsType[*sellerday.RefreshLimit](scheduler.Refresh(seller, failed.Add(time.Minute))); !ok || limit.Daily || limit.RetryAfter != 9*time.Minute {
		t.Fatalf("cooldown: %+v", limit)
	}
	for i := 2; i <= 3; i++ {
		at := now.Add(time.Duration(i) * time.Hour)
		if i == 3 {
			change()
		}
		if err := scheduler.Refresh(seller, at); err != nil {
			t.Fatal(err)
		}
		re.brain.Script(answer)
		tick(service, at)
		check(at)
	}
	if limit, ok := errors.AsType[*sellerday.RefreshLimit](scheduler.Refresh(seller, now.Add(4*time.Hour))); !ok || !limit.Daily || limit.RetryAfter <= 0 {
		t.Fatalf("daily limit: %+v", limit)
	}
	if _, err := re.Owner.Exec(re.wsCtx, `SELECT bump_home_access_version()`); err != nil {
		t.Fatal(err)
	}
	at := now.Add(4 * time.Hour)
	if err := scheduler.Refresh(seller, at); err != nil {
		t.Fatal(err)
	}
	// The tick also runs the verifier. It must leave the old answer alone
	// while the manual assessment owns the publication.
	countWrites := func() int {
		t.Helper()
		var n int
		if err := re.Owner.QueryRow(re.wsCtx, `SELECT count(*) FROM audit_log WHERE entity_type='home_review'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	oldWrites := countWrites()
	before := len(re.brain.Calls())
	re.brain.Script(answer)
	tick(service, at)
	if countWrites() != oldWrites+1 {
		t.Fatal("the verifier raced the queued refresh")
	}
	check(at)
	if len(re.brain.Calls()) != before+1 {
		t.Fatal("an hourly manual refresh reused the assessment it was replacing")
	}
	if _, err := re.Owner.Exec(re.wsCtx, `SELECT bump_home_access_version()`); err != nil {
		t.Fatal(err)
	}
	if limit, ok := errors.AsType[*sellerday.RefreshLimit](scheduler.Refresh(seller, at.Add(time.Minute))); !ok || limit.RetryAfter != 59*time.Minute {
		t.Fatalf("hour consumed twice: %+v", limit)
	}
}

func checkReviewTag(t *testing.T, home func(bool, string) string, stale string, delay time.Duration) {
	t.Helper()
	if delay != 0 {
		home(true, stale)
		return
	}
	if home(true, "") != stale {
		t.Fatal("between slots the saved review should stay untouched")
	}
}

func TestHomeQueueAttribution(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	seller := re.sessionUser(t)
	if got := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, nil); got != http.StatusOK {
		t.Fatalf("grant: %d", got)
	}
	if got := re.Call(t, http.MethodPost, "/v1/home/review/refresh", nil, nil, nil); got != http.StatusAccepted {
		t.Fatalf("refresh: %d", got)
	}
	actor := queuedActor(t, re, "home_review")
	scope, user, err := aiactivity.ResolveActor(actor)
	if err != nil || scope != aiactivity.ScopePersonal || user != seller.UUID || actor.Type != "human" || actor.OnBehalfOf != nil {
		t.Fatalf("want the reader alone on their queued review, got %+v: %v", actor, err)
	}
}

func TestScheduledQueueUsesThePassportHolderButAnotherReaderCannot(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	reader := re.asRep(re.sessionUser(t))
	other := re.colleague(t, "seller@example.test")
	passport := re.mintPassportForColleague(t, other)
	now := time.Date(2026, 1, 9, 18, 33, 0, 0, time.UTC)
	if err := re.store.EnqueueJob(reader, grantSpec, "manual", &passport, now); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("another reader's passport: %v", err)
	}
	if err := re.store.EnqueueJob(re.wsCtx, grantSpec, "scheduled", &passport, now); err != nil {
		t.Fatal(err)
	}
	actor := queuedActor(t, re, "morning_brief")
	scope, user, err := aiactivity.ResolveActor(actor)
	if err != nil || scope != aiactivity.ScopePersonal || user != other.UUID || actor.Type != "system" {
		t.Fatalf("want scheduled activity for the passport holder, got %+v: %v", actor, err)
	}
}

func queuedActor(t *testing.T, re *runnerEnv, spec string) events.Actor {
	t.Helper()
	var actor events.Actor
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT envelope->'actor' FROM event_outbox
 WHERE envelope->>'type'='ai_task.state_changed' AND envelope->'payload'->>'kind'=@spec
 AND envelope->'payload'->>'state'='queued'`, pgx.NamedArgs{"spec": spec}).Scan(&actor); err != nil {
		t.Fatal(err)
	}
	return actor
}
