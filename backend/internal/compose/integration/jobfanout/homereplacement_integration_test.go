// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/shared/homereview"
)

func TestHomeReviewRetriesAnUnclearRequestOncePerRevision(t *testing.T) {
	t.Parallel()
	t.Run("resolved", reviewRetry{resolve: true}.run)
	t.Run("independent advice", reviewRetry{resolve: true, independent: true}.run)
	t.Run("still unclear", reviewRetry{}.run)
}

type reviewRetry struct{ resolve, independent bool }

func (scenario reviewRetry) run(t *testing.T) {
	re := setupRunner(t)
	setReviewHours(t, re)
	owner := re.sessionUser(t)
	seller := re.asRep(owner)
	scheduler := sellerday.Scheduler{DB: compose.InstallationDB(re.pool)}
	service := re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	now := time.Date(2026, 1, 9, 18, 33, 0, 0, time.UTC)
	if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatal(status)
	}
	tick := func() homereview.Result {
		t.Helper()
		if err := service.Tick(re.wsCtx, now); err != nil {
			t.Fatal(err)
		}
		var raw []byte
		if err := re.Owner.QueryRow(re.wsCtx, "SELECT result FROM home_review").Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var result homereview.Result
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	var retained []homereview.Decision
	if scenario.independent {
		now = now.Add(-24 * time.Hour)
		vendor := re.created(t, "/v1/leads", integration.AnyMap{"owner_id": owner.String(), "source": "manual", "email": "vendor@offer.test", "full_name": "Dale Turner"})
		note := re.created(t, "/v1/activities", integration.AnyMap{
			"kind": "note", "source": "manual", "subject": "Vendor demonstration", "body": "Offers training services.",
			"occurred_at": now.Add(-time.Hour).Format(time.RFC3339), "links": []integration.AnyMap{{"entity_type": "lead", "entity_id": vendor}},
		})
		if _, err := re.Owner.Exec(re.wsCtx, "UPDATE activity SET created_at=occurred_at WHERE id=$1", note); err != nil {
			t.Fatal(err)
		}
		re.brain.Script(`{"final":{"first":"","decisions":[{"id":"f1","action":"skip","why":"Vendor offers training.","lead_intent":"vendor"}]}}`)
		retained = tick().Decisions
		if len(retained) != 1 || retained[0].ID != "lead:"+vendor || retained[0].LeadIntent != "vendor" {
			t.Fatalf("expected vendor advice, got %+v", retained)
		}
		now = now.Add(24 * time.Hour)
	}
	lead := re.created(t, "/v1/leads", integration.AnyMap{"owner_id": owner.String(), "source": "manual", "email": "buyer@acre.test", "full_name": "Casey Lane"})
	activity := re.created(t, "/v1/activities", integration.AnyMap{
		"kind": "email", "direction": "inbound", "source": "manual", "subject": "Can you confirm?", "body": "Please confirm the date.",
		"occurred_at": now.Add(-time.Hour).Format(time.RFC3339), "links": []integration.AnyMap{{"entity_type": "lead", "entity_id": lead}},
	})
	if _, err := re.Owner.Exec(re.wsCtx, "UPDATE activity SET created_at=occurred_at WHERE id=$1", activity); err != nil {
		t.Fatal(err)
	}
	stages := apptest.DiscoverSeededPipeline(t, re.AppEnv)
	company := re.created(t, "/v1/companies", integration.AnyMap{"display_name": "Air", "source": "manual", "owner_id": owner.String()})
	for _, name := range []string{"Order", "Price"} {
		re.created(t, "/v1/deals", integration.AnyMap{"name": name, "pipeline_id": stages.PipelineID, "stage_id": stages.Open, "company_id": company, "owner_id": owner.String(), "source": "manual"})
	}
	const answer = `{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Check the date.","review":"","lead_intent":"unclear"},{"id":"f2","action":"check","why":"Confirm the order.","review":""},{"id":"f3","action":"check","why":"Confirm the price.","review":""}]}}`
	re.brain.Script(`{"tool":"read_record","args":{"record_type":"deal","id":"r3"}}`, answer)
	first := tick()
	if len(first.Reads) != 1 {
		t.Fatal("missing reads")
	}
	now = now.Add(24 * time.Hour)
	const deals = `{"final":{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Confirm the order.","review":""},{"id":"f2","action":"check","why":"Confirm the price.","review":""}]}}`
	re.brain.Script(`{"tool":"read_record","args":{"record_type":"deal","id":"r4"}}`, deals)
	if err := scheduler.Refresh(seller, now); err != nil {
		t.Fatal(err)
	}
	mixed := tick()
	if !mixed.Inherited || len(mixed.Reads) != 2 {
		t.Fatal("no inherited assessment")
	}
	refresh := func(after time.Duration, reply ...string) homereview.Result {
		t.Helper()
		now = now.Add(after)
		if err := scheduler.Refresh(seller, now); err != nil {
			t.Fatal(err)
		}
		re.brain.Script(reply...)
		return tick()
	}
	resolved := strings.Replace(answer, "unclear", "prospect", 1)
	checkResolved := func(result homereview.Result) {
		t.Helper()
		if !result.At.Equal(now) || result.ReplacementAttempted || result.Inherited != scenario.independent || len(result.Reads) != 0 {
			t.Fatalf("unexpected retry state at %v, inherited %t, reads %d", result.At, result.Inherited, len(result.Reads))
		}
		if len(result.Decisions) != 3+len(retained) || !slices.Equal(retained, result.Decisions[3:]) {
			t.Fatalf("changed unrelated advice: %+v", result.Decisions)
		}
		if !slices.ContainsFunc(result.Decisions, func(d homereview.Decision) bool { return d.ID == "lead:"+lead && d.LeadIntent == "prospect" }) {
			t.Fatalf("missing resolution: %+v", result.Decisions)
		}
	}
	if scenario.resolve {
		calls := len(re.brain.Calls())
		checkResolved(refresh(time.Hour, resolved))
		if delta := len(re.brain.Calls()) - calls; delta != 1 {
			t.Fatalf("retry used %d provider calls", delta)
		}
		return
	}
	mixed.ReplacementAttempted = true
	re.brain.Script(answer)
	for _, wantCalls := range []int{1, 0} {
		calls := len(re.brain.Calls())
		kept := refresh(time.Hour)
		if !reflect.DeepEqual(kept, mixed) || len(re.brain.Calls())-calls != wantCalls {
			t.Fatalf("review prepared at %v, want %v, got %d model calls, want %d", kept.At, mixed.At, len(re.brain.Calls())-calls, wantCalls)
		}
	}
	tomorrow := refresh(24*time.Hour, deals)
	if !tomorrow.ReplacementAttempted || !tomorrow.At.Equal(now) {
		t.Fatal("lost retry state after midnight")
	}
	if !slices.Equal(tomorrow.Reads, first.Reads) {
		t.Fatal("the later deal became a dependency of the earlier lead")
	}
	revise := func(read homereview.ReadProof) {
		t.Helper()
		for id, ref := range mixed.Labels.Records {
			if ref == read.Ref {
				reviewWriter(t, re)(`UPDATE deal SET name=name || ' revised' WHERE id=@id`, pgx.NamedArgs{"id": id})
				return
			}
		}
		t.Fatalf("missing deal alias %s", read.Ref)
	}
	revise(mixed.Reads[1])
	untouched := refresh(time.Hour, deals)
	if !untouched.At.Equal(now) || !untouched.ReplacementAttempted || !slices.Equal(untouched.Reads, first.Reads) || !slices.Contains(untouched.Decisions, first.Decisions[0]) {
		t.Fatal("changing an unrelated deal reopened the buyer assessment")
	}
	revise(first.Reads[0])
	// The prior review kept f1 and f2 for the two deals.
	checkResolved(refresh(time.Hour, strings.NewReplacer("f1", "f3", "f3", "f1").Replace(resolved)))
}
