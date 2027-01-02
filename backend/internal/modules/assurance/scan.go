// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package assurance

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// SubjectsFunc reads the deals a run should examine, as of the run's own
// instant and with the coverage the run recorded.
//
// Injected rather than imported: the deals live in another module and the read
// spans stages and activities, which is the composition layer's business. The
// coverage arrives here so the viability assessment and the run's coverage line
// stand on one reading of the mailbox, not two.
type SubjectsFunc func(ctx context.Context, tx pgx.Tx, asOf time.Time, coverage []SourceCoverage) ([]Subject, error)

// CoverageFunc answers which sources the run could reach.
type CoverageFunc func(ctx context.Context, tx pgx.Tx, now time.Time) []SourceCoverage

// Scanner runs one nightly pass.
type Scanner struct {
	store    *Store
	signals  SignalSubjectsFunc
	calls    CallSubjectsFunc
	pairs    PairSubjectsFunc
	subjects SubjectsFunc
	// dealSubjects reads one deal, for a pass queued because it changed.
	dealSubjects DealSubjectsFunc
	coverage     CoverageFunc
	cfg          Config
}

// NewScanner wires a pass to its store and its two seams.
func NewScanner(store *Store, subjects SubjectsFunc, coverage CoverageFunc, cfg Config) *Scanner {
	return &Scanner{store: store, subjects: subjects, coverage: coverage, cfg: cfg}
}

// Result is what one pass came to.
type Result struct {
	RunID           ids.UUID
	EligibleDeals   int
	EligibleSignals int
	Findings        int
	// Cleared counts formerly open findings this pass closed because their
	// condition is no longer present.
	Cleared int64
	// Departed counts formerly open findings this pass closed because their
	// subject left the eligible set — won, lost or archived. Counted apart
	// from Cleared because the two say different things about the same row:
	// one that the condition went, one that the record did.
	Departed  int64
	Readiness string
	Status    string
}

// walked is what one pass of the rules came to, before anything is written.
//
// ONE walk serves the nightly pass and the preview a human reads before
// starting the cycle. Two copies would let the preview promise findings the run
// it authorises then does not raise, which is the one way a preview can be
// worse than no preview at all.
type walked struct {
	// eligible is counted in the LOOP, one per deal actually evaluated. Taken
	// from len(subjects) it would be the same number the query returned, which
	// makes the census assert x == x and leaves a loop that broke early looking
	// complete.
	eligible int
	// owners are the eligible deals' owners and signalOwners the eligible
	// signals', one per subject.
	owners       []string
	signalOwners []string
	raised       []raised
	// seen are the logical keys of this walk's findings, and deals are the ids
	// it visited. Together they are what absence stands on: a finding whose key
	// is missing from a walk that visited its deal has no condition left.
	seen  []string
	deals []string
	// held are keys this walk could not judge, so absence does not close them.
	held []string
}

// kept are the keys the clearing leaves open.
func (w walked) kept() []string { return append(slices.Clone(w.seen), w.held...) }

// raised is one finding and the seat it belongs to. The owner comes from the
// subject rather than the rule, so it travels with the finding instead of being
// looked up a second time at the write.
type raised struct {
	finding Finding
	owner   string
}

// findings is the walk's findings alone, for readiness and for counting.
func (w walked) findings() []Finding {
	out := make([]Finding, 0, len(w.raised))
	for _, r := range w.raised {
		out = append(out, r.finding)
	}
	return out
}

// contributions are the seats behind this walk's figures.
func (w walked) contributions() Contributions {
	out := Contributions{DealOwners: w.owners, Raised: make([]Contribution, 0, len(w.raised))}
	for _, r := range w.raised {
		out.Raised = append(out.Raised, Contribution{Finding: r.finding, Owner: r.owner})
	}
	return out
}

