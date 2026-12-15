// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture/capturemetrics"
)

// The fleet gauge renders a zero for every status the column admits, so the
// list it renders from has to be the column's, read from the head catalog a
// fresh installation is migrated to.
func TestBackfillStatusesAreTheColumnsConstraint(t *testing.T) {
	constrained := columnCheckValues(t, "capture_backfill.capture_backfill_status_check")
	if got, want := slices.Sorted(slices.Values(BackfillStatuses)), slices.Sorted(slices.Values(constrained)); !slices.Equal(got, want) {
		t.Errorf("BackfillStatuses = %v, the column admits %v", got, want)
	}
}

// headCatalog is the schema a fresh installation is migrated to.
const headCatalog = "../../../migrations/testdata/head_catalog.txt"

// columnCheckValues reads the values a CHECK constraint of the head catalog
// admits, named as table.constraint. Every writer of the column passes it.
func columnCheckValues(t *testing.T, constraint string) []string {
	t.Helper()
	catalog, err := os.ReadFile(headCatalog)
	if err != nil {
		t.Fatalf("reading the head catalog: %v", err)
	}
	values := checkValues(string(catalog), constraint)
	if len(values) == 0 {
		t.Fatalf("the head catalog records no %s admitting a value", constraint)
	}
	return values
}

// checkValues is the text values of the catalog's line for constraint.
func checkValues(catalog, constraint string) []string {
	var values []string
	for line := range strings.SplitSeq(catalog, "\n") {
		if !strings.HasPrefix(line, "public."+constraint+" ") {
			continue
		}
		for _, m := range checkValue.FindAllStringSubmatch(line, -1) {
			values = append(values, m[1])
		}
	}
	return values
}

var checkValue = regexp.MustCompile(`'([a-z_]+)'::text`)

// A message the sink stored without tracing a decision is counted as the
// trace's own captured, so the two never read as separate outcomes.
func TestTheUntracedCaptureIsTheTracesCaptured(t *testing.T) {
	if capturemetrics.OutcomeCaptured != string(TraceCaptured) {
		t.Errorf("capturemetrics.OutcomeCaptured = %q, the trace says %q", capturemetrics.OutcomeCaptured, TraceCaptured)
	}
}

func TestLiveProgressSumsEveryCounter(t *testing.T) {
	got := BackfillProgress{Scanned: 1, Captured: 2, Skipped: 3, TotalEstimate: 4}.
		plus(BackfillProgress{Scanned: 10, Captured: 20, Skipped: 30, TotalEstimate: 40})
	if want := (BackfillProgress{Scanned: 11, Captured: 22, Skipped: 33, TotalEstimate: 44}); got != want {
		t.Errorf("plus = %+v, want %+v", got, want)
	}
}
