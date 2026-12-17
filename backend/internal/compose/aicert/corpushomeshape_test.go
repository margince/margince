// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/aicert"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/homereview"
)

// A Home case is written by hand, not read from the builder, so this holds the
// shape the builder gives every fact: one summary line, history in entries, a
// mail's words in an entry and a named owner. A case of another shape measures
// a prompt production never sends.
func TestEveryHomeCaseGivesItsFactsTheShapeProductionSends(t *testing.T) {
	census, err := compose.NewTaskCensus()
	if err != nil {
		t.Fatalf("building the task census: %v", err)
	}
	scenarios, err := aicert.LoadCorpus("corpus", census)
	if err != nil {
		t.Fatalf("loading the corpus: %v", err)
	}
	cases := 0
	for _, sc := range scenarios {
		if ai.Task(sc.Task) != ai.TaskHomeReview {
			continue
		}
		cases++
		var fixture struct {
			Facts []homereview.Fact `json:"facts"`
		}
		if err := json.Unmarshal(sc.Fixture, &fixture); err != nil {
			t.Fatalf("%s: reading its facts: %v", sc.Name, err)
		}
		for _, f := range fixture.Facts {
			if strings.Contains(f.Summary, "\n") {
				t.Errorf("%s: fact %s keeps history in its summary; put each touch in entries", sc.Name, f.ID)
			}
			if (f.Kind == "email" || f.Kind == "sent") && len(f.Entries) == 0 {
				t.Errorf("%s: mail fact %s has no entry; its words go in one", sc.Name, f.ID)
			}
			if f.Owner == "" {
				t.Errorf("%s: fact %s names no owner", sc.Name, f.ID)
			}
		}
	}
	if cases == 0 {
		t.Fatal("no Home case in the corpus; the check read nothing")
	}
}
