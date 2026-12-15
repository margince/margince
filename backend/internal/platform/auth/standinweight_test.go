// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

import (
	"context"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A connection keeps a plan for every copy of a clause. The stand-in arm is in
// each activity visibility query for every reader, so it is one function call
// and never the predicate behind it.
func TestTheStandInArmIsACallInTheVisibilityQueries(t *testing.T) {
	ctx := principal.WithActor(context.Background(), human(principal.RowScopeOwn))
	var args []any
	sql, err := ActivityContentClause(ctx, "a", func(v any) int { args = append(args, v); return len(args) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, "public.standin_for(a.id") {
		t.Fatal("the content gate no longer asks who stands in on a message through the function")
	}
	for _, heavy := range []string{"standin_verdict", "sender_link", "standin_link"} {
		if strings.Contains(sql, heavy) {
			t.Errorf("the content gate spells out the stand-in predicate (%q) instead of calling the function", heavy)
		}
	}
}
