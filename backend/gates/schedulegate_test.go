// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H3

package gates

// Every way to put a message on the schedule asks the send engine first.
//
// A message the engine already refuses would show as scheduled and be held when
// it came due. The check is checkAs, and Store.PreflightWaiting reaches it for
// a message already waiting. This census finds every writer that makes a row
// wait for its moment, by INSERT or by moving it to 'scheduled'. A new door
// cannot then schedule around the check.

import (
	"regexp"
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

// schedulingMovers are the only files that move an existing row to 'scheduled'.
var schedulingMovers = []string{"internal/modules/activities/scheduledsendstore.go"}

// moveGuard names what a file that calls RescheduleInTx or MoveHeldTx runs
// before it schedules.
type moveGuard struct{ file, runs string }

var moveGuards = []moveGuard{
	{"internal/modules/activities/scheduledsendstore.go", "s.PreflightWaiting(ctx, id, gate, stager)"},
	{"internal/compose/scheduledsendheld.go", "store.PreflightWaiting(ctx, id, gate, stager)"},
	{"internal/compose/sendlater/sendlater.go", "s.assess(ctx, admitted.Intent)"},
}

func guardOf(path string) (moveGuard, bool) {
	for _, guard := range moveGuards {
		if guard.file == path {
			return guard, true
		}
	}
	return moveGuard{}, false
}

var (
	insertsScheduled = regexp.MustCompile(`(?is)insert\s+into\s+scheduled_send\b`)
	scheduleUpdate   = regexp.MustCompile("(?is)update\\s+scheduled_send\\b([^`]*)")
	scheduleSets     = regexp.MustCompile(`(?is)\bstatus\s*=\s*'scheduled'`)
	scheduleWhere    = regexp.MustCompile(`(?i)\bwhere\b`)
	callsMover       = regexp.MustCompile(`\b(?:RescheduleInTx|MoveHeldTx)\(`)
)

// scheduleFindings names what a source file does to the schedule.
func scheduleFindings(text string) (inserts, moves, callers bool) {
	for _, statement := range scheduleUpdate.FindAllStringSubmatch(text, -1) {
		assigned := statement[1]
		if loc := scheduleWhere.FindStringIndex(assigned); loc != nil {
			assigned = assigned[:loc[0]]
		}
		if scheduleSets.MatchString(assigned) {
			moves = true
		}
	}
	return insertsScheduled.MatchString(text), moves, callsMover.MatchString(text)
}

func TestEveryWriterOfAScheduledMessageAsksTheEngineFirst(t *testing.T) {
	t.Parallel()
	inserting, moving, calling := map[string]bool{}, map[string]bool{}, map[string]bool{}
	walkTextFiles(t, "internal", func(path, text string) {
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_gen.go") {
			return
		}
		inserts, moves, callers := scheduleFindings(text)
		if inserts {
			inserting[path] = true
			if !slices.Contains(scheduleWriters, path) {
				t.Errorf("%s inserts into scheduled_send and is not a known writer.\n\n"+
					"A row that waits for its moment must pass checkAs first. Route the message through "+
					"Store.SendOrSchedule, or add the file to scheduleWriters with the reason it needs no check.", path)
			}
		}
		if moves {
			moving[path] = true
			if !slices.Contains(schedulingMovers, path) {
				t.Errorf("%s moves a scheduled_send row to 'scheduled' and is not a known mover; its caller must "+
					"run Store.PreflightWaiting first", path)
			}
		}
		if callers && !strings.HasSuffix(path, "scheduledsendstore.go") && !strings.HasSuffix(path, "heldlater.go") {
			calling[path] = true
			if _, guarded := guardOf(path); !guarded {
				t.Errorf("%s calls RescheduleInTx or MoveHeldTx without a named guard in moveGuards", path)
			}
		}
		if guard, ok := guardOf(path); ok && !strings.Contains(text, guard.runs) {
			t.Errorf("%s no longer contains %q: its move to 'scheduled' is unchecked", path, guard.runs)
		}
	})
	for _, want := range scheduleWriters {
		if !inserting[want] {
			t.Errorf("%s is listed as a writer of scheduled_send but no longer inserts into it; "+
				"the census read a smaller tree than it names", want)
		}
	}
	for _, want := range schedulingMovers {
		if !moving[want] {
			t.Errorf("%s is listed as the mover to 'scheduled' but the census no longer sees it move one", want)
		}
	}
	for _, guard := range moveGuards {
		if want := guard.file; !calling[want] && !strings.HasSuffix(want, "scheduledsendstore.go") {
			t.Errorf("%s is listed as a caller of RescheduleInTx or MoveHeldTx but the census does not see it call", want)
		}
	}
}

// The census sees a writer it was not told about, so a short read of the tree
// fails instead of passing.
func TestTheScheduleCensusSeesAPlantedWriter(t *testing.T) {
	t.Parallel()
	for name, source := range map[string]string{
		"an insert":          "tx.Exec(ctx, `INSERT INTO scheduled_send (id) VALUES ($1)`)",
		"a move":             "tx.Exec(ctx, `UPDATE scheduled_send SET held_reason = NULL,\n status = 'scheduled' WHERE id = $1`)",
		"a caller of a move": "store.RescheduleInTx(ctx, tx, id, sched, 1, row, timer)",
	} {
		inserts, moves, callers := scheduleFindings(source)
		if !inserts && !moves && !callers {
			t.Errorf("the census does not see %s", name)
		}
	}
	if inserts, moves, _ := scheduleFindings("tx.Exec(ctx, `UPDATE scheduled_send SET status = 'cancelled' WHERE id = $1`)"); inserts || moves {
		t.Error("the census reports a cancel as a schedule")
	}
}

func TestSchedulingAsksTheEngineBeforeItWritesAnything(t *testing.T) {
	t.Parallel()
	for source, from := range map[string]string{
		"func (s *Store) scheduleSend(":            "s.checkAs(ctx, schedulerOfActor(actor), stager,",
		"func (s *Store) RescheduleScheduledSend(": "s.PreflightWaiting(ctx, id, gate, stager)",
	} {
		body := readHeldTwinSource(t, "internal/modules/activities/"+map[string]string{
			"func (s *Store) scheduleSend(":            "scheduledsend.go",
			"func (s *Store) RescheduleScheduledSend(": "scheduledsendstore.go",
		}[source], source)
		check := strings.Index(body, from)
		write := strings.Index(body, "s.tx(ctx, func(tx pgx.Tx) error {\n\t\treturn s.RescheduleInTx")
		if source == "func (s *Store) scheduleSend(" {
			write = strings.Index(body, "s.tx(ctx")
		}
		switch {
		case check < 0:
			t.Fatalf("%s no longer calls %s: a message the engine refuses would be accepted for later", source, from)
		case write < 0:
			t.Fatalf("%s no longer opens its write here; the gate cannot tell where the write begins", source)
		case check > write:
			t.Fatalf("%s asks the engine after it opens the transaction that writes", source)
		}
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