// askEveryRule asks every rule of every subject, once, and writes nothing.
//
// A rule whose sources were not read tonight is not asked. Its finding would be
// a claim about what nobody looked at: an unread mailbox shows silence on every
// deal. Nor is a rule the deal's viability decision answered otherwise.
func askEveryRule(now time.Time, subjects []Subject, cfg Config, coverage []SourceCoverage) walked {
	var out walked
	askable := sourcesRead(coverage)
	for _, subject := range subjects {
		out.deals = append(out.deals, subject.DealID)
		out.owners = append(out.owners, subject.Owner)
		out.eligible++
		if key := heldKey(subject); key != "" {
			out.held = append(out.held, key)
		}
		for _, rule := range Rules() {
			if !askable(rule) || answeredOtherwise(rule, subject) {
				continue
			}
			found := rule.Ask(now, subject, cfg)
			if found == nil {
				continue
			}
			out.raised = append(out.raised, raised{finding: *found, owner: subject.Owner})
			out.seen = append(out.seen, LogicalKey(*found))
		}
	}
	return out
}

// Scan asks every rule of every live open deal, once, and records what it found.
//
// It NEVER refuses to start. An upstream that could not be read makes the run
// incomplete and its readiness `checks_incomplete` — it does not make the run
// absent. Refusing would produce no record in exactly the case this pass exists
// to report, and the brief waiting on it would run without ever learning why.
func (s *Scanner) Scan(ctx context.Context, now time.Time) (Result, error) {
	var out Result
	err := s.store.InTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		// ONE pass at a time, and the lock is the whole reason a human may ask
		// for one. Two overlapping passes walk two snapshots, and CloseCleared
		// closes any open finding its own walk did not re-mint — so the older
		// snapshot can close a finding the newer one just raised, and the deal
		// it belongs to loses the task that was about to be minted for it.
		// Nothing arbitrated this while the nightly sweep was the only caller.
		//
		// The key carries no workspace, following LockWriteIdentity's own rule:
		// one installation serves one company, so a workspace would distinguish
		// nothing. A pass that has to wait is correct — it runs next, over the
		// records the first one left.
		if err := storekit.LockWriteIdentity(ctx, tx, "assurance", "pass"); err != nil {
			return err
		}
		runID, err := s.store.StartRun(ctx, tx, now)
		if err != nil {
			return err
		}
		out.RunID = runID
		// Before the deals are read, so every change at or below it was
		// committed before this pass looked (freshness.go).
		position, err := s.store.readInputPosition(ctx, tx)
		if err != nil {
			return err
		}

		coverage := s.coverage(ctx, tx, now)
		for _, c := range coverage {
			if err := s.store.RecordCoverage(ctx, tx, runID, c); err != nil {
				return err
			}
		}

		subjects, err := s.subjects(ctx, tx, now, coverage)
		if err != nil {
			// The deals could not be read at all. The run still stands and
			// says so, because a missing run is the one answer that tells
			// nobody anything.
			//
			// The RESULT says so too. Returning an empty one would leave the
			// row correct and the caller — a job that logs what the pass came
			// to — reporting nothing about the night the check could not run,
			// which is the night worth reporting.
			out.Status = StatusIncomplete
			out.Readiness = ReadinessChecksIncomplete
			return s.store.FinishRun(ctx, tx, runID, Eligible{}, 0, out.Status, out.Readiness)
		}

		pass := askEveryRule(now, subjects, s.cfg, coverage)
		out.EligibleSignals, err = s.askSignals(ctx, tx, now, &pass)
		if err == nil {
			err = s.askCalls(ctx, tx, now, &pass)
		}
		if err == nil {
			err = s.askPairs(ctx, tx, now, nil, &pass)
		}
		if err != nil {
			out.Status = StatusIncomplete
			out.Readiness = ReadinessChecksIncomplete
			return s.store.FinishRun(ctx, tx, runID, Eligible{Deals: pass.eligible, DealOwners: pass.owners}, 0, out.Status, out.Readiness)
		}
		out.EligibleDeals = pass.eligible
		for _, r := range pass.raised {
			if err := s.store.UpsertException(ctx, tx, r.finding, r.owner); err != nil {
				return err
			}
		}
		if err := s.store.RecordReceipts(ctx, tx, runID, subjects); err != nil {
			return err
		}
		// Which findings THIS run saw, before the clearing below removes the
		// ones it did not. Recorded from the same `seen` set that decides what
		// stays open, so the membership and the clearing can never disagree
		// about what tonight observed.
		if err := s.store.RecordRunFindings(ctx, tx, runID, pass.seen); err != nil {
			return err
		}
		if pass, err = s.store.withoutAnswered(ctx, tx, pass); err != nil {
			return err
		}
		out.Findings = len(pass.raised)
		if err := s.closeAbsent(ctx, tx, coverage, pass, &out); err != nil {
			return err
		}
		return s.conclude(ctx, tx, runID, position, coverage, pass, &out)
	})
	if err != nil {
		return Result{}, err
	}
	return out, nil
}

