// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/deals"
)

func TestTheRepairPreviewNamesBothValuesAndAsksForReview(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	var out strings.Builder
	err := writeRepairPreview(&out, []deals.RepeatedReduction{{
		DealName: "Platform rollout", Status: "open", LaterEvidence: 2, LatestLaterAt: &day,
		Reductions: []deals.ProbabilityReduction{
			{AppliedAt: day, Before: 50, After: 40, BeforeAssumed: true},
			{AppliedAt: day, Before: 40, After: 30, Untouched: true},
		},
	}}, []deals.CloseDatePreviewRow{{DealName: "Support renewal", ExpectedClose: day, Action: deals.CloseDatePreviewReview}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"1 group(s)", "50% (stage today)", "changed since", "Undo available", "2, latest 2026-03-02",
		"Support renewal", "Review each row before you restore a value.",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the report lacks %q:\n%s", want, out.String())
		}
	}
}
