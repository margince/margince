// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// runHomeTrial publishes one live review and answers it with the candidate.
func runHomeTrial(t *testing.T, re *runnerEnv, now time.Time, answer string, before ...func(widget string)) (*sellerday.Comparison, sellerday.ComparisonPlan, context.Context) {
	t.Helper()
	trial, plan, ctx := startHomeTrial(t, re, func() time.Time { return now }, ai.NewFakeClient().Script(answer))
	for _, seed := range before {
		seed("trial." + plan.ID.String())
	}
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	trial.Wait()
	return trial, plan, ctx
}

func startHomeTrial(t *testing.T, re *runnerEnv, clock func() time.Time, client *ai.FakeClient) (*sellerday.Comparison, sellerday.ComparisonPlan, context.Context) {
	t.Helper()
	now := clock()
	reviewer := re.colleague(t, "reviewer@example.test")
	reviewWriter(t, re)(`WITH reviewer AS (
  INSERT INTO role (key,name,permissions) SELECT 'reviewer','Reviewer',permissions FROM role WHERE key='admin' RETURNING id
) INSERT INTO role_assignment (role_id,user_id) SELECT id,@user FROM reviewer`, pgx.StrictNamedArgs{"user": reviewer.UUID})
	plan := sellerday.ComparisonPlan{Directory: t.TempDir(), Role: "manager", Reader: re.sessionUser(t).UUID, Reviewer: reviewer.UUID, ID: ids.NewV7(), Start: now, End: now.Add(72 * time.Hour), BudgetMicros: 1000000, MaxCallMicros: 500000, Limit: 3, Minimum: 1}
	if err := os.Chmod(plan.Directory, 0o700); err != nil {
		t.Fatal(err)
	}
	models := compose.HomeComparisonModels{Routing: ai.FakeRoutingConfig(), Tier: ai.TaskLadder(ai.TaskHomeReview)[0], Live: re.brain, Candidate: client}
	trial, service, err := compose.NewHomeComparisonRun(t.Context(), re.pool, models, plan, clock, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(trial.Stop)
	re.svc = service
	return trial, plan, re.asRep(reviewer)
}

func TestHomeComparisonLeavesThePublishedReviewInCharge(t *testing.T) {
	t.Parallel()
	re, now, deal := reviewFixture(t)
	user := re.sessionUser(t)
	trial, plan, ctx := runHomeTrial(t, re, now, `{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Check the offer.","review":""}]}`)
	checkAdvice(t, re, now, currentAdvice, 1)
	var stored string
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT payload->>'reason' FROM home_advice_revision
        WHERE widget=@widget AND reader_id=@reader AND subject_id=@deal AND withdrawn_at IS NULL`,
		pgx.StrictNamedArgs{"widget": "trial." + plan.ID.String(), "reader": user.UUID, "deal": deal}).Scan(&stored); err != nil || stored != "Check the offer." {
		t.Fatalf("widget did not publish its independent judgment: %q %v", stored, err)
	}
	var attempts int
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT count(*) FROM system_log WHERE action='home_processor_attempt' AND detail->>'component'=@component AND detail->>'status'='completed' AND detail->>'job'=@job`, pgx.StrictNamedArgs{"component": sellerday.ReviewProcessor, "job": compose.AgentSchedulerArgs{}.Kind()}).Scan(&attempts); err != nil || attempts != 1 {
		t.Fatalf("one live review should produce one attempt: %d %v", attempts, err)
	}
	report, err := trial.Report(ctx)
	if err != nil || report.Matched != 1 || report.SpentMicros != 0 || report.CandidateCost.Usage.Calls != 1 || report.Baseline.Usage.Calls != 1 || report.CandidateCost.SQL.Statements == 0 {
		t.Fatalf("comparison %+v: %v", report, err)
	}
	if report.FreshStart.Matched != 1 || report.FreshStart.LiveCost.Usage.Calls != 1 || report.FreshStart.CandidateCost.Usage.Calls != 1 {
		t.Fatalf("the first review had no earlier answer, so it is a fresh start: %+v", report.FreshStart)
	}
	if _, err := trial.Examples(re.asRep(user)); err == nil {
		t.Fatal("reader could see the blind review")
	}
	examples, err := trial.Examples(ctx)
	if err != nil || len(examples) != 1 || strings.Contains(examples[0].Evidence, "Confirm the date.") {
		t.Fatalf("examples %d: %v", len(examples), err)
	}
	pair, err := trial.Compare(ctx, examples[0].ID, []sellerday.ReferenceAction{{Fact: "f1", Expected: "Check whether the offer has a date.", Evidence: "Open deal", Required: true}})
	if err != nil || len(pair[0].Decisions) != 1 || len(pair[1].Decisions) != 1 || pair[0].Decisions[0].Why == pair[1].Decisions[0].Why {
		t.Fatalf("independent judgments %+v: %v", pair, err)
	}
	assertExportedCase(ctx, t, trial, "Confirm the date.", "Check the offer.")

	secondReviewDeal(t, re, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	if _, err := trial.Compare(ctx, examples[0].ID, nil); err != nil {
		t.Fatalf("unrelated new deal hid the original evidence: %v", err)
	}
	if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": false}, nil, nil); status != http.StatusOK {
		t.Fatalf("revoke: %d", status)
	}
	if _, err := trial.Compare(ctx, examples[0].ID, nil); err == nil {
		t.Fatal("revoked reader recovered the evidence")
	}
}

