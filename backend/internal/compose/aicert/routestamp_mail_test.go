// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert_test

// An external test because it walks the worker's own mail chain, which only
// the compose census binds.

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/aicert"
	"github.com/margince/margince/backend/internal/modules/ai"
)

// Bulk mail may settle on its first decision, so the check is per site. Some
// scenario of each site must reach a follow-up question and the review prompt.
func TestTheMailRouteStampReachesTheReviewModel(t *testing.T) {
	census, err := compose.NewTaskCensus()
	if err != nil {
		t.Fatalf("building the task census: %v", err)
	}
	scenarios, err := aicert.LoadCorpus("corpus", census)
	if err != nil {
		t.Fatalf("loading the corpus: %v", err)
	}
	reached := map[string]bool{}
	for _, sc := range scenarios {
		if sc.Task != string(ai.TaskMailAssessment) {
			continue
		}
		requests, err := aicert.RouteRequests(t.Context(), sc, census)
		if err != nil {
			t.Fatalf("%s: %v", sc.Name, err)
		}
		decisions, reviewed := 0, false
		for _, r := range requests {
			if strings.HasPrefix(r, "decision ") {
				decisions++
			}
			reviewed = reviewed || strings.HasPrefix(r, "review ")
		}
		reached[sc.Site] = reached[sc.Site] || (decisions > len(aicert.RouteStampPasses) && reviewed)
	}
	if len(reached) == 0 {
		t.Fatal("no mail_assessment scenario in the corpus: the stamp check read nothing")
	}
	for site, ok := range reached {
		if !ok {
			t.Errorf("%s: no scenario's stamp got past the first decision of each pass, so a changed follow-up question or review prompt would leave its records current", site)
		}
	}
}
