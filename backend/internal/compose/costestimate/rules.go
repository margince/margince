// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package costestimate

import (
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
)

// unitRule is the single source of truth for how ONE unit rule's units and
// floor are computed. Centralizing the per-rule differences here — keyed by the
// contract's cost-unit rule NAME — replaces the switch statements that used to
// spread this logic across the estimator, so a new priced task is a contract
// entry naming a rule rather than three switch arms a change can silently miss.
// TestEveryBackfillTaskHasAUnitRule is the build guardrail: it fails if a
// backfill task lacks a rule (or a rule is incomplete).
type unitRule struct {
	// observedUnits computes the expected units for scanned messages from a
	// COMPLETED backfill yield (the caller guarantees y.Scanned > 0). ok=false
	// means the yield cannot anchor this task's ratio, so the caller floors and
	// marks the estimate heuristic — this is where enrich's zero-contacts guard lives.
	observedUnits func(scanned int64, y capture.BackfillYields) (units int64, ok bool)
	// observedDenom is the observed-unit count the window's served slices are
	// divided by for the priced-slice cost. For classify it is the count of settled
	// messages, labeled or declined, which absorbs batching and solo re-asks.
	// Otherwise it is the summed COMPLETED served
	// calls (one enrich call per contact, one embed call per entity). Completed —
	// not all served — so a metering_failed retry, whose spend rides the token
	// numerator, does not inflate the call denominator and divide its own cost out.
	observedDenom func(slices []ai.ServedTaskTotal, settled int64) int64
	// denomIsCalls says whether observedDenom counts calls rather than another
	// unit. It decides how a partly-unpriced mix re-weights. A call-based
	// denominator (enrich per contact, embed per entity) scales pricedDenom by
	// pricedCalls/Σcalls. Classify counts settled messages, and one call is a
	// variable-size batch. That reweight would overquote there: a 10-message
	// priced batch and a 1-message unpriced retry are one call each. Its priced
	// cost spreads over the full denominator. The unpriced share falls to $0.
	denomIsCalls bool
	// floor is the per-UNIT token means for the cold-start work-shape floor,
	// derived from the real prompt shape (the constants + rationale in floor.go).
	// Non-zero for every backfill task (asserted by the fitness test).
	floor ai.Usage
}

