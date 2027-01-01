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
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type purgeDuringAnswer struct {
	*ai.FakeClient
	purge func()
}

func (c purgeDuringAnswer) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	answer, err := c.FakeClient.Complete(ctx, req)
	c.purge()
	return answer, err
}

func TestHomeReviewRechecksAnErasureDuringTheModelCall(t *testing.T) {
	t.Parallel()
	for _, scenario := range []string{"dependent", "unrelated", "partial"} {
		t.Run(scenario, func(t *testing.T) {
			linked := scenario == "dependent"
			re := setupRunner(t)
			setReviewHours(t, re)
			if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
				t.Fatalf("permission: %d", status)
			}
			stages := apptest.DiscoverSeededPipeline(t, re.AppEnv)
			deal := apptest.CreateOpenDeal(t, re.AppEnv, stages)
			now := time.Date(2026, 1, 5, 4, 0, 0, 0, time.UTC)
			if scenario == "partial" {
				secondReviewDeal(t, re, stages)
			}
			mail := createPrivateMail(t, re, true)
			if linked {
				if _, err := re.Owner.Exec(re.wsCtx, `UPDATE activity SET audience='workspace', created_at=$2, occurred_at=$2 WHERE id=$1`, mail, now.Add(-time.Hour)); err != nil {
					t.Fatal(err)
				}
				if _, err := re.Owner.Exec(re.wsCtx, `INSERT INTO activity_link(activity_id,entity_type,deal_id) VALUES ($1,'deal',$2)`, mail, deal); err != nil {
					t.Fatal(err)
				}
			}
			client := purgeDuringAnswer{re.brain, func() { purgeActivity(t, re, mail, privacy.PurgeMailboxDeletion) }}
			path, err := compose.NewLocalModelPath(ai.FakeRoutingConfig(), ai.WithHarnessClient(ai.ProviderFake, client), ai.WithoutResultCache())
			if err != nil {
				t.Fatal(err)
			}
			svc := re.newService(path, compose.WithHomeReviewer(path.HomeReview))
			re.brain.Script(`{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Check the date.","review":""}]}}`)
			if err := svc.Tick(re.wsCtx, now); err != nil {
				t.Fatal(err)
			}
			var published bool
			if err := re.Owner.QueryRow(re.wsCtx, `SELECT EXISTS (SELECT FROM home_review)`).Scan(&published); err != nil {
				t.Fatal(err)
			}
			if scenario == "partial" {
				var partial bool
				if err := re.Owner.QueryRow(re.wsCtx, `SELECT (result->>'Partial')::boolean FROM home_review`).Scan(&partial); err != nil || !partial {
					t.Fatalf("partial review: %t %v", partial, err)
				}
			}
			if published == linked || len(re.brain.Calls()) != 1 {
				t.Fatalf("published %v, calls %d", published, len(re.brain.Calls()))
			}
		})
	}
}

func checkNextSlot(t *testing.T, re *runnerEnv, at, want time.Time) {
	t.Helper()
	reader, err := compose.IdentityService(re.pool).AuthenticateAgentByID(re.wsCtx, re.passportID)
	if err != nil {
		t.Fatal(err)
	}
	service := compose.NewAttentionService(re.pool, approvals.NewService(compose.InstallationDB(re.pool)), func() time.Time { return at })
	req := httptest.NewRequestWithContext(principal.WithActor(re.wsCtx, reader.Principal()), http.MethodGet, "/v1/home/deals", nil)
	w := httptest.NewRecorder()
	attention.NewHandlers(service).GetHomeDeals(w, req)
	var home briefapi.HomeDeals
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &home) != nil || home.Review == nil || home.Review.Coverage != briefapi.HomeReviewCoveragePending || home.Review.AsOf == nil || home.Review.First == nil || len(home.Review.Decisions) != 1 {
		t.Fatalf("expected pending review: %d %+v", w.Code, home.Review)
	}
	next := home.Review.NextReview
	if (next == nil) != want.IsZero() || (next != nil && !next.Equal(want)) {
		t.Errorf("next check %v want %v", next, want)
	}
}

