// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind shape H2

package gates

// The subject lock is the first row a transaction takes.
//
// Art. 17 erasure is subject-first and always has been: anonymizeSubjectRows
// runs `UPDATE contact … archived_at` and then, in the same transaction, deletes
// the rows hanging off that subject — the consent tokens, the LinkedIn ghosts,
// the lead scores. A writer that touches one of those child rows and only then
// reaches for the subject has taken the two in the opposite order, and the two
// transactions deadlock on each other.
//
// It is not a hypothetical: the change that introduced auth.LockSubjectLive
// wrote exactly that inversion twice, in the DOI issuer and the LinkedIn
// confirm, and both were caught by human review rather than by anything here.
// Postgres kills one of the pair after deadlock_timeout, nothing in this tree
// retries a 40P01, and when the loser is the eraser an Art. 17 fulfilment fails
// on a path an ordinary seat can drive.
//
// So the ordering rule stops being a sentence in a doc comment. What the rule
// forbids is any row lock BEFORE the subject hold, and a write is a row lock:
// an INSERT, UPDATE or DELETE holds the rows it touches until commit, which is
// what the DOI supersession did.
//
// Position-based, and that is why this is its own gate rather than an arm of
// the reachability census next door. packageCallGraph records which identifiers
// a function names and which functions it calls; it carries no statement order,
// so it cannot tell "locks then writes" from "writes then locks". Within ONE
// function body the AST does carry order, and both real inversions were visible
// there — the DOI's supersession and the LinkedIn UPDATE each sat above the
// hold in the same function.

