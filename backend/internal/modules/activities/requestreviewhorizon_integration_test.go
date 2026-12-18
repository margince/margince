// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestReviewRequestPastTheWaitingHorizonIsNotListed(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	id := seedEmailRequest(t, e, "Can you send the updated quote?", "commitment", OwedVerdictAsksUs)
	store := storeKnowing(e)
	listed := func(at time.Time) bool {
		t.Helper()
		rows, _, err := store.ListActivities(e.as(), ListActivitiesInput{RequestReviewAsOf: &at})
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if ids.UUID(row.Id) == id {
				return true
			}
		}
		return false
	}
	inside := requestInstant.AddDate(0, 0, storekit.DefaultWaitingHorizonDays-20)
	if !listed(inside) {
		t.Fatal("a request inside the waiting horizon dropped out of review")
	}
	if listed(requestInstant.AddDate(0, 0, 200)) {
		t.Fatal("a request 200 days old still counts for review")
	}
}