// unitRulesByName keys the backfill rules by the contract's cost-unit rule name
// — one table for volume, denominator, and floor. The contract says WHICH rule
// prices a task; this package says what the rule computes, so neither half can
// drift without the other failing the build.
var unitRulesByName = map[string]unitRule{
	"per_message": {
		// units = captured messages, scaled from the yield's captured/scanned ratio.
		observedUnits: func(scanned int64, y capture.BackfillYields) (int64, bool) {
			return scanned * y.Captured / y.Scanned, true // messages
		},
		observedDenom: func(_ []ai.ServedTaskTotal, settled int64) int64 { return settled },
		denomIsCalls:  false, // settled MESSAGES, not calls: a call is a variable-size batch
		// Per message: the truncated body plus the batch system/schema prompt
		// amortized across the batch; one short verdict out.
		floor: ai.Usage{
			TokensIn:  classifyBodyLimit/charsPerToken + classifySystemTokens/classifyBatchSize,
			TokensOut: classifyVerdictTokens,
		},
	},
	"per_contact": {
		// A zero contacts_created is "ratio unavailable", not "zero contacts": a run
		// counts only the counterparties its own pages minted, so a window whose
		// senders were all already known, suppressed, or deferred to the verdict
		// engine reads zero while a wider window would still create plenty. Reporting
		// ok=false floors to the named default, which is honest; a silent
		// observed-0 on a consent number — quoting $0 enrich to the user — is not.
		observedUnits: func(scanned int64, y capture.BackfillYields) (int64, bool) {
			if y.ContactsCreated == 0 {
				return 0, false
			}
			return scanned * y.ContactsCreated / y.Scanned, true // contacts
		},
		observedDenom: func(slices []ai.ServedTaskTotal, _ int64) int64 { return sumCompletedCalls(slices) },
		denomIsCalls:  true, // one enrich call per contact
		// Per contact: the trailing signature lines plus the extraction prompt in,
		// a small field bundle out.
		floor: ai.Usage{
			TokensIn:  signatureLineCount*signatureLineTokens + enrichSystemTokens,
			TokensOut: enrichFieldsTokens,
		},
	},
	"per_entity": {
		// contact/company embed entities are counted from the run's own committed
		// yields, which are an honest UNDER-count: a sender the tier gate deferred
		// is resolved by the verdict engine long after the page that saw it, and
		// the contact it may eventually mint is nobody's page to claim. Embeddings
		// is NOT floored on that shortfall: captured is exact and dominates the
		// entity mix, so the observed ratio stays the honest anchor.
		observedUnits: func(scanned int64, y capture.BackfillYields) (int64, bool) {
			return scanned * (y.Captured + y.ContactsCreated + y.CompaniesCreated) / y.Scanned, true // entities
		},
		observedDenom: func(slices []ai.ServedTaskTotal, _ int64) int64 { return sumCompletedCalls(slices) },
		denomIsCalls:  true, // one embed call per entity
		// Per entity: input-only — no output, no cache.
		floor: ai.Usage{TokensIn: embedItemTokens},
	},
	"per_sender": {
		// The verdict rules on every first-time sender, and most kinds mint no
		// contact. So units are the larger of the contacts minted and the cold
		// sender density, which keeps a run of noise senders from reading as none.
		observedUnits: func(scanned int64, y capture.BackfillYields) (int64, bool) {
			senders := max(y.ContactsCreated, int64(float64(y.Captured)*defaultContactsPerMsg))
			return scanned * senders / y.Scanned, true
		},
		observedDenom: func(slices []ai.ServedTaskTotal, _ int64) int64 { return sumCompletedCalls(slices) },
		denomIsCalls:  true, // one verdict call per sender
		floor:         ai.Usage{TokensIn: senderVerdictInTokens, TokensOut: verdictOutTokens},
	},
	"per_thread": {
		// Upper bound: a thread holds one or more captured messages, so counting
		// captured messages never under-quotes.
		observedUnits: func(scanned int64, y capture.BackfillYields) (int64, bool) {
			return scanned * y.Captured / y.Scanned, true
		},
		observedDenom: func(slices []ai.ServedTaskTotal, _ int64) int64 { return sumCompletedCalls(slices) },
		denomIsCalls:  true, // one verdict call per thread
		floor:         ai.Usage{TokensIn: threadVerdictInTokens, TokensOut: verdictOutTokens},
	},
}

// unitRuleFor resolves the rule the contract names for a task. The bool is
// false for an unpriced task — which is honest, not an error: cost stays
// transparency, never a gate.
func unitRuleFor(task ai.Task) (unitRule, bool) {
	name := ai.CostUnitFor(task)
	if name == "" && task == ai.TaskEmbeddings {
		// embed is a contract section, not a task, so its rule is named there.
		name = ai.EmbedCostUnit()
	}
	if name == "" {
		return unitRule{}, false
	}
	rule, ok := unitRulesByName[name]
	return rule, ok
}

// backfillTasks is the closed set of tasks the backfill preview prices — the
// three AI passes a connect-time backfill drives (ai-operational-spec §2.8/§2.9
// + the embed lane). It is iterated in this fixed order for a deterministic
// estimate; TestEveryBackfillTaskHasAUnitRule asserts it matches the set of
// tasks the contract prices exactly.
var backfillTasks = []ai.Task{
	ai.TaskCaptureClassify, ai.TaskEnrich, ai.TaskCaptureCounterpartyVerdict,
	ai.TaskCaptureConfidentialityVerdict, ai.TaskEmbeddings,
}

// sumCompletedCalls totals the COMPLETED served calls (error_sentinel IS NULL,
// excluding metering_failed retries) across a task's window slices — the
// observed-unit denominator for the tasks that fire one call per unit (enrich
// per contact, embeddings per entity). A metering_failed retry spent tokens
// (carried in the token sums) but completed no fresh unit, so it must not be
// counted here: doing so would inflate the denominator and cancel its own cost.
func sumCompletedCalls(slices []ai.ServedTaskTotal) int64 {
	var sum int64
	for _, s := range slices {
		sum += s.CompletedCalls
	}
	return sum
}
