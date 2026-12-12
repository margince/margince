// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The one sentence above the queue, and the scope it is counted over.

import (
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

// summarize counts the day in the figures the header states.
//
// OVER `considered`, which is every candidate this read weighed — not the page.
// The sentence carries five figures and `total` was always the day's, so
// counting the four bands over the page put two scopes in one sentence: a rep
// with 118 urgent items behind Show more was told "11 urgent … 165 in all", and
// the four figures did not move as they paged while the total did not move
// either, for the opposite reason.
//
// The older rule this replaces — count what the queue CARRIES, so the line and
// the rows cannot disagree — was written when a twelve-item page was reported
// as a total and the rest was unreachable. The rest is reachable now, and the
// line's own contract says these figures describe the whole assembled day.
//
// Held by: TestTheSummaryCountsTheDayAndNotThePage
// (backend/internal/compose/attention/worklist_test.go).
func summarize(rows []ranked, bar materialBar) crmcontracts.WorklistSummary {
	// Always sent, never omitted: the field is optional in the contract so an
	// older client keeps working, but this server always counts it, and a
	// missing figure would read as "no work in the middle" rather than as "this
	// server does not answer that".
	inPlay := 0
	summary := crmcontracts.WorklistSummary{Total: len(rows), InPlay: &inPlay}
	// The partition, counted in the same walk as the four signals beside it so
	// the two cannot be taken over different populations.
	buckets := crmcontracts.WorklistBuckets{}
	bar.stateOn(&summary)
	for _, row := range rows {
		item := row.item
		// The row's OWN level, not the one a pin may have overwritten. These
		// figures answer what the day holds — `urgent` means somebody is
		// waiting or a promise is breaking — and a rep pinning a piece of
		// hygiene to the top of their morning has made neither true. Counting
		// the sort level here let one reader's ordering preference move a
		// number their manager reads.
		level := semanticLevelOf(row)
		// Every level reaches one of the three arms, so no row is missing from
		// the line. Without the default, levels 3 to 5 — material risk, agreed
		// work, blocking decisions — fell between the two and a queue holding
		// only at-risk deals reported three zeros over a page full of rows.
		switch {
		case urgentWork(row):
			summary.Urgent++
		case level >= levelRoutine:
			summary.LowerPriority++
		default:
			inPlay++
		}
		// Asked of every item whatever its level, so an overdue promise counts
		// here AND above. These are four questions about the day rather than
		// four slices of it, which is what the contract says.
		if item.Overdue != nil && *item.Overdue {
			summary.Due++
		}
		bucketOf(row, level, &buckets)
	}
	summary.Buckets = &buckets
	return summary
}

// bucketsOf is the partition alone, over the same rows and the same precedence.
//
// A walk freezes what the day STARTED with, and that is this figure rather than
// the whole summary: the sibling signals are questions about the day, which a
// resumed page answers freshly, while the partition is the headline a reader
// watches and must not see climb behind them.
//
// It runs the same bucketOf the summary does rather than a second reading of
// the same rule — two spellings of one precedence would put a different
// headline on a frozen walk than on the read that froze it.
func bucketsOf(rows []ranked) crmcontracts.WorklistBuckets {
	buckets := crmcontracts.WorklistBuckets{}
	for _, row := range rows {
		bucketOf(row, semanticLevelOf(row), &buckets)
	}
	return buckets
}

// semanticLevelOf is what a row MEANS, as against where a pin sorts it.
//
// A pin overwrites item.Level to lift a row to the top, and every figure that
// answers "what does the day hold" reads underneath it: `urgent` means somebody
// is waiting or a promise is breaking, and a rep pinning hygiene to the top of
// their morning has made neither true.
//
// Read by three callers — the summary's bands, its partition, and the partition
// a walk freezes — and three copies of a rule this subtle is how one of them
// quietly stops agreeing with the others.
//
// Held by: TestAPinnedRowIsCountedAtWhatItMeans (worklistbuckets_test.go),
// which fails when the sort level reaches a figure that answers what the day
// holds.
func semanticLevelOf(row ranked) int {
	if row.pinned || row.reminded {
		return row.semanticLevel
	}
	return row.item.Level
}

// bucketOf puts one row in exactly one bucket.
//
// A PRECEDENCE, not four tests. The figures beside it ask four independent
// questions about the day and deliberately double-count — an overdue promise is
// both urgent and due. These four slice the day instead, so the first arm that
// matches takes the row and the four sum to `total`. Written as one switch
// because that is the shape the property needs: no row can fall through, and no
// row can be taken twice.
//
// DESTINATION LEADS, because "is this seller work" outranks "how soon". A
// duplicate pair somebody must judge is not urgent seller work however long it
// has waited, and counting it as urgent would put it in a sentence a rep reads
// as their morning.
//
// Held by TestTheBucketsPartitionTheDay; bucketcases.json holds pressureOf to it.
func bucketOf(row ranked, level int, buckets *crmcontracts.WorklistBuckets) {
	if destinationOf(row) != destinationToday {
		buckets.Review++
		return
	}
	switch {
	case level <= levelPromise:
		buckets.Urgent++
	case dueToday(row):
		buckets.DueToday++
	default:
		buckets.Planned++
	}
}

// dueToday is whether this row's clock runs out before the day does.
//
// The DEADLINE, not the overdue flag. Reading `overdue` alone answered the
// bucket's own name wrongly in the direction that hurts: a task due at 14:00 is
// not yet overdue, so it fell into `planned`, and the sentence told a rep
// nothing was due today while a deadline sat in their afternoon.
//
// A non-zero deadline USED to be enough, on the ground that every due-dated
// lane was read to `endOfDay` and so a row carrying one had it inside today.
// The task lane now also carries what is coming — tomorrow, this week, later —
// and under the old reading every one of those counted as due today, which is
// the same sentence being wrong in the other direction.
//
// So the row's own group decides it where there is one. It is resolved once per
// assembly against the same boundary the lanes were read to, which is what
// keeps the count and the headings agreeing. A dated row from a lane that
// carries no group is unchanged: those are all read to endOfDay, so their
// deadline is still inside today by construction.
func dueToday(row ranked) bool {
	if group := row.item.DueGroup; group != nil {
		return *group == crmcontracts.WorklistItemDueGroupWorklistDueGroupToday ||
			*group == crmcontracts.WorklistItemDueGroupWorklistDueGroupOverdue
	}
	if !row.deadlineAt.IsZero() {
		return true
	}
	return row.item.Overdue != nil && *row.item.Overdue
}

func urgentWork(row ranked) bool { return semanticLevelOf(row) <= levelPromise }

func summaryPopulation(considered, filtered []ranked, view, filter string) []ranked {
	if filter == string(crmcontracts.WorklistFilterProspecting) {
		return filtered
	}
	return outstanding(considered, view)
}