func TestHomeReviewReplacesASupersededLastSlotOnlyOnce(t *testing.T) {
	t.Parallel()
	for _, scenario := range []string{"recovered", "second conflict", "westward zone change"} {
		t.Run(scenario, func(t *testing.T) {
			again := scenario == "second conflict"
			travel := scenario == "westward zone change"
			re := setupRunner(t)
			deal, first := spendReviewSlots(t, re, true)
			at := first.Add(16 * time.Hour)
			checkAdvice(t, re, at.Add(-time.Hour), currentAdvice, 1)
			write := reviewWriter(t, re)
			change := func(name string) {
				write(`UPDATE deal SET name=@name WHERE id=@id`, pgx.NamedArgs{"name": name, "id": deal})
			}
			change("First edit")
			if travel {
				setReviewZone(t, re, "Pacific/Kiritimati")
			}
			scheduler := sellerday.Scheduler{DB: compose.InstallationDB(re.pool)}
			seller := re.asRep(re.sessionUser(t))
			if err := scheduler.Refresh(seller, at); err != nil {
				t.Fatal(err)
			}
			edits := []string{"New details", "Changed again"}
			client := purgeDuringAnswer{re.brain, func() {
				if len(edits) == 0 {
					t.Fatal("unexpected model call")
				}
				now := at.Add(time.Duration(2-len(edits)) * 10 * time.Minute)
				change(edits[0])
				edits = edits[1:]
				write("SELECT bump_home_access_version()")
				checkNextSlot(t, re, now, time.Time{})
			}}
			path, err := compose.NewLocalModelPath(ai.FakeRoutingConfig(), ai.WithHarnessClient(ai.ProviderFake, client), ai.WithoutResultCache())
			if err != nil {
				t.Fatal(err)
			}
			racing := re.newService(path, compose.WithHomeReviewer(path.HomeReview))
			re.brain.Script(reviewAnswer, reviewAnswer)
			tick := func(svc *compose.RunnerService, after time.Duration) {
				t.Helper()
				if err := svc.Tick(re.wsCtx, at.Add(after)); err != nil {
					t.Fatal(err)
				}
			}
			tick(racing, 0)
			var superseded int
			if err := re.Owner.QueryRow(re.wsCtx, `SELECT count(*) FROM system_log WHERE action='home_processor_attempt'
 AND detail->>'component'=@review AND detail->>'status'='superseded'`, pgx.StrictNamedArgs{"review": sellerday.ReviewProcessor}).Scan(&superseded); err != nil || superseded == 0 {
				t.Fatalf("unpublished review reported as complete: %d %v", superseded, err)
			}
			if travel {
				setReviewZone(t, re, "Asia/Kolkata")
			}
			checkAdvice(t, re, at, hiddenAdvice, 2)
			checkNextSlot(t, re, at, at.Add(10*time.Minute))
			if _, limited := errors.AsType[*sellerday.RefreshLimit](scheduler.Refresh(seller, at.Add(9*time.Minute))); !limited {
				t.Fatal("manual refresh borrowed recovery capacity")
			}
			tick(re.svc, 9*time.Minute)
			checkAdvice(t, re, at, hiddenAdvice, 2)
			want := currentAdvice
			if again {
				re.svc = racing
				want = hiddenAdvice
			}
			checkNextSlot(t, re, at.Add(10*time.Minute-time.Microsecond), at.Add(10*time.Minute))
			checkNextSlot(t, re, at.Add(10*time.Minute), time.Time{})
			tick(re.svc, 10*time.Minute)
			checkAdvice(t, re, at.Add(10*time.Minute), want, 3)
			setReviewZone(t, re, "Pacific/Pago_Pago")
			tick(re.svc, 20*time.Minute)
			if !again {
				want = lastAdvice
			}
			checkAdvice(t, re, at.Add(20*time.Minute), want, 3)
			var count int
			if err := re.Owner.QueryRow(re.wsCtx, `SELECT count(*) FROM runner_job WHERE agent_spec='home_review'`).Scan(&count); err != nil || count != 13 {
				t.Fatalf("jobs=%d err=%v", count, err)
			}
		})
	}
}