// closeAbsent closes what a complete walk of every subject no longer finds.
func (s *Scanner) closeAbsent(ctx context.Context, tx pgx.Tx, coverage []SourceCoverage, pass walked, out *Result) error {
	// A finding this complete walk did not raise again has no condition left.
	// It closes only for rules whose sources were read tonight: absence is a
	// claim, and it stands on what was looked at.
	cleared, err := s.store.CloseCleared(ctx, tx, clearableTypes(coverage), pass.deals, pass.kept())
	if err != nil {
		return err
	}
	out.Cleared = cleared
	if s.pairs != nil {
		// Pair findings are not a rule's, so clearableTypes never names them,
		// and a one-deal pass that never read the pairs must not close them.
		// Only a full pass that read them says a pair is gone.
		pairs, err := s.store.CloseCleared(ctx, tx, []string{TypeDuplicateMotion}, pass.deals, pass.seen)
		if err != nil {
			return err
		}
		out.Cleared += pairs
	}
	for _, sweep := range []struct {
		wired bool
		fn    func(context.Context, pgx.Tx, []string) (int64, error)
	}{{s.signals != nil, s.store.closeAbsentSignals}, {s.calls != nil, s.store.closeAbsentCalls}} {
		if !sweep.wired {
			continue
		}
		closed, err := sweep.fn(ctx, tx, pass.seen)
		if err != nil {
			return err
		}
		out.Cleared += closed
	}
	// Then the findings whose deal went, which the clearing above leaves
	// alone because it never walked that deal. Every rule type: an unread
	// source says nothing about a deal that is won, lost or archived. It asks
	// the deal rather than taking the complement of tonight's set, so a short
	// read closes nothing it should not.
	out.Departed, err = s.store.CloseDeparted(ctx, tx, nil, pass.deals)
	return err
}

// conclude grades a pass that read the deals and closes its run. Only a
// complete run records what it read: a missed source's changes went unread.
func (s *Scanner) conclude(
	ctx context.Context, tx pgx.Tx, runID ids.UUID, position inputPosition, coverage []SourceCoverage, pass walked, out *Result,
) error {
	out.Readiness = Readiness(coverage, pass.findings(), s.cfg)
	out.Status = StatusComplete
	if out.Readiness == ReadinessChecksIncomplete {
		out.Status = StatusIncomplete
	}
	if out.Status == StatusComplete {
		if err := s.store.recordReadThrough(ctx, tx, runID, position); err != nil {
			return err
		}
	}
	eligible := Eligible{Deals: out.EligibleDeals, Signals: out.EligibleSignals, DealOwners: pass.owners, SignalOwners: pass.signalOwners}
	return s.store.FinishRun(ctx, tx, runID, eligible, out.Cleared, out.Status, out.Readiness)
}

// clearableTypes names the rule types whose findings tonight's pass may close
// in absence: every source the rule needs was actually read. A rule with no
// declared needs stands on the subjects read alone, which succeeding is what
// got us here.
//
// A retired type is clearable on the same terms. No rule raises it, so a pass
// that read its sources finds it absent everywhere it walked.
func clearableTypes(coverage []SourceCoverage) []string {
	read := sourcesRead(coverage)
	var out []string
	for _, rule := range append(Rules(), retiredRules...) {
		if read(rule) {
			out = append(out, rule.Type)
		}
	}
	return out
}

// sourcesRead answers, for one rule, whether every source it needs was
// actually read tonight. Raising and clearing ask this one question.
func sourcesRead(coverage []SourceCoverage) func(Rule) bool {
	checked := map[string]bool{}
	for _, c := range coverage {
		checked[c.Source] = c.State == CoverageChecked
	}
	return func(rule Rule) bool {
		for _, need := range rule.Needs {
			if !checked[need] {
				return false
			}
		}
		return true
	}
}