func assertExportedCase(ctx context.Context, t *testing.T, trial *sellerday.Comparison, live, candidate string) {
	t.Helper()
	got := exportedCases(ctx, t, trial, 1)[0]
	if !got.FreshStart || got.Failed || got.Evidence == "" || len(got.Live.Decisions) != 1 || len(got.Candidate.Decisions) != 1 ||
		got.Live.Decisions[0].Why != live || got.Candidate.Decisions[0].Why != candidate || got.CandidateCost.Usage.Calls != 1 {
		t.Fatalf("exported case %+v", got)
	}
}

func exportedCases(ctx context.Context, t *testing.T, trial *sellerday.Comparison, count int) []sellerday.CaseExport {
	t.Helper()
	_, path, err := trial.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases []sellerday.CaseExport
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases) != count {
		t.Fatalf("export %s: %v", raw, err)
	}
	return cases
}

func TestHomeComparisonRunNeedsAPriceBeforeThePlanOpens(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	routing := ai.FakeRoutingConfig()
	routing.Tiers = maps.Clone(routing.Tiers)
	routing.Tiers[ai.TierFrontier] = ai.ProviderConfig{Provider: "openai_compatible", Model: "home-reviewer-unpriced"}
	user := re.sessionUser(t).UUID
	now := clocktest.Now(t)
	plan := sellerday.ComparisonPlan{
		Directory: t.TempDir(), Role: "rep", Reader: user, Reviewer: ids.NewV7(), ID: ids.NewV7(),
		Start: now, End: now.Add(time.Hour), BudgetMicros: 2, MaxCallMicros: 1, Limit: 1, Minimum: 1,
	}
	if err := os.Chmod(plan.Directory, 0o700); err != nil {
		t.Fatal(err)
	}
	models := compose.HomeComparisonModels{Routing: routing, Tier: ai.TierFrontier}
	if _, _, err := compose.NewHomeComparisonRun(t.Context(), re.pool, models, plan, func() time.Time { return now }, slog.Default()); err == nil || !strings.Contains(err.Error(), "home-reviewer-unpriced") {
		t.Fatalf("a run opened without a price for the reviewer: %v", err)
	}
	if opened, err := os.ReadDir(plan.Directory); err != nil || len(opened) != 0 {
		t.Fatalf("the refused run claimed its plan: %v %v", opened, err)
	}
	if found, err := compose.HomeComparisonMember(t.Context(), re.pool, "Runner@Fable.TEST"); err != nil || found != user {
		t.Fatalf("the sign-in email named %s, want %s: %v", found, user, err)
	}
	if _, err := compose.HomeComparisonMember(t.Context(), re.pool, "nobody@fable.test"); err == nil {
		t.Fatal("an unknown email named a member")
	}
}