func TestHomeReviewClaimsAPendingRecoveryAcrossMidnight(t *testing.T) {
	t.Parallel()
	for _, travel := range []bool{false, true} {
		t.Run(map[bool]string{false: "next day", true: "previous day"}[travel], func(t *testing.T) {
			re := setupRunner(t)
			setReviewHours(t, re)
			if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
				t.Fatalf("grant: %d", status)
			}
			apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
			var passport ids.PassportID
			if err := re.Owner.QueryRow(re.wsCtx, `SELECT passport_id FROM agent_standing_grant WHERE agent_spec='home_review'`).Scan(&passport.UUID); err != nil {
				t.Fatal(err)
			}
			// Midnight in Kolkata falls at 18:30 UTC.
			due := time.Date(2026, 1, 6, 18, 29, 0, 0, time.UTC)
			spec := runner.HomeReviewSpec()
			if travel {
				// At 00:59 in Kolkata the same instant is still yesterday in Pago Pago.
				due = due.Add(-23 * time.Hour)
			}
			trigger := spec.TriggerRef(due.Add(5*time.Hour+30*time.Minute), re.sessionUser(t)) + "/superseded"
			ctx := principal.SystemActing(re.wsCtx, "system:agent_scheduler")
			if err := database.WithTx(ctx, re.pool, func(tx pgx.Tx) error { return runner.EnqueueJobTx(ctx, tx, spec.Name, trigger, &passport, due) }); err != nil {
				t.Fatal(err)
			}
			if travel {
				setReviewZone(t, re, "Pacific/Pago_Pago")
			}
			re.brain.Script(reviewAnswer)
			svc := re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
			now := due.Add(2 * time.Minute)
			if err := svc.Tick(re.wsCtx, now); err != nil {
				t.Fatal(err)
			}
			checkAdvice(t, re, now, currentAdvice, 1)
			var count int
			if err := re.Owner.QueryRow(re.wsCtx, `SELECT count(*) FROM runner_job WHERE agent_spec='home_review'`).Scan(&count); err != nil || count != 1 {
				t.Fatalf("jobs=%d err=%v", count, err)
			}
		})
	}
}

type deadlineReviewer struct {
	*ai.FakeClient
	deadlines []time.Time
}

func (r *deadlineReviewer) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return model.Response{}, errors.New("review without a deadline")
	}
	r.deadlines = append(r.deadlines, deadline)
	return r.FakeClient.Complete(ctx, req)
}

func TestHomeReviewKeepsTheCallerDeadlineThroughCorrection(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	setReviewHours(t, re)
	if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("grant: %d", status)
	}
	apptest.CreateOpenDeal(t, re.AppEnv, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	client := &deadlineReviewer{FakeClient: re.brain}
	path, err := compose.NewLocalModelPath(ai.FakeRoutingConfig(), ai.WithHarnessClient(ai.ProviderFake, client), ai.WithoutResultCache())
	if err != nil {
		t.Fatal(err)
	}
	svc := re.newService(path, compose.WithHomeReviewer(path.HomeReview))
	re.brain.Script(`{"tool":"read_record","args":{"record_type":"deal","id":"r1"}}`, `{"final":{"first":"f99","decisions":[]}}`, reviewAnswer)
	// A deadline shorter than a single router attempt must reach all three calls unchanged.
	ctx, cancel := context.WithTimeout(re.wsCtx, ai.CallCeiling-time.Second)
	defer cancel()
	want, ok := ctx.Deadline()
	if !ok {
		t.Fatal("missing caller deadline")
	}
	now := time.Date(2026, 1, 5, 4, 0, 0, 0, time.UTC)
	if err := svc.Tick(ctx, now); err != nil {
		t.Fatal(err)
	}
	checkAdvice(t, re, now, currentAdvice, 3)
	for i, got := range client.deadlines {
		if !got.Equal(want) {
			t.Errorf("turn %d shortened the caller deadline by %s", i+1, want.Sub(got))
		}
	}
}

func TestHomeOrderForgetsOnlyChoicesDependingOnPurgedMail(t *testing.T) {
	t.Parallel()
	re, _, unrelated, used, _ := reviewedMail(t)
	check := func(want int) {
		t.Helper()
		var count int
		if err := re.Owner.QueryRow(re.wsCtx, "SELECT jsonb_array_length(choices) FROM home_priority_order").Scan(&count); err != nil || count != want {
			t.Fatalf("saved choices=%d want %d: %v", count, want, err)
		}
	}
	check(1)
	purgeActivity(t, re, unrelated, privacy.PurgeMailboxDeletion)
	check(1)
	purgeActivity(t, re, used, privacy.PurgeMailboxDeletion)
	check(0)
}

