// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"fmt"
	"testing"
	"time"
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
	if in.CoversReplacement(result) {
		t.Fatal("dropped an existing priority")
	}
	result.Decisions = append(result.Decisions, prior.Decisions[1])
	if !in.CoversReplacement(result) {
		t.Fatal("rejected complete answer")
	}
	result.Decisions[0].LeadIntent = unclearIntent
	if in.CoversReplacement(result) {
		t.Fatal("accepted unresolved answer")
	}
	for i := range 100 {
		in.Facts = append(in.Facts, Fact{ID: fmt.Sprint(i), Kind: leadKind})
	}
	if _, reset, err := in.Replacement(now); err == nil || reset {
		t.Fatal("allowed partial replacement")
	}
}
