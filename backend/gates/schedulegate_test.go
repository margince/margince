// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H3

package gates

// Every way to put a message on the schedule asks the send engine first. A
// message it refuses would show as scheduled and be held when it came due.
// The check is checkAs, and Store.PreflightWaiting reaches it for a message
// already waiting. This census reads each function of the tree. It finds the
// ones that insert into scheduled_send, move a row to 'scheduled' or call a
// function that does. Each must call the check before the write.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// scheduleChecks are the calls that ask the send engine about a message.
var scheduleChecks = map[string]bool{
	"checkAs":          true,
	"PreflightWaiting": true,
	"assess":           true,
}

// scheduleMovers are the calls that move an existing row to 'scheduled'.
var scheduleMovers = map[string]bool{"RescheduleInTx": true, "MoveHeldTx": true}

// unguardedWriters are the functions that write the schedule without asking
// the engine themselves, each with the reason that holds.
var unguardedWriters = gatekit.Waive(map[string]string{
	"internal/modules/activities/scheduledsendstore.go:RescheduleInTx": "the write primitive; every caller of it is a writer this census checks",
	"internal/modules/activities/heldlater.go:MoveHeldTx":              "forwards to RescheduleInTx; every caller of it is a writer this census checks",
	"internal/modules/activities/holdforreview.go:holdOrReuseTx":       "inserts status 'held', which waits for a human and has no timer",
})

var (
	insertsScheduled = regexp.MustCompile(`(?is)insert\s+into\s+scheduled_send\b`)
	scheduleUpdate   = regexp.MustCompile(`(?is)update\s+scheduled_send\b(.*)`)
	scheduleSets     = regexp.MustCompile(`(?is)\bstatus\s*=\s*'scheduled'`)
	scheduleWhere    = regexp.MustCompile(`(?i)\bwhere\b`)
)

// scheduleWriter is one function that writes the schedule.
type scheduleWriter struct {
	key string
	// write is where the first write or move sits; check is where the first
	// engine check sits, zero when there is none.
	write, check token.Pos
}

func (w scheduleWriter) guarded() bool { return w.check != token.NoPos && w.check < w.write }

// sqlWritesSchedule reports whether one statement inserts a scheduled_send row
// or sets a row's status to 'scheduled'.
func sqlWritesSchedule(statement string) bool {
	if insertsScheduled.MatchString(statement) {
		return true
	}
	for _, update := range scheduleUpdate.FindAllStringSubmatch(statement, -1) {
		assigned := update[1]
		if loc := scheduleWhere.FindStringIndex(assigned); loc != nil {
			assigned = assigned[:loc[0]]
		}
		if scheduleSets.MatchString(assigned) {
			return true
		}
	}
	return false
}

// scheduleWritersIn finds each function of one Go file that writes the
// schedule. Package-level statements are read too, as "<package>".
func scheduleWritersIn(t *testing.T, path, text string) []scheduleWriter {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, text, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("%s does not parse: %v", path, err)
	}
	var out []scheduleWriter
	for _, decl := range file.Decls {
		name := "<package>"
		if fn, ok := decl.(*ast.FuncDecl); ok {
			name = fn.Name.Name
		}
		writer := scheduleWriter{key: path + ":" + name}
		ast.Inspect(decl, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.BinaryExpr, *ast.BasicLit:
				if statements := gatekit.SQLStatementsOf(n); len(statements) > 0 {
					for _, statement := range statements {
						if sqlWritesSchedule(statement) && writer.write == token.NoPos {
							writer.write = n.Pos()
						}
					}
					return false
				}
			case *ast.CallExpr:
				callee := scheduleCallee(n.Fun)
				if scheduleMovers[callee] && callee != name && writer.write == token.NoPos {
					writer.write = n.Pos()
				}
				if scheduleChecks[callee] && writer.check == token.NoPos {
					writer.check = n.Pos()
				}
			}
			return true
		})
		if writer.write != token.NoPos {
			out = append(out, writer)
		}
	}
	return out
}

func scheduleCallee(fun ast.Expr) string {
	switch f := fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

func TestEveryWriterOfAScheduledMessageAsksTheEngineFirst(t *testing.T) {
	t.Parallel()
	defer unguardedWriters.AssertAllMatched(t)
	seen := map[string]bool{}
	walkTextFiles(t, "internal", func(path, text string) {
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_gen.go") {
			return
		}
		for _, writer := range scheduleWritersIn(t, path, text) {
			seen[writer.key] = true
			if writer.guarded() || unguardedWriters.Waived(t, writer.key) {
				continue
			}
			t.Errorf("%s writes the schedule without asking the engine first.\n\n"+
				"Call checkAs (a new message), PreflightWaiting (a message already waiting) or the "+
				"held-move assessment before the write, or add the function to unguardedWriters with the reason.", writer.key)
		}
	})
	if len(seen) == 0 {
		t.Fatal("the census found no function that writes the schedule; it read a smaller tree than the one that exists")
	}
	for _, want := range []string{
		"internal/modules/activities/scheduledsend.go:scheduleSend",
		"internal/modules/activities/scheduledsendstore.go:RescheduleScheduledSend",
		"internal/compose/scheduledsendheld.go:heldAcceptEffect",
	} {
		if !seen[want] {
			t.Errorf("%s is a known door to the schedule but the census does not see it write one", want)
		}
	}
}

// The census sees a function it was not told about, so a short read of the
// tree fails instead of passing.
func TestTheScheduleCensusSeesAPlantedWriter(t *testing.T) {
	t.Parallel()
	const unchecked = "package activities\nfunc plantedDoor() {\n\ttx.Exec(ctx, `UPDATE scheduled_send SET held_reason = NULL,\n status = 'scheduled' WHERE id = $1`)\n}\n"
	const checked = "package activities\nfunc door() {\n\ts.checkAs()\n\ttx.Exec(ctx, `INSERT INTO scheduled_send (id) VALUES ($1)`)\n}\n"
	const mover = "package compose\nfunc door() {\n\tstore.RescheduleInTx(ctx, tx, id)\n}\n"
	const split = "package activities\nfunc door() {\n\ttx.Exec(ctx, \"UPDATE scheduled_send SET \"+\"status = 'scheduled'\")\n}\n"
	for name, source := range map[string]string{"an unchecked move": unchecked, "a caller of a mover": mover, "a split statement": split} {
		writers := scheduleWritersIn(t, "x.go", source)
		if len(writers) != 1 || writers[0].guarded() {
			t.Errorf("the census does not flag %s as an unguarded writer: %+v", name, writers)
		}
	}
	if writers := scheduleWritersIn(t, "x.go", checked); len(writers) != 1 || !writers[0].guarded() {
		t.Errorf("the census does not see the check before the write: %+v", writers)
	}
	cancel := "package a\nfunc c() { tx.Exec(ctx, `UPDATE scheduled_send SET status = 'cancelled' WHERE status = 'scheduled'`) }\n"
	if writers := scheduleWritersIn(t, "x.go", cancel); len(writers) != 0 {
		t.Errorf("the census reports a cancel as a schedule: %+v", writers)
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
