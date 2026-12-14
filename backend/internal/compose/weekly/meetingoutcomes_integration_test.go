// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package weekly

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestCancelledAndRescheduledMeetingsHaveTheirOwnFrozenCounts(t *testing.T) {
	t.Parallel()
	e := setupWeekly(t)
	seedLeadFor(t, e, "Funnel", e.Rep1)
	host := ids.From[ids.UserKind](e.Rep1)
	now := clocktest.Now(t)
	at := now.Add(-time.Hour)
	for _, status := range []string{"held", "no_show", "canceled", "rescheduled"} {
		if _, _, err := e.Activities.LogActivity(e.repCtx, activities.LogActivityInput{Kind: "meeting", Source: "manual", MeetingStatus: &status, HostUserID: &host, OccurredAt: &at}); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		review, _, err := e.engine.AssembleFor(e.repCtx, now.AddDate(0, 0, 7))
		if err != nil {
			t.Fatal(err)
		}
		if review.Scorecard == nil || review.Scorecard.Lead == nil {
			t.Fatal("missing funnel")
		}
		lead := review.Scorecard.Lead
		if lead.Held != 1 || lead.NoShow != 1 || lead.Canceled == nil || *lead.Canceled != 1 || lead.Rescheduled == nil || *lead.Rescheduled != 1 {
			t.Fatalf("outcome counts: %+v", lead)
		}
	}
}