import (
	"go/ast"
	"go/token"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// subjectHolds are the spellings that take the subject row. A call to either,
// or to a same-package function that reaches one, discharges the obligation.
var subjectHolds = map[string]bool{
	"HoldWritableLive": true,
	"LockSubjectLive":  true,
}

// mutatingStatement matches SQL that takes a row lock: the three write verbs,
// and the explicit lock clauses.
//
// A plain SELECT is absent on purpose — it takes no row lock and orders nothing.
// The write verbs are present because they do: the inversion this gate exists
// for was an UPDATE of a child table, not an explicit FOR UPDATE.
// No trailing \b, and that is the whole of what makes it work. The first
// version ended the alternation with one, which put the boundary INSIDE the
// table name — `update\s+[a-z_]\b` matches a one-letter table and nothing else,
// so `UPDATE consent_doi_token` went unseen and this gate passed over the very
// deadlock it was written for. It was caught by re-introducing that deadlock and
// watching the gate stay green, which is the only way a short census reports
// itself.
var mutatingStatement = regexp.MustCompile(
	`(?is)\b(?:insert\s+into\s+[a-z_]|update\s+[a-z_]|delete\s+from\s+[a-z_]|for\s+update|for\s+no\s+key\s+update|for\s+share)`)

// locksBeforeTheSubject ratifies a function that takes a row before its subject.
//
// An entry here claims the eraser cannot be on the other side of the rows this
// function takes first. That is a claim about privacy/erasure.go, so write down
// which rows and why the eraser never holds them.
var locksBeforeTheSubject = gatekit.Waive(map[string]string{
	"internal/modules/activities:Store.FileCompletedEnvelope":       "The discovery transaction releases its mail locks before fileSignature opens a separate transaction and locks the deal first.",
	"internal/modules/contacts:Store.EnsureHeldChannelCounterparty": "Takes the subject first, through storekit.LockSubjectKeys on the channel identity and address the eraser locks, and only then locks the one held forward row. A held forward is linked to no record, so no erasure of the customer reaches it before the link this call writes.",
	"internal/modules/contacts:Store.ensureCapturedCounterparty":    "SeatAddressesFor takes the seat-address advisory mutex before resolution, not an erasure-owned child row. Resolution either inserts a private new contact or holds the incumbent before filling it; the later employer hold repeats that subject lock.",
	"internal/modules/contacts:Store.SetProjectStakeholder":         "UpdateRelationship and CreateRelationship each open and finish their own transaction. The earlier update branch and the later create branch never hold locks in one transaction.",
	"internal/modules/contacts:Store.applyEmploymentEpisode":        "ApplyEmploymentImport holds this contact with HoldWritableLive before calling applyEmploymentEvidence and this private helper. Its earlier outcome or company writes run under that same held subject.",
	"internal/modules/contacts:Store.applyEmploymentEvidence":       "Private iteration called only after ApplyEmploymentImport holds the contact with HoldWritableLive. Every copied outcome and episode refers to that same held contact.",
	"internal/modules/contacts:Store.attachEmployerTx":              "resolveNamedEmployer writes only a newly inserted company, which the eraser cannot yet see. lockEmploymentClocks then holds the contact among its clock targets before the relationship writer repeats the subject hold.",
	"internal/modules/contacts:Store.createContactInTx":             "The subject does not exist before createContact inserts it in this transaction. Earlier owner and identity admission cannot race an eraser holding that unpublished contact.",
	"internal/modules/contacts:Store.deferCompanyToTriage":          "readDispositionTx holds the domain disposition, which the contact eraser neither deletes nor locks. The settled-company branch holds the contact before locking its employer.",
	"internal/modules/contacts:Store.ensureChannelCounterpartyTx":   "resolveChannelContact either creates an unpublished contact or locks an existing contact before adopting its address or channel identity. The later employer hold repeats that held subject.",
	"internal/modules/contacts:Store.promoteLeadTx":                 "lockLeadForContact holds the existing candidate before the lead; a new target is unpublished. Consent carry and employer resolution therefore operate under an already-held contact.",
	"internal/modules/contacts:Store.writeContactInTx":              "Replace-set edits lock the contact in lockEditedContactLanes before child writes; a scalar patch locks the contact itself before converting held leads. The later employer hold repeats the contact lock.",
	"internal/modules/contacts:runLinkedInMatch":                    "the two writes this walk reads as one body are in SEPARATE transactions. runLinkedInMatch resolves ghost employers (matchGhostCompanies, which writes linkedin_connection.matched_company_id) in its own s.db.Tx that COMMITS, and only then opens the match transaction that holds contacts. The eraser does hold linkedin_connection — it deletes the subject's ghosts after locking the subject — but the company-resolution locks are released at the first commit, before any contact is held, so the two never sit on opposite sides of a cycle. Splitting is deliberate: matched_company_id must be resolved before the name tier reads it, and holding those connection locks into the contact-holding transaction is the one ordering the eraser deadlocks against.",
})

func TestTheSubjectLockIsTheFirstRowATransactionTakes(t *testing.T) {
	t.Parallel()
	defer locksBeforeTheSubject.AssertAllMatched(t)

	var findings []string
	judged := 0
	for _, dir := range moduleDirsWith(t, "WritableLive") {
		graph := packageCallGraph(t, dir)
		reachesHold := func(name string) bool {
			for spelling := range subjectHolds {
				if reaches(graph, name, spelling) {
					return true
				}
			}
			return false
		}
		fset := gatekit.SourceFileSet()
		files := parsePackageDir(t, fset, dir)
		// Which functions take a row lock at all — spelled themselves, or
		// through anything they call. A helper holding the UPDATE is what makes
		// its caller's ordering decisive, so the caller has to see it.
		locking := map[string]bool{}
		for _, file := range files {
			for _, decl := range file.Decls {
				fn, isFunc := decl.(*ast.FuncDecl)
				if !isFunc || fn.Body == nil {
					continue
				}
				if spellsAMutatingStatement(fn) {
					locking[scrubKey(receiverTypeName(fn), fn.Name.Name)] = true
				}
			}
		}
		reachesLock := func(name string) bool {
			if locking[name] {
				return true
			}
			for spelling := range locking {
				if reaches(graph, name, spelling) {
					return true
				}
			}
			return false
		}
		for _, file := range files {
			for _, decl := range file.Decls {
				fn, isFunc := decl.(*ast.FuncDecl)
				// Keyed the way packageCallGraph keys it: a method is
				// "Store.IssueDoubleOptIn" there, and looking it up by the bare
				// name found nothing — which read as a tree with four
				// subject-holding functions in it rather than as a broken walk.
				// The floor below is what caught that.
				if !isFunc || fn.Body == nil {
					continue
				}
				recv := receiverTypeName(fn)
				if !reachesHold(scrubKey(recv, fn.Name.Name)) {
					continue
				}
				judged++
				hold, lock, lockFirst := holdAndFirstLock(fn, recv, receiverVarName(fn), reachesHold, reachesLock)
				if hold == token.NoPos || lock == token.NoPos || !lockFirst {
					continue
				}
				key := dir + ":" + scrubKey(recv, fn.Name.Name)
				if locksBeforeTheSubject.Waived(t, key) {
					continue
				}
				findings = append(findings, key+" takes a row at "+
					filepath.Base(fset.Position(lock).String())+
					" before holding its subject at "+
					filepath.Base(fset.Position(hold).String()))
			}
		}
	}

	// A census that judged nothing certifies nothing. The floor sits below the
	// real count so it catches a walk that stopped finding subject-holding
	// functions rather than a tree that changed.
	if judged < 10 {
		t.Fatalf("this gate judged %d function(s) that reach a subject hold and expects at least 10 — "+
			"the walk has stopped finding them rather than the tree having lost them", judged)
	}
	if len(findings) > 0 {
		sort.Strings(findings)
		t.Errorf("these functions take a row lock BEFORE holding the subject:\n    %s\n\n"+
			"Art. 17 erasure locks the subject first and then deletes the rows hanging off it "+
			"(privacy/erasure.go: anonymizeSubjectRows, then deleteConsentCapabilities and "+
			"scrubSubjectFromGraph). Taking them the other way round deadlocks against it, and when the "+
			"eraser loses the race an erasure fails. Move the hold above the first write — "+
			"auth.HoldWritableLive at the top of the transaction is the shape — or ratify the writer in "+
			"locksBeforeTheSubject with the rows it takes first and why the eraser never holds them.",
			strings.Join(findings, "\n    "))
	}
}

// holdAndFirstLock returns where this function holds its subject, where it
// first locks a row, and whether the lock runs first. A call reaching the hold
// counts at the call; a call that merely writes does not, which under-reports.
// Effects are judged in run order: a bound closure's own effects run, in
// their order, where it is called, and deferred calls run last.
func holdAndFirstLock(
	fn *ast.FuncDecl, recvType, recvVar string,
	reachesHold func(string) bool, reachesLock func(string) bool,
) (hold, lock token.Pos, lockFirst bool) {
	w := lockWalk{
		recvType: recvType, recvVar: recvVar, reachesHold: reachesHold, reachesLock: reachesLock,
		bound: boundLiterals(fn.Body), entered: map[*ast.FuncLit]bool{},
	}
	hold, lock = token.NoPos, token.NoPos
	for _, e := range w.effects(fn.Body) {
		switch {
		case e.hold && hold == token.NoPos:
			hold = e.at
			lockFirst = lock != token.NoPos
		case !e.hold && lock == token.NoPos:
			lock = e.at
		}
	}
	return hold, lock, lockFirst
}

// lockEffect is one hold or row lock, reported at the position it runs from.
type lockEffect struct {
	hold bool
	at   token.Pos
}

// lockWalk lists the holds and row locks of one body in run order.
type lockWalk struct {
	recvType, recvVar string
	reachesHold       func(string) bool
	reachesLock       func(string) bool
	bound             map[*ast.FuncLit]bool
	entered           map[*ast.FuncLit]bool
}

func (w lockWalk) effects(body ast.Node) []lockEffect {
	var ordered, deferred []lockEffect
	ast.Inspect(body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncLit:
			// A bound closure runs where it is called, below. A callback kept
			// in a struct runs inside whichever callee is handed the struct,
			// and that callee is judged on its own.
			return !w.bound[n]
		case *ast.DeferStmt:
			deferred = append(w.effects(n.Call), deferred...)
			return false
		case *ast.CallExpr:
			ordered = append(ordered, w.call(n)...)
		case *ast.BasicLit:
			if spellsLock(n) {
				ordered = append(ordered, lockEffect{at: n.Pos()})
			}
		}
		return true
	})
	// Source order is run order outside closures and defers; a closure call's
	// effects share its position and keep their own order.
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].at < ordered[j].at })
	return append(ordered, deferred...)
}

