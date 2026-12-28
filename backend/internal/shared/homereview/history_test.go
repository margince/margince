// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"reflect"
	"testing"
)

func TestPublicationKeepsOnlyRankAndDisposition(t *testing.T) {
	prior := Result{Reader: "seller", Revision: "morning", Decisions: []Decision{{ID: "proposal", Action: "act"}, {ID: "question", Action: "check"}, {ID: "diagram", Action: "act"}}}
	current := Result{Reader: "seller", Revision: "later", First: "diagram", Decisions: []Decision{{ID: "diagram", Action: "act", Why: "private note", Evidence: "message"}, {ID: "question", Action: "wait", Why: "private date"}}}
	want := map[string]any{
		"priorities": []priorityMark{{1, "act", true}},
		"retired":    []priorityMark{{1, "outside_review", false}, {2, "wait", false}},
	}
	if got := current.PriorityHistory(&prior); !reflect.DeepEqual(got, want) {
		t.Fatalf("audit = %+v", got)
	}
	prior.Reader = "other"
	if !reflect.DeepEqual(current.PriorityHistory(&prior), current.PriorityHistory(nil)) {
		t.Fatal("linked unrelated reviews")
	}
}