func TestHomeReviewScopesErasureOfRequestReminders(t *testing.T) {
	t.Parallel()
	re, now, unrelated, used, _ := reviewedMail(t)
	reviewWriter(t, re)(`UPDATE activity SET audience='workspace' WHERE id=@id`, pgx.NamedArgs{"id": unrelated})
	user := re.sessionUser(t)
	store := activities.NewStore(re.DB())
	ctx := principal.WithActor(re.wsCtx, principal.Principal{Type: principal.PrincipalSystem, ID: "system:owed_verdict", Permissions: principal.Permissions{RowScope: principal.RowScopeAll}})
	for _, id := range []ids.UUID{unrelated, used} {
		task, _, err := store.LogActivity(ctx, activities.LogActivityInput{
			Kind: "task", Subject: new("Answer the buyer"), SystemText: &systemtext.Message{Subject: systemtext.Prose(systemtext.Quote, "")},
			Source: activities.EmailRequestTaskSource, SourceSystem: new(activities.EmailRequestTaskSource), SourceActivityID: &id, SourceID: new(id.String()), AssigneeID: &user,
		})
		if err != nil {
			t.Fatal(err)
		}
		purgeActivity(t, re, id, privacy.PurgeMailboxDeletion)
		var erased bool
		if err := re.Owner.QueryRow(re.wsCtx, `SELECT system_text #>> '{subject,code}' = 'core.erased' FROM activity WHERE id=@id`, pgx.NamedArgs{"id": task.Id}).Scan(&erased); err != nil || !erased {
			t.Fatalf("reminder erased=%t: %v", erased, err)
		}
		want := lastAdvice
		if id == used {
			want = hiddenAdvice
		}
		checkAdvice(t, re, now, want, 1)
	}
}

