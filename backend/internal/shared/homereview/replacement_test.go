// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestReplacementRequiresUncertaintyAndCompleteCoverage(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	prior := &Result{
		Reader: "rep", Revision: "same", Inherited: true, UsedTools: true,
		Reads:     []ReadProof{{Ref: "r1"}, {Ref: "r2"}},
		Decisions: []Decision{{ID: "ask", Action: checkFirst, LeadIntent: buyerIntent}, {ID: "order", Action: actNow}},
	}
	in := Input{
		Reader: prior.Reader, Revision: prior.Revision, Day: now.Format(time.DateOnly), Prior: prior,
		Facts: []Fact{{ID: "ask", Kind: leadKind, Obligation: true}, {ID: "order", Kind: "task", Obligation: true}},
	}
	if _, reset, err := in.Replacement(now); err != nil || reset {
		t.Fatalf("reset without uncertainty: %v", err)
	}
	prior.Decisions[0].LeadIntent = unclearIntent
	clean, reset, err := in.Replacement(now)
	if err != nil || !reset || clean.Prior != nil || in.Prior != prior {
		t.Fatalf("expected an isolated replacement: %v", err)
	}
	r, err := Prepare(clean, now)
	if err != nil || !r.CanReadRecord() {
		t.Fatalf("no room for new evidence: %v", err)
	}
	result := Result{Decisions: []Decision{{ID: "ask", Action: actNow, LeadIntent: buyerIntent}}}
	if in.CoversReplacement(clean.Prior, result) {
		t.Fatal("dropped an existing priority")
	}
	result.Decisions = append(result.Decisions, prior.Decisions[1])
	if !in.CoversReplacement(clean.Prior, result) {
		t.Fatal("rejected complete answer")
	}
	result.Decisions[0].LeadIntent = unclearIntent
	if in.CoversReplacement(clean.Prior, result) {
		t.Fatal("accepted unresolved answer")
	}
	for i := range 100 {
		in.Facts = append(in.Facts, Fact{ID: fmt.Sprint(i), Kind: leadKind})
	}
	if fallback, reset, err := in.Replacement(now); err != nil || reset || fallback.Prior != in.Prior {
		t.Fatalf("oversized replacement must keep the ordinary review and its proofs: %v", err)
	}
}

func TestRetryAtCapacityKeepsOnlyIndependentAssessments(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	in := Input{Reader: "rep", Day: now.Format(time.DateOnly)}
	for round := range 5 {
		in.Revision = fmt.Sprint(round)
		var decisions []string
		for range 20 {
			id := len(in.Facts) + 1
			in.Facts = append(in.Facts, Fact{ID: fmt.Sprintf("lead:%d", id), Kind: leadKind, Summary: "Vendor pitch."})
			decisions = append(decisions, fmt.Sprintf(`{"id":"f%d","action":"skip","why":"Vendor pitch."}`, id))
		}
		r, err := Prepare(in, now)
		if err != nil {
			t.Fatal(err)
		}
		out, err := r.Accept([]byte(`{"first":"","decisions":[` + strings.Join(decisions, ",") + `]}`))
		if err != nil || len(out.Decisions) != len(in.Facts) {
			t.Fatalf("batch %d: %v", round, err)
		}
		in.Prior = &out
	}
	mail := ids.NewV7().String()
	ask := Fact{BuyerEvidence: []string{"Please confirm our date."}, Entries: []Entry{{Record: mail, Head: "RECEIVED", Text: "Please confirm our date."}}, ID: "lead:ask", Kind: leadKind, Record: ids.NewV7().String(), Obligation: true, Summary: "Please confirm our date."}
	in.Facts = append(in.Facts, ask)
	in.Revision = "buyer"
	r, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	r.Observation([]byte(fmt.Sprintf(`{"record_type":"lead","id":%q}`, ask.Record)), []byte(`{"title":"Order"}`))
	r.Observation([]byte(fmt.Sprintf(`{"record_type":"activity","id":%q}`, mail)), []byte(`{"title":"Meeting"}`))
	mixed, err := r.Accept([]byte(`{"first":"f101","decisions":[{"id":"f101","action":"check","why":"Check the date.","lead_intent":"unclear"}]}`))
	if err != nil || len(mixed.Reads) != MaxReadProofs || !in.CanPublish(mixed) {
		t.Fatalf("initial mixed result: %v", err)
	}
	in.Prior = &mixed
	next, retry, err := in.Replacement(now)
	if err != nil || !retry {
		t.Fatalf("independent leads blocked replacement: %v", err)
	}
	fresh, err := Prepare(next, now)
	if err != nil || !fresh.CanReadRecord() || len(fresh.reused) != 100 || strings.Contains(fresh.Evidence, "Vendor") || strings.Contains(fresh.Evidence, "f101") {
		t.Fatalf("unexpected replacement evidence: %v", err)
	}
	out, err := fresh.Accept([]byte(`{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Confirm the date.","lead_intent":"buyer"}]}`))
	if err != nil || len(out.Decisions) != 101 || out.UsedTools || !in.CanPublish(out) || !in.CoversReplacement(next.Prior, out) || !slices.Equal(mixed.Decisions[1:], out.Decisions[1:]) {
		t.Fatalf("lost coverage: %d %v", len(out.Decisions), err)
	}
	if in.CoversReplacement(in.Prior, out) {
		t.Fatal("accepted inherited advice from a mixed candidate")
	}
	in.Facts[0].Summary = "The vendor placed an order."
	changed, retry, err := in.Replacement(now)
	if err != nil || !retry {
		t.Fatalf("retry after edit: %v", err)
	}
	r, err = Prepare(changed, now)
	if err != nil || len(r.reused) != 99 || !strings.Contains(r.Evidence, "placed an order") {
		t.Fatalf("stale vendor advice: %v", err)
	}
}