func TestHomeComparisonShowsLeadContextOnBothSides(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	setReviewHours(t, re)
	now := recentKolkataMidnight(t, 0)
	lead := re.created(t, "/v1/leads", integration.AnyMap{"owner_id": re.sessionUser(t).String(), "source": "manual", "email": "casey@example.test", "full_name": "Casey Lane"})
	note := re.created(t, "/v1/activities", integration.AnyMap{
		"kind": "note", "source": "manual", "subject": "Budget review", "body": "Casey will decide after the next budget meeting.",
		"occurred_at": now.Add(-time.Hour).Format(time.RFC3339), "links": []integration.AnyMap{{"entity_type": "lead", "entity_id": lead}},
	})
	reviewWriter(t, re)("UPDATE activity SET created_at=occurred_at WHERE id=@id", pgx.NamedArgs{"id": note})
	if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("grant: %d", status)
	}
	const answer = `{"first":"","decisions":[{"id":"f1","action":"routine","why":"The budget is open.","lead_intent":"prospect","lead_engagement":"networking","what_happened":"Casey named a budget meeting.","next_step":"Ask for the meeting date."}]}`
	re.brain.Script(`{"final":` + answer + `}`)
	trial, _, ctx := runHomeTrial(t, re, now, answer)
	examples, err := trial.Examples(ctx)
	if err != nil || len(examples) != 1 {
		t.Fatalf("examples %d: %v", len(examples), err)
	}
	pair, err := trial.Compare(ctx, examples[0].ID, []sellerday.ReferenceAction{{Fact: "f1", Expected: "Ask for the date.", Evidence: "Budget review", Required: true}})
	if err != nil || len(pair[0].Decisions) != 1 || len(pair[1].Decisions) != 1 {
		t.Fatalf("pair %+v: %v", pair, err)
	}
	if pair[0].Decisions[0] != pair[1].Decisions[0] || pair[0].Decisions[0].NextStep != "Ask for the meeting date." {
		t.Fatalf("the same judgment reads differently on each side: %+v", pair)
	}
}

