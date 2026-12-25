// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The ordering, as ONE sequence of steps.
//
// The queue makes two promises about every pair of rows: which one leads, and
// why. Those were two functions walking the same steps by hand, and the hand
// slipped — `crowded` was the first thing the ordering compared and the one
// thing the explanation never mentioned, so past the eighth waiting customer a
// row reported "nothing decided this" while crowding had decided it.
//
// Now each step is one value that knows both halves: `decides` answers whether
// this step separates the pair and which way, `explain` says so in the
// contract's own words. less() and compare() both walk this slice, so a step
// added to one is a step added to both, and a step that can decide without
// being able to describe itself cannot be written.

import (
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
)

// rankStep is one tie-break: how it orders a pair, and how it explains itself.
type rankStep struct {
	// name is for the reader of a failure, not for the wire. A step that
	// decided a pair the explanation could not describe names itself here.
	name string
	// decides reports whether this step separates the pair, and if so whether a
	// sorts first. A step that does not decide leaves the pair to the next one.
	decides func(a, b ranked) (decided, aFirst bool)
	// explain describes the decision this step just made. Called ONLY when
	// decides answered true for the same pair, so it never has to say "nothing".
	explain func(a, b ranked) briefapi.WorklistComparison
}

// rankSteps is the ordering, most decisive first.
//
// CROWDING LEADS, and it is the one thing that sorts above the level. A hundred
// unanswered customers are all genuinely level 1, so comparing levels first
// puts every one of them above the reader's overdue task and the page becomes a
// single kind of work again. The few that lead keep their level's precedence;
// the rest wait behind the other kinds — still level 1, still saying a buyer
// wrote last, just not all at once.
var rankSteps = []rankStep{
	{
		name: "pin",
		// A pin is a level difference and orders as one, but it is named
		// separately because "level" would hide the only override a reader has.
		decides: func(a, b ranked) (bool, bool) {
			if (a.item.Level == levelPinned) == (b.item.Level == levelPinned) {
				return false, false
			}
			return true, a.item.Level == levelPinned
		},
		explain: func(a, _ ranked) briefapi.WorklistComparison {
			if a.reminded && !a.pinned {
				return briefapi.WorklistComparison{Comparator: briefapi.WorklistComparisonComparatorReminder}
			}
			return briefapi.WorklistComparison{Comparator: briefapi.WorklistComparisonComparatorPin}
		},
	},
	{
		name: "band",
		// Urgent work leads, then existing customer work, then routine prospecting.
		decides: func(a, b ranked) (bool, bool) {
			ai, bi := bandRank(bandOfRow(a)), bandRank(bandOfRow(b))
			return ai != bi, ai < bi
		},
		// A band difference has three possible causes, and naming the wrong one
		// hands the reader a reason they can check and find false.
		//
		// The LEVEL is named only where the levels actually differ. Where they
		// do not, "level 4 against level 4" is a sentence that refutes itself:
		// two agreed tasks band apart because one is a lead's follow-up and the
		// other is not, and two waiting customers band apart because one is the
		// ninth of its kind. Crowding has a word of its own; the subject does
		// not, so that case falls back on the band's own name — `level` with no
		// values, which the client draws as "a different kind of work" rather
		// than as a number nobody can verify.
		explain: func(a, b ranked) briefapi.WorklistComparison {
			if a.item.Level != b.item.Level {
				return briefapi.WorklistComparison{
					Comparator: briefapi.WorklistComparisonComparatorLevel,
					Mine:       levelValue(a.item.Level),
					Theirs:     levelValue(b.item.Level),
				}
			}
			if a.crowded != b.crowded {
				return briefapi.WorklistComparison{
					Comparator: briefapi.WorklistComparisonComparatorCrowded,
				}
			}
			return briefapi.WorklistComparison{
				Comparator: briefapi.WorklistComparisonComparatorLevel,
			}
		},
	},
	{
		name: "commitment",
		decides: func(a, b ranked) (bool, bool) {
			left, right := a.priorityClass(), b.priorityClass()
			return left != right, left < right
		},
		explain: func(a, b ranked) briefapi.WorklistComparison {
			if a.imminentPromise {
				return briefapi.WorklistComparison{Comparator: briefapi.WorklistComparisonComparatorDeadline}
			}
			if a.item.Level == b.item.Level {
				return briefapi.WorklistComparison{Comparator: briefapi.WorklistComparisonComparatorLevel}
			}
			return briefapi.WorklistComparison{Comparator: briefapi.WorklistComparisonComparatorLevel, Mine: levelValue(a.item.Level), Theirs: levelValue(b.item.Level)}
		},
	},
	{
		name:    "order",
		decides: func(a, b ranked) (bool, bool) { return a.reviewRank != b.reviewRank, a.reviewRank > b.reviewRank },
		explain: func(ranked, ranked) briefapi.WorklistComparison {
			return briefapi.WorklistComparison{Comparator: briefapi.WorklistComparisonComparatorOrder}
		},
	},
	{
		name:    "crowded",
		decides: func(a, b ranked) (bool, bool) { return a.crowded != b.crowded, b.crowded },
		// No values. "Mine 8th, theirs 9th" would be a number about the lane
		// rather than about either row, and the fact the reader needs is the
		// whole of it: the row below is one of many of its kind.
		explain: func(ranked, ranked) briefapi.WorklistComparison {
			return briefapi.WorklistComparison{Comparator: briefapi.WorklistComparisonComparatorCrowded}
		},
	},
	{
		name: "level",
		decides: func(a, b ranked) (bool, bool) {
			return a.item.Level != b.item.Level, a.item.Level < b.item.Level
		},
		explain: func(a, b ranked) briefapi.WorklistComparison {
			return briefapi.WorklistComparison{
				Comparator: briefapi.WorklistComparisonComparatorLevel,
				Mine:       levelValue(a.item.Level),
				Theirs:     levelValue(b.item.Level),
			}
		},
	},
	{
		name:    "deadline",
		decides: byDeadline,
		// The dates travel only when they READ differently. byDeadline can
		// decide on overdue-versus-not while both instants render as the same
		// minute, and "16:21 against 16:21" is a reason nobody can check — the
		// live page printed exactly that. When the date DID decide but reads
		// alike, the row says so plainly rather than falling through to a
		// comparator that decided nothing.
		explain: func(a, b ranked) briefapi.WorklistComparison {
			if sameMinute(a.deadlineAt, b.deadlineAt) {
				return briefapi.WorklistComparison{
					Comparator: briefapi.WorklistComparisonComparatorDeadline,
				}
			}
			return briefapi.WorklistComparison{
				Comparator: briefapi.WorklistComparisonComparatorDeadline,
				Mine:       dateValue(a),
				Theirs:     dateValue(b),
			}
		},
	},
	{
		name:    "expected_revenue",
		decides: byExpected,
		explain: func(a, b ranked) briefapi.WorklistComparison {
			return briefapi.WorklistComparison{
				Comparator: briefapi.WorklistComparisonComparatorExpectedRevenue,
				Mine:       moneyValue(a),
				Theirs:     moneyValue(b),
			}
		},
	},
	{
		// The night's own reading of which deal is worth the morning, read AFTER
		// money and before age.
		//
		// Money first because a bigger deal at risk is the product's rule and not
		// a model's opinion. Age after, because "this one has waited longer" is a
		// fact about the reader's own queue and the composite is a judgement about
		// the deal — where the night has an opinion, it should outrank the clock.
		//
		// Rows the night never ranked carry zero and therefore lose this step to
		// any row it did, which is correct: a deal the brief considered and scored
		// is one it has something to say about, and a deal it never saw is not.
		name: "opportunity",
		decides: func(a, b ranked) (bool, bool) {
			return a.opportunity != b.opportunity, a.opportunity > b.opportunity
		},
		explain: func(a, b ranked) briefapi.WorklistComparison {
			return briefapi.WorklistComparison{
				Comparator: briefapi.WorklistComparisonComparatorOpportunity,
				Mine:       scoreValue(a.opportunity),
				Theirs:     scoreValue(b.opportunity),
			}
		},
	},
	{
		name: "waiting_days",
		// Ordered on the BOUNDED age and reported as the TRUE one: the bounded
		// value is what decided, and the true value is what the row itself says
		// and a reader can check. Where the ceiling clipped both sides they tie
		// here and the next step decides, so no row claims an age decided it
		// once the ages had stopped mattering.
		decides: func(a, b ranked) (bool, bool) {
			return a.waitingRank != b.waitingRank, a.waitingRank > b.waitingRank
		},
		explain: func(a, b ranked) briefapi.WorklistComparison {
			return briefapi.WorklistComparison{
				Comparator: briefapi.WorklistComparisonComparatorWaitingDays,
				Mine:       daysValue(a.waitingDays),
				Theirs:     daysValue(b.waitingDays),
			}
		},
	},
	{
		name:    "relationship",
		decides: func(a, b ranked) (bool, bool) { return a.strength != b.strength, a.strength > b.strength },
		explain: func(ranked, ranked) briefapi.WorklistComparison {
			return briefapi.WorklistComparison{
				Comparator: briefapi.WorklistComparisonComparatorRelationship,
			}
		},
	},
	{
		name: "occurrence",
		decides: func(a, b ranked) (bool, bool) {
			return !a.occurredAt.Equal(b.occurredAt), a.occurredAt.Before(b.occurredAt)
		},
		// Named as waiting_days, because that is the word the contract has for
		// "the older one leads" and the client already draws it. The contract's
		// `order` means every step tied, and reporting it here would tell the
		// reader something false about their own page.
		//
		// Published as a DAY COUNT, the shape the comparator name already
		// promises — not the raw instant, which is what the waiting lane's own
		// sibling step above already learned not to do. The two travel only
		// when they would read as different day counts: two rows nine seconds
		// apart both waited "12 days", and offering "12 against 12" as the
		// reason decided nothing a reader could check.
		explain: func(a, b ranked) briefapi.WorklistComparison {
			aDays, bDays := daysSince(a.occurredAt, a.asOf), daysSince(b.occurredAt, b.asOf)
			if aDays == bDays {
				return briefapi.WorklistComparison{
					Comparator: briefapi.WorklistComparisonComparatorWaitingDays,
				}
			}
			return briefapi.WorklistComparison{
				Comparator: briefapi.WorklistComparisonComparatorWaitingDays,
				Mine:       daysValue(aDays),
				Theirs:     daysValue(bDays),
			}
		},
	},
}
