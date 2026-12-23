// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestOwedReviewScopeIsNarrowedByAnyBound(t *testing.T) {
	t.Parallel()
	moment := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		scope OwedReviewScope
		want  bool
	}{
		"zero value reads every candidate": {OwedReviewScope{}, false},
		"chosen ids":                       {OwedReviewScope{IDs: []ids.UUID{ids.NewV7()}}, true},
		"lower bound":                      {OwedReviewScope{From: &moment}, true},
		"upper bound":                      {OwedReviewScope{To: &moment}, true},
		"one reader's mailbox":             {OwedReviewScope{ReaderID: new(ids.NewV7())}, true},
	} {
		if got := tc.scope.Narrowed(); got != tc.want {
			t.Errorf("%s: Narrowed() = %v, want %v", name, got, tc.want)
		}
	}
}

func TestOwedReviewScopeSQLBindsEveryNarrowingOnce(t *testing.T) {
	t.Parallel()
	var args []any
	arg := func(value any) int { args = append(args, value); return len(args) }
	sql := OwedReviewScope{ReaderID: new(ids.NewV7())}.SQL(arg)
	if len(args) != 4 {
		t.Fatalf("bound %d arguments, want ids, from, to and reader", len(args))
	}
	if !strings.Contains(sql, "capture_import seat") || !strings.Contains(sql, "$4::uuid IS NULL") {
		t.Fatalf("reader predicate missing: %s", sql)
	}
}