func TestHomeComparisonRunsOnRecordsWithManySources(t *testing.T) {
	t.Parallel()
	re, now, deal := reviewFixture(t)
	owner := re.sessionUser(t).String()
	for i := range 33 {
		contact := re.created(t, "/v1/contacts", integration.AnyMap{"full_name": fmt.Sprintf("Buyer %d", i), "source": "manual", "emails": []integration.AnyMap{{"email": fmt.Sprintf("buyer%d@acre.test", i), "email_type": "work", "is_primary": true}}})
		re.created(t, "/v1/relationships", integration.AnyMap{"kind": "deal_stakeholder", "contact_id": contact, "deal_id": deal, "source": "manual"})
	}
	company := re.created(t, "/v1/companies", integration.AnyMap{"display_name": "Acre", "source": "manual"})
	project := re.created(t, "/v1/projects", integration.AnyMap{"name": "Rollout", "company_id": company, "source": "manual"})
	re.created(t, "/v1/activities", integration.AnyMap{
		"kind": "task", "source": "manual", "subject": "Send the plan", "assignee_id": owner,
		"links": []integration.AnyMap{{"entity_type": "project", "entity_id": project}},
	})
	const answer = `{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Send the plan.","review":""},{"id":"f2","action":"check","why":"Confirm the date.","review":""}]}`
	re.brain = ai.NewFakeClient().Script(`{"final":` + answer + `}`)
	trial, plan, ctx := runHomeTrial(t, re, now, answer)
	report, err := trial.Report(ctx)
	if err != nil || report.Eligible != 1 || report.Matched != 1 || report.Failed != 0 {
		t.Fatalf("comparison %+v: %v", report, err)
	}
	var most int
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT max(jsonb_array_length(evidence)) FROM home_advice_revision WHERE widget=@widget`,
		pgx.StrictNamedArgs{"widget": "trial." + plan.ID.String()}).Scan(&most); err != nil || most != 32 {
		t.Fatalf("the deal's line cites %d sources: %v", most, err)
	}
}

func TestHomeComparisonRefusesLinesItCannotSaveBeforePaying(t *testing.T) {
	t.Parallel()
	re, now, _ := reviewFixture(t)
	seedAdviceHeads(t, re, now, "trial.earlier", ids.Nil, 255, false)
	secondReviewDeal(t, re, apptest.DiscoverSeededPipeline(t, re.AppEnv))
	const answer = `{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Confirm the date.","review":""},{"id":"f2","action":"check","why":"Confirm the price.","review":""}]}`
	re.brain = ai.NewFakeClient().Script(`{"final":` + answer + `}`)
	trial, _, ctx := runHomeTrial(t, re, now, answer)
	report, err := trial.Report(ctx)
	if err != nil || report.Eligible != 1 || report.Failed != 1 || report.CandidateCost.Usage.Calls != 0 {
		t.Fatalf("a full panel still paid for an answer: %+v %v", report, err)
	}
}

// seedAdviceHeads saves lines on the given deal, or on unknown ones for ids.Nil.
func seedAdviceHeads(t *testing.T, re *runnerEnv, now time.Time, widget string, deal ids.UUID, count int, retired bool) {
	t.Helper()
	if _, err := re.Owner.Exec(re.wsCtx, `INSERT INTO home_advice_revision
 (id,reader_id,passport_id,widget,subject_type,subject_id,purpose,source_id,revision,generation,schema_version,
 facts_key,ruleset,evidence,payload,judged_at,published_at,good_until,max_age_seconds,access_stamp,withdrawn_at)
 SELECT gen_random_uuid(),g.user_id,g.passport_id,@widget,'deal',subject,'priority',subject,1,1,2,'f','r','[]','{}',@now,@now,@now::timestamptz+interval '1 hour',3600,decode(repeat('00',32),'hex'),
 CASE WHEN @retired THEN @now::timestamptz END
 FROM agent_standing_grant g, (SELECT coalesce(nullif(@deal,'00000000-0000-0000-0000-000000000000'::uuid),gen_random_uuid()) AS subject FROM generate_series(1,@count)) AS subjects
 WHERE g.user_id=@reader AND g.state='granted'`,
		pgx.StrictNamedArgs{"reader": re.sessionUser(t).UUID, "widget": widget, "deal": deal, "count": count, "retired": retired, "now": now}); err != nil {
		t.Fatal(err)
	}
}

func TestHomeComparisonCountsARetiredLineOnce(t *testing.T) {
	t.Parallel()
	for _, retired := range []string{"first", "second"} {
		for others, fits := range map[int]bool{2558: true, 2559: false} {
			t.Run(fmt.Sprintf("%s deal retired beside %d", retired, others), func(t *testing.T) {
				t.Parallel()
				re, now, first := reviewFixture(t)
				secondReviewDeal(t, re, apptest.DiscoverSeededPipeline(t, re.AppEnv))
				var line ids.UUID
				if err := re.Owner.QueryRow(re.wsCtx, `SELECT id FROM deal WHERE (id=@first)=@match`, pgx.StrictNamedArgs{"first": first, "match": retired == "first"}).Scan(&line); err != nil {
					t.Fatal(err)
				}
				const answer = `{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Confirm the date.","review":""},{"id":"f2","action":"check","why":"Confirm the price.","review":""}]}`
				re.brain = ai.NewFakeClient().Script(`{"final":` + answer + `}`)
				trial, _, ctx := runHomeTrial(t, re, now, answer, func(widget string) {
					seedAdviceHeads(t, re, now, "trial.earlier", ids.Nil, others, true)
					seedAdviceHeads(t, re, now, widget, line, 1, true)
				})
				report, err := trial.Report(ctx)
				if err != nil || (report.Matched == 1) != fits || (report.CandidateCost.Usage.Calls == 1) != fits {
					t.Fatalf("fits=%t: %+v %v", fits, report, err)
				}
			})
		}
	}
}

func TestHomeComparisonRechecksSharedDealAccess(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"account transferred", "own rows only", "no company read", "masked amount"} {
		t.Run(change, func(t *testing.T) {
			t.Parallel()
			re, now, deal := reviewFixture(t)
			owner := re.colleague(t, "salesperson@example.test")
			testworkspace.GrantSystemRole(re.wsCtx, t, re.pool, owner.UUID, "rep")
			if status := re.Call(t, http.MethodPatch, "/v1/deals/"+deal, integration.AnyMap{"owner_id": owner.String()}, nil, nil); status != http.StatusOK {
				t.Fatalf("delegate deal: %d", status)
			}
			trial, _, ctx := runHomeTrial(t, re, now, `{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Check the offer.","review":""}]}`)
			write := reviewWriter(t, re)
			examples, err := trial.Examples(ctx)
			if err != nil || len(examples) != 1 || !strings.Contains(examples[0].Evidence, `"reader_role":"account_owner"`) {
				t.Fatalf("expected the account owner's team deal, got %d examples: %v", len(examples), err)
			}
			switch change {
			case "account transferred":
				var company string
				if err := re.Owner.QueryRow(re.wsCtx, "SELECT company_id::text FROM deal WHERE id=@key", pgx.StrictNamedArgs{"key": deal}).Scan(&company); err != nil {
					t.Fatal(err)
				}
				if status := re.Call(t, http.MethodPatch, "/v1/companies/"+company, integration.AnyMap{"owner_id": owner.String()}, nil, nil); status != http.StatusOK {
					t.Fatalf("transfer company: %d", status)
				}
			case "own rows only":
				write(`UPDATE role SET permissions=jsonb_set(permissions,'{row_scope}','"own"') WHERE key='reviewer'`)
			case "no company read":
				write(`UPDATE role SET permissions=jsonb_set(permissions,'{objects,company,read}','false') WHERE key='reviewer'`)
			case "masked amount":
				write(`INSERT INTO field_mask (role_key,object,field,condition) VALUES ('reviewer','deal','amount_minor','always')`)
			}
			if remaining, err := trial.Examples(ctx); err != nil || len(remaining) != 0 {
				t.Fatalf("after access narrowed got %d examples: %v", len(remaining), err)
			}
		})
	}
}

