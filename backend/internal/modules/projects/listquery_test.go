// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package projects

import (
	"context"
	"testing"
)

// A search of only spaces is no search: it leaves the list unfiltered rather
// than matching nothing. A real term is matched without its outer spaces.
func TestTheProjectListSearchIgnoresOuterSpaces(t *testing.T) {
	for _, tc := range []struct {
		query    string
		wantTerm []any
	}{
		{query: "   ", wantTerm: nil},
		{query: "  ERP rollout ", wantTerm: []any{"ERP rollout"}},
	} {
		var args []any
		query := tc.query
		where, err := appendProjectFilters(context.Background(), nil,
			ListProjectsInput{Query: &query, IncludeArchived: true},
			func(v any) int { args = append(args, v); return len(args) })
		if err != nil {
			t.Fatalf("q=%q: %v", tc.query, err)
		}
		if len(where) != len(tc.wantTerm) || len(args) != len(tc.wantTerm) || (len(args) == 1 && args[0] != tc.wantTerm[0]) {
			t.Errorf("q=%q gave clauses %q with args %q, want the search term %q", tc.query, where, args, tc.wantTerm)
		}
	}
}
