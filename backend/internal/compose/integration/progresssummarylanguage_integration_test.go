// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/promptlang"
)

// The Team progress summary is written in the language its figures are
// labelled in: the reader's saved choice, else the installation's base
// language. It goes through the production reading, so a label and a
// sentence in different languages fail here.
func TestTheProgressSummaryIsWrittenInTheLanguageOfItsFigures(t *testing.T) {
	t.Parallel()
	lane := &scriptedLane{reply: progressSummaryReply}
	e := apptest.SetupAppWithOptions(t, compose.WithSalesAssessment(lane, func() string { return "test-routing" }))
	e.BootstrapWorkspace(t)
	owner := signedInUser(t, e)
	year := clocktest.Now(t).Year()
	publishGoals(t, e, owner, year)
	wonDeal(t, e, 300_000)
	mustCall(t, e, "PATCH", "/v1/installation/settings", AnyMap{"base_language": "de"}, http.StatusOK, nil)

	goalLabel := map[string]string{"en": "Sales goal", "de": "Umsatzziel", "vi": "Mục tiêu doanh số"}
	for _, step := range []struct {
		saved, written string
		kept           bool
	}{{"", "de", false}, {"vi", "vi", false}, {"en", "en", false}, {"", "de", true}} {
		saved := any(nil)
		if step.saved != "" {
			saved = step.saved
		}
		if _, err := e.Owner.Exec(t.Context(), `UPDATE app_user SET locale = $1 WHERE id = $2`, saved, owner); err != nil {
			t.Fatal(err)
		}
		var summary reportsapi.SalesAssessment
		mustCall(t, e, "POST", "/v1/analytics/progress/summary", AnyMap{"period": "year", "year": year}, http.StatusOK, &summary)
		if !step.kept && !strings.Contains(lane.systems[len(lane.systems)-1], promptlang.Rule(step.written)) {
			t.Fatalf("saved %q: the model was told %q, want it to write %q", step.saved, lane.systems[len(lane.systems)-1], step.written)
		}
		var label string
		for _, cell := range summary.Cells {
			if cell.Id == "progress:goal" {
				label = cell.Label
			}
		}
		if label != goalLabel[step.written] {
			t.Fatalf("saved %q: the goal figure is labelled %q, want %q", step.saved, label, goalLabel[step.written])
		}
	}
	if lane.calls() != 3 {
		t.Errorf("the model was asked %d times over four reads, want three, with the last read in German served as kept", lane.calls())
	}
}