func TestHomeComparisonIncludesTheReadersTaskOnAnUnassignedLead(t *testing.T) {
	t.Parallel()
	re, now, _ := reviewFixture(t)
	lead := re.created(t, "/v1/leads", integration.AnyMap{"source": "manual", "email": "casey@example.test", "full_name": "Casey Lane"})
	reviewWriter(t, re)(`UPDATE lead SET owner_id=NULL WHERE id=@lead`, pgx.StrictNamedArgs{"lead": lead})
	re.created(t, "/v1/activities", integration.AnyMap{
		"kind": "task", "source": "manual", "subject": "Send the plan", "assignee_id": re.sessionUser(t).String(),
		"links": []integration.AnyMap{{"entity_type": "lead", "entity_id": lead}},
	})
	const answer = `{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Send the plan.","review":""},{"id":"f2","action":"check","why":"Confirm the date.","review":""}]}`
	re.brain = ai.NewFakeClient().Script(`{"final":` + answer + `}`)
	trial, _, ctx := runHomeTrial(t, re, now, answer)
	examples, err := trial.Examples(ctx)
	if err != nil || len(examples) != 1 || !strings.Contains(examples[0].Evidence, "Send the plan") {
		t.Fatalf("expected the task on the unassigned lead, got %d examples: %v", len(examples), err)
	}
}

const oneDealAnswer = `{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Confirm the date.","review":""}]}`

