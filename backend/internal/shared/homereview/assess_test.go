// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestOnlyCurrentEvidenceCanAppearInAnUpdate(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	const record = "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00"
	prior := Result{
		At: now, Next: now.Add(time.Hour), Reader: "rep", Revision: "1", Day: "2026-06-17", UsedTools: true,
		Decisions: []Decision{{ID: "lost", Why: "private offer"}, {ID: "open", Why: "private conversation"}},
	}
	in := Input{Reader: "rep", Revision: "1", Day: prior.Day, Prior: &prior, Facts: []Fact{{ID: "open", Kind: "deal", Summary: "Buyer asked for time", Record: record, WaitingUntil: "2026-06-19"}}}
	review, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	if in.Unchanged(now, nil) || strings.Contains(review.Evidence, "private") || strings.Contains(review.Evidence, record) || !strings.Contains(review.Evidence, `"PriorOrder":["f1"]`) {
		t.Fatal(review.Evidence)
	}
	for _, bad := range []string{
		`{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Call again.","review":""}]}`,
		`{"first":"","decisions":[{"id":"f1","action":"wait","why":"See r1.","review":"2026-06-19"}]}`,
		`{"first":"","decisions":[{"id":"f1","action":"wait","why":"Wait.","review":"2026-06-20"}]}`,
		`{"first":"","decisions":[{"id":"f2","action":"wait","why":"Wait.","review":"2026-06-19"}]}`,
	} {
		if out, err := review.Accept(json.RawMessage(bad)); err == nil || !out.Partial {
			t.Fatalf("accepted %s", bad)
		}
	}
	wait := json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"wait","why":"Buyer requested Friday.","review":"2026-06-19"}]}`)
	if out, err := review.Accept(wait); err != nil || out.Partial || out.First != "" {
		t.Fatalf("pause: %+v %v", out, err)
	}
	in.Facts[0].Obligation = true
	in.Facts[0].Due = in.Day
	conflict, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conflict.Accept(wait); err == nil {
		t.Fatal("the pause concealed an earlier deadline")
	}
}

func TestAReaderCannotPromoteAnUnseenOrRepeatedItem(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	r, err := Prepare(Input{Reader: "rep", Revision: "2", Day: "2026-06-17", Facts: []Fact{{ID: "one"}, {ID: "two"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{"first":"f2","decisions":[{"id":"f1","action":"act","why":"Review scope.","review":""}]}`,
		`{"first":"","decisions":[{"id":"f1","action":"routine","why":"Routine.","review":""},{"id":"f1","action":"act","why":"Again.","review":""}]}`,
	} {
		if out, err := r.Accept(json.RawMessage(bad)); err == nil || len(out.Unassessed) != 2 {
			t.Fatal(bad)
		}
	}
	out, err := r.Accept(json.RawMessage(`{"first":"","decisions":[]}`))
	if err != nil || !out.Partial || len(out.Unassessed) != 2 {
		t.Fatalf("missing coverage: %+v %v", out, err)
	}
}

