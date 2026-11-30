// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H3

package gates

// Every way to put a message on the schedule asks the send engine first.
//
// A message the engine already refuses would show as scheduled and be held when
// it came due. The check is one function, preflightSchedule. This census finds
// every writer of a waiting scheduled_send row, so a new door cannot schedule
// around it.

import (
	"slices"
	"strings"
	"testing"
)

// scheduleWriters are the only files that may insert into scheduled_send.
// scheduledsend.go writes a message waiting for its moment. holdforreview.go
// writes status 'held', which waits for a human and has no timer.
var scheduleWriters = []string{
	"internal/modules/activities/scheduledsend.go",
	"internal/modules/activities/holdforreview.go",
}

func TestEveryWriterOfAScheduledMessageAsksTheEngineFirst(t *testing.T) {
	t.Parallel()
	found := map[string]bool{}
	walkTextFiles(t, "internal", func(path, text string) {
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return
		}
		if !strings.Contains(strings.ToLower(text), "insert into scheduled_send") {
			return
		}
		found[path] = true
		if !slices.Contains(scheduleWriters, path) {
			t.Errorf("%s inserts into scheduled_send and is not a known writer.\n\n"+
				"A row that waits for its moment must pass preflightSchedule first, so the engine's "+
				"answer is taken before the schedule is accepted. Route the message through "+
				"Store.SendOrSchedule, or add the file to scheduleWriters with the reason it needs no check.", path)
		}
	})
	for _, path := range scheduleWriters {
		if !found[path] {
			t.Errorf("%s is listed as a writer of scheduled_send but no longer inserts into it; "+
				"the census read a smaller tree than it names", path)
		}
	}
}

func TestSchedulingAsksTheEngineBeforeItWritesAnything(t *testing.T) {
	t.Parallel()
	body := readHeldTwinSource(t, "internal/modules/activities/scheduledsend.go", "func (s *Store) scheduleSend(")
	check := strings.Index(body, "preflightSchedule(ctx, stager, prepared)")
	write := strings.Index(body, "s.tx(ctx")
	switch {
	case check < 0:
		t.Fatal("scheduleSend no longer calls preflightSchedule: a message the engine refuses would be accepted for later")
	case write < 0:
		t.Fatal("scheduleSend no longer opens a transaction here; the gate cannot tell where the write begins")
	case check > write:
		t.Fatal("scheduleSend asks the engine after it opens the transaction that writes the row")
	}
}

func TestEveryDoorToSchedulingCallsTheOneBranch(t *testing.T) {
	t.Parallel()
	callers := map[string]bool{}
	walkTextFiles(t, "internal", func(path, text string) {
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			strings.HasSuffix(path, "_gen.go") {
			return
		}
		if strings.Contains(text, ".scheduleSend(") {
			callers[path] = true
		}
	})
	if len(callers) != 1 || !callers["internal/modules/activities/scheduledsend.go"] {
		t.Errorf("scheduleSend is called from %v; SendOrSchedule must be the only caller, "+
			"so every door shares the one branch between sending now and sending later", callers)
	}
}
