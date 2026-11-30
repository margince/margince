// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H3

package gates

// Every way to put a message on the schedule asks the send engine first. A
// message it refuses would show as scheduled and be held when it came due.
// The check is checkAs, and Store.PreflightWaiting reaches it for a message
// already waiting. This census reads each function of the tree. It finds the
// ones that insert into scheduled_send, move a row to 'scheduled' or call a
// function that does. Each must call the check on every path to the write.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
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
	key    string
	writes []token.Pos
	// checks are the spans the engine checks cover. Each runs from the
	// calling statement's end to the end of the list holding it.
	checks []checkSpan
}

type checkSpan struct{ from, to token.Pos }

// guarded reports whether every write sits after an engine check on each path
// to it. A check under an if, a loop, a case or a && does not count, because
// a path skips it.
func (w scheduleWriter) guarded() bool {
	for _, write := range w.writes {
		if !slices.ContainsFunc(w.checks, func(c checkSpan) bool { return c.from <= write && write < c.to }) {
			return false
		}
	}
	return true
}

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
		var stack []ast.Node
		ast.Inspect(decl, func(node ast.Node) bool {
			if node == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			stack = append(stack, node)
			switch n := node.(type) {
			case *ast.BinaryExpr, *ast.BasicLit:
				if statements := gatekit.SQLStatementsOf(n); len(statements) > 0 {
					if slices.ContainsFunc(statements, sqlWritesSchedule) {
						writer.writes = append(writer.writes, n.Pos())
					}
					stack = stack[:len(stack)-1]
					return false
				}
			case *ast.CallExpr:
				callee := scheduleCallee(n.Fun)
				if scheduleMovers[callee] && callee != name {
					writer.writes = append(writer.writes, n.Pos())
				}
				if scheduleChecks[callee] {
					if span, ok := spanOfCheck(stack); ok {
						writer.checks = append(writer.checks, span)
					}
				}
			}
			return true
		})
		if len(writer.writes) > 0 {
			out = append(out, writer)
		}
	}
	return out
}

// spanOfCheck finds the statement list nearest the call on the path stack and
// the statement in it that holds the call. The call covers what follows that
// statement in the list, unless a branch inside the statement may skip it.
func spanOfCheck(stack []ast.Node) (checkSpan, bool) {
	for i := len(stack) - 2; i >= 0; i-- {
		list := statementList(stack[i])
		if list == nil {
			continue
		}
		holder := stack[i+1]
		if skippable(stack[i+1:]) {
			return checkSpan{}, false
		}
		return checkSpan{from: holder.End(), to: stack[i].End()}, true
	}
	return checkSpan{}, false
}

func statementList(node ast.Node) []ast.Stmt {
	switch n := node.(type) {
	case *ast.BlockStmt:
		return n.List
	case *ast.CaseClause:
		return n.Body
	case *ast.CommClause:
		return n.Body
	}
	return nil
}