func TestHomeComparisonRechecksOnlyTheChangedDeal(t *testing.T) {
	t.Parallel()
	re, start, deal := reviewFixture(t)
	stages := apptest.DiscoverSeededPipeline(t, re.AppEnv)
	var decisions []string
	for i := 1; i <= 20; i++ {
		if i > 1 {
			secondReviewDeal(t, re, stages)
		}
		decisions = append(decisions, fmt.Sprintf(`{"id":"f%d","action":"check","why":"Confirm the date.","review":""}`, i))
	}
	full := `{"first":"f1","decisions":[` + strings.Join(decisions, ",") + `]}`
	live := `{"final":` + full + `}`
	re.brain = ai.NewFakeClient().Script(live, live, live)
	client := ai.NewFakeClient().Script(full, oneDealAnswer)
	now := start
	trial, plan, ctx := startHomeTrial(t, re, func() time.Time { return now }, client)
	tick := func(matched, calls, written int) {
		t.Helper()
		if err := re.svc.Tick(re.wsCtx, now); err != nil {
			t.Fatal(err)
		}
		trial.Wait()
		r, err := trial.Report(ctx)
		if err != nil || r.Matched != matched || r.EligibleLines != 20*matched || r.Baseline.Requests != matched ||
			r.CandidateCost.ZeroRequestCases != matched-calls || r.CandidateCost.Requests != calls || len(client.Calls()) != calls {
			t.Fatalf("at %s expected %d pairs and %d requests: %+v %v", now, matched, calls, r, err)
		}
		var revisions int
		if err := re.Owner.QueryRow(re.wsCtx, "SELECT count(*) FROM home_advice_revision WHERE widget=@widget", pgx.StrictNamedArgs{"widget": "trial." + plan.ID.String()}).Scan(&revisions); err != nil || revisions != written {
			t.Fatalf("got %d revisions, want %d: %v", revisions, written, err)
		}
	}
	tick(1, 1, 20)
	now = start.Add(25 * time.Hour)
	tick(2, 1, 20)
	reused := 0
	for _, item := range exportedCases(ctx, t, trial, 2) {
		if item.CandidateCost.ZeroRequestCases == 1 && item.RequestEvidence == "" && len(item.Candidate.Decisions) == 20 {
			reused++
		}
	}
	if reused != 1 {
		t.Fatalf("expected one reused portfolio, got %d", reused)
	}
	if status := re.Call(t, http.MethodPatch, "/v1/deals/"+deal, integration.AnyMap{"name": "Atlas delivery"}, nil, nil); status != http.StatusOK {
		t.Fatalf("rename deal: %d", status)
	}
	if err := (sellerday.Scheduler{DB: compose.InstallationDB(re.pool)}).Refresh(re.asRep(re.sessionUser(t)), now.Add(45*time.Minute)); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	tick(3, 2, 21)
	last := string(client.Calls()[1].Payload)
	if !strings.Contains(last, "Atlas delivery") || strings.Contains(last, "Birch renewal") {
		t.Fatal("wrong evidence on the isolated request")
	}
	for _, item := range exportedCases(ctx, t, trial, 3) {
		if !strings.Contains(item.Evidence, "Atlas delivery") {
			continue
		}
		if item.LiveCost.Requests != 1 || item.CandidateCost.Requests != 1 || !strings.Contains(item.Evidence, "Birch renewal") ||
			!strings.Contains(item.RequestEvidence, "Atlas delivery") || strings.Contains(item.RequestEvidence, "Birch renewal") {
			t.Fatal("export must separate the full portfolio from the single changed deal")
		}
		return
	}
	t.Fatal("export omitted the changed deal")
}

func TestHomeComparisonAsksAgainWhenASavedLineNamesYesterdaysTomorrow(t *testing.T) {
	t.Parallel()
	re, start, _ := reviewFixture(t)
	const dated = `{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Call the buyer tomorrow.","review":""}]}`
	client := ai.NewFakeClient().Script(dated, oneDealAnswer)
	now := start
	trial, _, ctx := startHomeTrial(t, re, func() time.Time { return now }, client)
	for matched := 1; matched <= 2; matched++ {
		if err := re.svc.Tick(re.wsCtx, now); err != nil {
			t.Fatal(err)
		}
		trial.Wait()
		report, err := trial.Report(ctx)
		if err != nil || report.Matched != matched || report.Failed != 0 || len(client.Calls()) != matched {
			t.Fatalf("at %s want %d answered cases: %+v %v", now, matched, report, err)
		}
		now = now.Add(25 * time.Hour)
	}
}