func (w lockWalk) call(n *ast.CallExpr) []lockEffect {
	var out []lockEffect
	mark := func(hold bool) { out = append(out, lockEffect{hold: hold, at: n.Pos()}) }
	switch fun := n.Fun.(type) {
	case *ast.SelectorExpr:
		if subjectHolds[fun.Sel.Name] {
			mark(true)
			return out
		}
		// A method on this function's own receiver counts at its call, so
		// moving one statement into a helper cannot hide the order it decides.
		if base, isIdent := fun.X.(*ast.Ident); isIdent && w.recvVar != "" && base.Name == w.recvVar {
			if w.reachesHold(scrubKey(w.recvType, fun.Sel.Name)) {
				mark(true)
			}
			if w.reachesLock(scrubKey(w.recvType, fun.Sel.Name)) {
				mark(false)
			}
		}
	case *ast.Ident:
		if lit := w.closureNamed(fun); lit != nil {
			if w.entered[lit] {
				return nil
			}
			w.entered[lit] = true
			for _, e := range w.effects(lit.Body) {
				out = append(out, lockEffect{hold: e.hold, at: n.Pos()})
			}
			delete(w.entered, lit)
			return out
		}
		if subjectHolds[fun.Name] || w.reachesHold(fun.Name) {
			mark(true)
		}
		if w.reachesLock(fun.Name) {
			mark(false)
		}
	}
	return out
}