func TestRiskHistoryExpiryKeepsHomeAndItsPriorityOrder(t *testing.T) {
	t.Parallel()
	re, now, _, used, _ := reviewedMail(t)
	write := reviewWriter(t, re)
	write(`INSERT INTO deal_risk_day (id, local_day, day_start, day_end, judged_at, captured_by)
		VALUES (@id, @day, @start, @end, @start, 'system:test')`,
		pgx.NamedArgs{
			"id": ids.NewV7(), "day": now.AddDate(0, 0, -100),
			"start": now.AddDate(0, 0, -100), "end": now.AddDate(0, 0, -99),
		})
	svc := compose.NewRetentionServiceFor(re.DB(), nil, slog.Default())
	if err := svc.EvaluateInstallation(principal.SystemActing(re.wsCtx, "system")); err != nil {
		t.Fatal(err)
	}
	var expired, ordered bool
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT NOT EXISTS (SELECT FROM deal_risk_day),
		EXISTS (SELECT FROM home_priority_order WHERE jsonb_array_length(choices)=1)`).Scan(&expired, &ordered); err != nil || !expired || !ordered {
		t.Errorf("risk history expired=%t, priority kept=%t: %v", expired, ordered, err)
	}
	checkAdvice(t, re, now, currentAdvice, 1)
	purgeActivity(t, re, used, privacy.PurgeMailboxDeletion)
	checkAdvice(t, re, now, hiddenAdvice, 1)
}

func TestHomeScrubsUnknownAndUnprovenErasures(t *testing.T) {
	t.Parallel()
	re, _, _ := reviewFixture(t)
	const certificate = `{"retention_action":"erase","policy":"scheduled"}`
	for _, tc := range []struct {
		entity, action, actor, proof string
		scrub                        bool
	}{
		{"raw_capture", "erase", "system", certificate, false},
		{"ai_call_payload", "erase", "system", certificate, false},
		{"report_edition", "erase", "system", certificate, false},
		{"activity", "erase", "system", certificate, true},
		{"unknown", "erase", "system", certificate, true},
		{"deal_risk_day", "erase", "system", "{}", true},
		{"deal_risk_day", "erase", "system", "", true},
		{"deal_risk_day", "erase", "system", `{"retention_action":"erase"}`, true},
		{"deal_risk_day", "erase", "human", certificate, true},
		{"deal_risk_day", "restrict", "system", certificate, true},
		{"deal_risk_day", "anonymize", "system", certificate, true},
	} {
		var scrub bool
		err := re.Owner.QueryRow(re.wsCtx, `SELECT home_scrub_required(@action,@entity,@actor,NULLIF(@proof,'')::jsonb)`,
			pgx.NamedArgs{"action": tc.action, "entity": tc.entity, "actor": tc.actor, "proof": tc.proof}).Scan(&scrub)
		if err != nil || scrub != tc.scrub {
			t.Errorf("%+v: scrub=%t: %v", tc, scrub, err)
		}
	}
}

func TestHomeKeepsTheOtherDealWhenMailIsErased(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	setReviewHours(t, re)
	if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("grant: %d", status)
	}
	now := time.Date(2026, 1, 9, 18, 33, 0, 0, time.UTC)
	stages := apptest.DiscoverSeededPipeline(t, re.AppEnv)
	deal := apptest.CreateOpenDeal(t, re.AppEnv, stages)
	secondReviewDeal(t, re, stages)
	mail := createPrivateMail(t, re, false)
	write := reviewWriter(t, re)
	write(`UPDATE activity SET audience='workspace', created_at=@at, occurred_at=@at WHERE id=@id`, pgx.NamedArgs{"at": now.Add(-time.Hour), "id": mail})
	write(`INSERT INTO activity_link(activity_id,entity_type,deal_id) VALUES (@id,'deal',@deal)`, pgx.NamedArgs{"id": mail, "deal": deal})
	re.brain.Script(`{"final":{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Call about the first deal.","review":""},{"id":"f2","action":"act","why":"Call about the second deal.","review":""}]}}`)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	read := func() *briefapi.HomeReview {
		t.Helper()
		var day briefapi.HomeDeals
		if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &day); status != http.StatusOK || day.Review == nil {
			t.Fatalf("Home returned %d with review %+v", status, day.Review)
		}
		return day.Review
	}
	if before := read(); len(before.Decisions) != 2 {
		t.Fatalf("expected both deals: %+v", before)
	}
	// A review published before separate priority storage has only its own references.
	write("DELETE FROM home_priority_order")
	purgeActivity(t, re, mail, privacy.PurgeMailboxDeletion)
	after := read()
	if after.AsOf == nil || !after.AsOf.Equal(now) || len(after.Decisions) != 1 || after.First == nil || *after.First == "deal:"+deal || *after.First != after.Decisions[0].Obligation || len(re.brain.Calls()) != 1 {
		t.Fatalf("expected the other deal without regeneration: %+v", after)
	}
}

func TestMailErasureLeavesAnotherReadersReviewIntact(t *testing.T) {
	t.Parallel()
	re, now, _, used, _ := reviewedMail(t)
	re.DescribeCompany(t)
	const email, password = "other-sales@example.test", "another-seller-password"
	seat := re.created(t, "/v1/users", integration.AnyMap{"email": email, "display_name": "Other seller", "role": "rep"})
	apptest.SetPasswordByLink(t, re.AppEnv, seat, password)
	other := re.AsSecondSeat(t, email, password)
	if status := other.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("grant: %d", status)
	}
	stages := apptest.DiscoverSeededPipeline(t, re.AppEnv)
	re.created(t, "/v1/deals", integration.AnyMap{"name": "Renewal", "owner_id": seat, "pipeline_id": stages.PipelineID, "stage_id": stages.Open, "source": "manual"})
	if err := re.svc.Tick(re.wsCtx, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	read := func() string {
		t.Helper()
		var body string
		if err := re.Owner.QueryRow(re.wsCtx, `SELECT result::text FROM home_review WHERE user_id=@seller AND result->'Decisions'->0 IS NOT NULL`, pgx.NamedArgs{"seller": seat}).Scan(&body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	before := read()
	purgeActivity(t, re, used, privacy.PurgeMailboxDeletion)
	if read() != before {
		t.Fatal("purging another reader's mail changed this review")
	}
}
