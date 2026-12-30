// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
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
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestHomeComparisonLeavesThePublishedReviewInCharge(t *testing.T) {
	t.Parallel()
	re, now, deal := reviewFixture(t)
	user := re.sessionUser(t)
	reviewer := re.colleague(t, "reviewer@example.test")
	testworkspace.GrantSystemRole(re.wsCtx, t, re.pool, reviewer.UUID, "admin")
	ctx := re.asRep(reviewer)
	plan := sellerday.ComparisonPlan{Directory: t.TempDir(), Role: "manager", Reader: user.UUID, Reviewer: reviewer.UUID, ID: ids.NewV7(), Start: now, End: now.Add(time.Hour), BudgetMicros: 1000000, MaxCallMicros: 500000, Limit: 1, Minimum: 1}
	if err := os.Chmod(plan.Directory, 0o700); err != nil {
		t.Fatal(err)
	}
	client := ai.NewFakeClient()
	client.Script(`{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Check the offer.","review":""}]}`)
	model, err := compose.NewHomeCandidateModel(ai.FakeRoutingConfig(), ai.TaskLadder(ai.TaskHomeReview)[0], ai.ModelRate{Provider: ai.ProviderFake}, ai.NoRestrictionData{}, client)
	if err != nil {
		t.Fatal(err)
	}
	trial, err := sellerday.NewComparison(plan, func() time.Time { return now }, model)
	if err != nil {
		t.Fatal(err)
	}
	defer trial.Stop()
	meter := sellerday.TrialRecorder{CallRecorder: ai.NewCallMeter(compose.InstallationDB(re.pool)), Rate: func(call ai.Call) (ai.ModelRate, bool) {
		return ai.ModelRate{Provider: call.Provider, ModelID: call.ModelID}, true
	}}
	path, err := compose.NewLocalModelPath(ai.FakeRoutingConfig(), ai.WithFakeClient(re.brain), ai.WithoutResultCache(), ai.WithCallStore(meter))
	if err != nil {
		t.Fatal(err)
	}
	re.svc = re.newService(path, compose.WithHomeReviewer(path.HomeReview), compose.WithHomeComparison(trial))
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	trial.Wait()
	checkAdvice(t, re, now, currentAdvice, 1)
	var stored string
	if err := re.Owner.QueryRow(re.wsCtx, `SELECT payload->>'reason' FROM home_advice_revision
        WHERE widget=@widget AND reader_id=@reader AND subject_id=@deal AND withdrawn_at IS NULL`,
		pgx.StrictNamedArgs{"widget": "trial." + plan.ID.String(), "reader": user.UUID, "deal": deal}).Scan(&stored); err != nil || stored != "Check the offer." {
		t.Fatalf("widget did not publish its independent judgment: %q %v", stored, err)
	}
	report, err := trial.Report(ctx)
	if err != nil || report.Matched != 1 || report.SpentMicros != 0 || report.CandidateCost.Usage.Calls != 1 || report.Baseline.Usage.Calls != 1 || report.CandidateCost.SQL.Statements == 0 {
		t.Fatalf("comparison %+v: %v", report, err)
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