func TestOwnedDealNeedsAdviceEvenWhenNothingIsUrgent(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	review, err := Prepare(Input{Reader: "rep", Revision: "2", Day: "2026-06-17", Facts: []Fact{
		{ID: "own", Kind: "deal", Owner: "me", Summary: "Buyer asked for pricing."},
		{ID: "other", Kind: "deal", Owner: "colleague"},
	}}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"skip", "unknown"} {
		if out, err := review.Accept(json.RawMessage(`{"first":"f2","decisions":[{"id":"f2","action":"check","why":"Ask Sam about pricing.","review":""},{"id":"f1","action":"` + action + `","why":"No news.","review":""}]}`)); err != nil || !out.Partial || out.First != "other" || len(out.Decisions) != 1 || len(out.Unassessed) != 0 {
			t.Fatalf("%s lost the rest of the review: %+v %v", action, out, err)
		}
	}
	result, err := review.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"Check which price the buyer received before calling.","review":""},{"id":"f2","action":"skip","why":"","review":""}]}`))
	if err != nil || result.Partial || result.First != "" || len(result.Decisions) != 2 || result.Decisions[0].Why == "" {
		t.Fatalf("routine advice: %+v %v", result, err)
	}
}

func TestReadProofIgnoresOnlyRequestMetadata(t *testing.T) {
	const original = `{"schema_version":"1","trace_id":"first","freshness":{"last_synced_at":"yesterday","authoritative":true},"warnings":[],"data":{"trace_id":"record","status":"open"}}`
	changed := strings.NewReplacer("first", "next", "yesterday", "today").Replace(original)
	if stableObservation([]byte(original)) != stableObservation([]byte(changed)) {
		t.Fatal("request metadata changed the record")
	}
	for _, pair := range [][2]string{{"open", "closed"}, {"true", "false"}, {"[]", `["limited"]`}, {"record", "private"}} {
		if stableObservation([]byte(original)) == stableObservation([]byte(strings.ReplaceAll(changed, pair[0], pair[1]))) {
			t.Errorf("missed a change to %s", pair[0])
		}
	}
}

func TestOnlyChangedLeadsReachTheModel(t *testing.T) {
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	in := Input{Reader: "reader", Day: "2026-06-15", Revision: "first", Language: "en", Facts: []Fact{
		{Kind: "lead", ID: "lead:a", Summary: "Buyer asked for dates. We answered."},
		{Kind: "lead", ID: "lead:b", Summary: "Partner pitch."},
	}}
	first, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	prior, err := first.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"wait","why":"Check for the buyer's reply.","review":"2026-06-17"},{"id":"f2","action":"skip","why":"Partner pitch.","review":""}]}`))
	if err != nil {
		t.Fatal(err)
	}
	in.Prior = &prior
	in.Day = "2026-06-16"
	in.Revision = "second"
	again, err := Prepare(in, now.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	if again.NeedsModel() || strings.Contains(again.Evidence, "Buyer") || strings.Contains(again.Evidence, "Partner") {
		t.Fatal(again.Evidence)
	}
	prior, err = again.Accept(json.RawMessage(`{"first":"","decisions":[]}`))
	if err != nil || len(prior.Decisions) != 2 || prior.Partial || prior.First != "" {
		t.Fatalf("lost assessment: %+v %v", prior, err)
	}
	in.Day = "2026-06-17"
	in.Facts[1].Summary = "New request."
	next, err := Prepare(in, now.AddDate(0, 0, 2))
	if err != nil {
		t.Fatal(err)
	}
	if !next.NeedsModel() || !strings.Contains(next.Evidence, "New request.") || strings.Contains(next.Evidence, "Buyer") {
		t.Fatal(next.Evidence)
	}
	out, err := next.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"Read new request.","review":""}]}`))
	if err != nil || len(out.Decisions) != 2 || out.Decisions[0].ID != "lead:b" || out.First != "lead:a" || out.Decisions[1].Action != "check" {
		t.Fatalf("wrong date or lead: %+v %v", out, err)
	}
	in.Reader = "other"
	other, err := Prepare(in, now.AddDate(0, 0, 2))
	if err != nil || !strings.Contains(other.Evidence, "Buyer") {
		t.Fatalf("advice crossed readers %v", err)
	}
}

func TestLeadRechecksOnlyWhenCrossingDeadlineOrChangingPolicy(t *testing.T) {
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	in := Input{Reader: "reader", Day: "2026-06-15", Revision: "a", Policy: "initial", Facts: []Fact{{Kind: "lead", ID: "lead:a", Summary: "Visitor asks for a call", Due: "2026-06-15T11:00:00Z"}}}
	initial, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	out, err := initial.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"wait","why":"Review next week.","review":"2026-06-22"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	in.Prior = &out
	for _, tc := range []struct {
		delta  time.Duration
		policy string
		want   bool
	}{{time.Minute, "initial", false}, {time.Hour, "initial", true}, {time.Minute, "new", true}} {
		in.Policy = tc.policy
		r, err := Prepare(in, now.Add(tc.delta))
		if err != nil || r.NeedsModel() != tc.want {
			t.Fatalf("review %+v: %v", tc, err)
		}
	}
}
