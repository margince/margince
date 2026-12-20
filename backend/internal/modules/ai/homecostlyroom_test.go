// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"testing"
	"time"
)

// homeReviewBilledInput mirrors runner.HomeBilledInput(3): three calls at the
// 24,576-token input bound, billed at two bytes a token instead of four.
const homeReviewBilledInput = 24_576 * 4 / 2 * 3

// homeOutputFloor mirrors runner.HomeOutputFloor, the least output one turn
// reserves for the final answer.
const homeOutputFloor = 13_000

func TestACostlyHomeReviewerIsAdmittedWithRoomForARecordRead(t *testing.T) {
	t.Parallel()
	var opus *ModelRate
	for _, rate := range vendorSheetRates(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		if rate.ModelID == "claude-opus-5-5" {
			opus = &rate
		}
	}
	if opus == nil {
		t.Fatal("the vendor sheet has no claude-opus-5-5 rate")
	}
	room := ReviewOutputRoom(*opus, homeReviewBilledInput, 49_152)
	t.Logf("opus 5.5 admitted output room: %d tokens", room)
	if room < 2*homeOutputFloor {
		t.Errorf("opus 5.5 is admitted with %d output tokens; a read turn plus a final answer needs %d", room, 2*homeOutputFloor)
	}
}
