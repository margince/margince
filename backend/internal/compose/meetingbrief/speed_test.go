// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"context"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

// Two reads of one unchanged meeting on one day send the model the same
// prompt, so the second is served from the model cache. The exact second the
// brief was assembled is not in it; the day is.
func TestTheSectionsPromptIsTheSameForTwoReadsOnOneDay(t *testing.T) {
	morning, later := fullInput(), fullInput()
	morning.Now = time.Date(2026, time.August, 10, 9, 0, 0, 0, time.UTC)
	later.Now = morning.Now.Add(4 * time.Hour)
	if encodeInput(morning) != encodeInput(later) {
		t.Error("two reads on one day encode different prompts, so the second never hits the cache")
	}
	tomorrow := fullInput()
	tomorrow.Now = morning.Now.Add(24 * time.Hour)
	if encodeInput(morning) == encodeInput(tomorrow) {
		t.Error("the prompt does not say which day it is, so a stale answer could be reused tomorrow")
	}
}

// A read without the model never calls it, and says the records wrote it.
func TestAReadWithoutTheModelNeverCallsIt(t *testing.T) {
	lane := &laneReturning{reply: `{"sections":[]}`}
	s := (&Service{now: func() time.Time { return at(10) }}).WithLane(lane)
	written := s.write(WithoutModel(context.Background()), fullInput())
	if lane.sent != nil {
		t.Fatal("the model was called for a read that asked for none")
	}
	if written.sectionsBy != crmcontracts.WrittenByDeterministic || written.planBy != crmcontracts.WrittenByDeterministic {
		t.Errorf("writers = %q and %q, want both deterministic", written.sectionsBy, written.planBy)
	}
	if len(written.sections) == 0 || written.plan.Objective == nil {
		t.Error("a read without the model lost the floor's content")
	}
}