// closureNamed resolves a called name to the closure its declaration bound.
// Resolution is lexical, so a shadowing name in an inner block is its own.
func (w lockWalk) closureNamed(id *ast.Ident) *ast.FuncLit {
	if id.Obj == nil {
		return nil
	}
	switch decl := id.Obj.Decl.(type) {
	case *ast.AssignStmt:
		for i, lhs := range decl.Lhs {
			if name, isIdent := lhs.(*ast.Ident); isIdent && name.Obj == id.Obj && i < len(decl.Rhs) {
				if lit, isLit := decl.Rhs[i].(*ast.FuncLit); isLit {
					return lit
				}
				return nil
			}
		}
	case *ast.ValueSpec:
		for i, name := range decl.Names {
			if name.Obj == id.Obj && i < len(decl.Values) {
				if lit, isLit := decl.Values[i].(*ast.FuncLit); isLit {
					return lit
				}
				return nil
			}
		}
	}
	return nil
}

// boundLiterals are the closures that do not run where they are written.
// They are assigned to a name or a field, or kept in a composite value.
func boundLiterals(body *ast.BlockStmt) map[*ast.FuncLit]bool {
	bound := map[*ast.FuncLit]bool{}
	ast.Inspect(body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.AssignStmt:
			for _, rhs := range n.Rhs {
				if lit, isLit := rhs.(*ast.FuncLit); isLit {
					bound[lit] = true
				}
			}
		case *ast.ValueSpec:
			for _, value := range n.Values {
				if lit, isLit := value.(*ast.FuncLit); isLit {
					bound[lit] = true
				}
			}
		case *ast.KeyValueExpr:
			if lit, isLit := n.Value.(*ast.FuncLit); isLit {
				bound[lit] = true
			}
		}
		return true
	})
	return bound
}

// spellsLock reports a string literal holding SQL that takes a row lock.
func spellsLock(lit *ast.BasicLit) bool {
	if lit.Kind != token.STRING {
		return false
	}
	text, err := strconv.Unquote(lit.Value)
	return err == nil && mutatingStatement.MatchString(text)
}

// spellsAMutatingStatement reports whether a function contains SQL that takes a
// row lock. Its own literals only — the transitive question is the call graph's.
func spellsAMutatingStatement(fn *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		lit, isLit := node.(*ast.BasicLit)
		if !isLit || lit.Kind != token.STRING {
			return !found
		}
		text, err := strconv.Unquote(lit.Value)
		if err != nil {
			return !found
		}
		if mutatingStatement.MatchString(text) {
			found = true
		}
		return !found
	})
	return found
}