// skippable reports whether a path from the statement down to the call may
// pass it by: an else branch, or the right side of && or ||.
func skippable(path []ast.Node) bool {
	for i := 0; i+1 < len(path); i++ {
		switch n := path[i].(type) {
		case *ast.IfStmt:
			if path[i+1] == n.Else {
				return true
			}
		case *ast.BinaryExpr:
			if (n.Op == token.LAND || n.Op == token.LOR) && path[i+1] == n.Y {
				return true
			}
		}
	}
	return false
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
	const conditional = "package activities\nfunc door() {\n\tif enabled {\n\t\ts.checkAs()\n\t}\n\ttx.Exec(ctx, `INSERT INTO scheduled_send (id) VALUES ($1)`)\n}\n"
	const shortCircuit = "package activities\nfunc door() {\n\tif enabled && s.checkAs() != nil {\n\t\treturn\n\t}\n\ttx.Exec(ctx, `INSERT INTO scheduled_send (id) VALUES ($1)`)\n}\n"
	const elseBranch = "package activities\nfunc door() {\n\tif enabled {\n\t} else if s.checkAs() != nil {\n\t\treturn\n\t}\n\ttx.Exec(ctx, `INSERT INTO scheduled_send (id) VALUES ($1)`)\n}\n"
	const secondWrite = "package activities\nfunc door() {\n\tif enabled {\n\t\ts.checkAs()\n\t\ttx.Exec(ctx, `INSERT INTO scheduled_send (id) VALUES ($1)`)\n\t}\n\tstore.RescheduleInTx(ctx, tx, id)\n}\n"
	for name, source := range map[string]string{
		"an unchecked move": unchecked, "a caller of a mover": mover, "a split statement": split,
		"a check under an if": conditional, "a check after &&": shortCircuit, "a check in an else": elseBranch,
		"a second write outside the checked branch": secondWrite,
	} {
		writers := scheduleWritersIn(t, "x.go", source)
		if len(writers) != 1 || writers[0].guarded() {
			t.Errorf("the census does not flag %s as an unguarded writer: %+v", name, writers)
		}
	}
	const checkedEffect = "package compose\nfunc door() func() error {\n\treturn func() error {\n\t\tif err := store.PreflightWaiting(); err != nil {\n\t\t\treturn err\n\t\t}\n\t\treturn svc.RedeemAndApply(func() error { return store.RescheduleInTx(ctx, tx, id) })\n\t}\n}\n"
	for name, source := range map[string]string{"a check before the write": checked, "a check before a write in a callback": checkedEffect} {
		if writers := scheduleWritersIn(t, "x.go", source); len(writers) != 1 || !writers[0].guarded() {
			t.Errorf("the census does not see %s: %+v", name, writers)
		}
	}
	cancel := "package a\nfunc c() { tx.Exec(ctx, `UPDATE scheduled_send SET status = 'cancelled' WHERE status = 'scheduled'`) }\n"
	if writers := scheduleWritersIn(t, "x.go", cancel); len(writers) != 0 {
		t.Errorf("the census reports a cancel as a schedule: %+v", writers)
	}
}

// scheduleSendCallers names each function of one Go file that calls
// scheduleSend, as "<path>:<function>", once per call.
func scheduleSendCallers(t *testing.T, path, text string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, text, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("%s does not parse: %v", path, err)
	}
	var callers []string
	for _, decl := range file.Decls {
		name := "<package>"
		if fn, ok := decl.(*ast.FuncDecl); ok {
			name = fn.Name.Name
		}
		ast.Inspect(decl, func(node ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok && scheduleCallee(call.Fun) == "scheduleSend" {
				callers = append(callers, path+":"+name)
			}
			return true
		})
	}
	return callers
}

const scheduleSendCaller = "internal/modules/activities/scheduledsend.go:SendOrSchedule"

func TestEveryDoorToSchedulingCallsTheOneBranch(t *testing.T) {
	t.Parallel()
	var callers []string
	walkTextFiles(t, "internal", func(path, text string) {
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			strings.HasSuffix(path, "_gen.go") {
			return
		}
		callers = append(callers, scheduleSendCallers(t, path, text)...)
	})
	if !slices.Equal(callers, []string{scheduleSendCaller}) {
		t.Errorf("scheduleSend is called from %v; SendOrSchedule must be the only caller, "+
			"so every door shares the one branch between sending now and sending later", callers)
	}
}

// A second caller in the file of the first is a second caller.
func TestTheOneBranchCensusSeesASecondCallerInTheSameFile(t *testing.T) {
	t.Parallel()
	const source = "package activities\nfunc SendOrSchedule() { s.scheduleSend() }\nfunc otherDoor() { s.scheduleSend() }\n"
	callers := scheduleSendCallers(t, "internal/modules/activities/scheduledsend.go", source)
	if slices.Equal(callers, []string{scheduleSendCaller}) || len(callers) != 2 {
		t.Errorf("the census reads two callers as %v", callers)
	}
}
