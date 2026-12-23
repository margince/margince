// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// How the day is ORDERED. The lane feed answers "which producers have rows?";
// this answers "what should I do next?", which needs a rule rather than a layout.
//
// HARD LEVELS first, tie-breaks only inside a level. A product decision and not
// a score, because a score lets a large enough pile of cheap work outrank a
// customer waiting: sixty duplicate merges never reach the top, one unanswered
// buyer always does.
//
// Inside a level: deadline → expected revenue → waiting days → relationship →
// occurrence. Deadline leads because a date somebody agreed to is the one fact
// on the page that expires.

import (
	"time"

	"github.com/margince/margince/backend/internal/compose/worklistsnap"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// The hard priority bands. A level is a claim about WHAT KIND of work an item
// is, never about how much of it there is.
const (
	// levelPinned is the reader's own override, and the only one they have.
	levelPinned = 0
	// levelWaiting is somebody else's clock running: a customer waiting on a
	// reply, a meeting about to start, a legal deadline.
	levelWaiting = 1
	// levelPromise is a commitment the rep made, or an action they approved
	// and believe happened. Both are promises the product is breaking.
	levelPromise = 2
	// levelMaterialRisk is revenue at risk worth the interruption — measured
	// against the pipeline's own median, so "material" tracks the business
	// rather than a number somebody typed once.
	levelMaterialRisk = 3
	// levelAgreed is work already agreed: an assigned task, or a deal drifting
	// below the material bar.
	levelAgreed = 4
	// levelBlocking is a decision that holds up customer work, or a deal the
	// evidence says should exist.
	levelBlocking = 5
	// levelRoutine is data hygiene. It never outranks anything above it,
	// however large the pile.
	levelRoutine = 6
)

// valueNone is the comparator value for a side that has nothing to compare —
// no date, or no amount. A named constant rather than the literal at each site,
// because "nothing to compare" is a decision about the ordering and reads as one
// here, where a bare "none" in three places reads as a coincidence.
const valueNone = "none"

// valueMoney is the comparator value kind for an amount, named for the reason
// valueNone is: three sites spell it, and a typo in one would hand the client
// a value it draws as nothing.
const valueMoney = "money"

// meetingHorizon is how soon a meeting must start to become the reader's most
// urgent item. Two hours is the window in which preparing is still possible and
// no longer optional.
const meetingHorizon = 2 * time.Hour

// ranked is one item plus the facts the comparator needs, kept beside the wire
// item rather than on it: the client renders an order, and the arithmetic that
// produced it is the server's business.
type ranked struct {
	reviewRank   int
	leadPosition int
	// offeredToReader is an unowned row the reader was asked to keep or hand on.
	offeredToReader bool
	item            crmcontracts.WorklistItem
	// lane is the source of the lane that produced the row; empty for a row
	// read outside the day's lanes, whose own source names it.
	lane crmcontracts.WorklistItemSource
	// deadlineAt is the moment this item's clock runs out, zero when it has
	// none. Overdue items carry a past instant and sort first by that fact.
	deadlineAt time.Time
	overdue    bool
	// expectedBase is expected revenue in the currency expectedCurrency names:
	// the installation's base currency once the FX seam priced the day, which
	// is the ONLY figure by which two deals may be compared — raw minor units
	// compare a yen to a euro and get it wrong. In an assembly without the
	// seam it is the deal's own raw amount and expectedCurrency stays empty.
	expectedBase int64
	hasExpected  bool
	// expectedCurrency names expectedBase's units, empty when the figure is a
	// raw amount not genuinely in any one currency — the comparison's money
	// values claim a currency only when one is true.
	expectedCurrency string
	// waitingDays is the TRUE age of a wait, in days, and it is what a reader is
	// ever shown — both in the row's own reasons and in the comparison naming
	// why it sits above the next one.
	//
	// waitingRank is the same age bounded by the ordering ceiling, and it is
	// what decides the order. The two are separate fields because they are read
	// by different callers for different purposes, and a single field serving
	// both published the bounded number as though it were the real one: a row
	// saying "waiting 180 days" while its own explanation compared 30 against
	// 20, which is a reason nobody can check.
	// threaded says the message behind a waiting row belongs to a conversation.
	//
	// Carried on the ranked row rather than on the wire item, because it is not
	// a fact a client needs — what a client needs is the dispositions it
	// produces, which is what travels. Zero for every other source, and read
	// only where the source is waiting.
	threaded bool
	// pinned says the reader put this row at the top, and semanticLevel is the
	// level its own classifier gave it before the pin overwrote item.Level.
	//
	// A flag rather than reading semanticLevel for both facts, because the pin
	// level IS zero: a row whose classifier level was somehow zero would be
	// indistinguishable from an unpinned one, and the reasoning that this
	// cannot happen is exactly the kind that stops being true quietly.
	//
	// The pair exists because a pin moves where a row SORTS and says nothing
	// about what it is. The summary's `urgent` counts rows where somebody is
	// waiting or a promise is breaking, and a rep pinning a piece of hygiene
	// has made neither true — reading one field for both questions let one
	// reader's ordering preference move a figure their manager reads.
	pinned        bool
	semanticLevel int
	// reminded says the row is a task of the reader's whose reminder came due.
	// It sorts at the pin level for the same reason, and means what it meant.
	reminded bool
	// pulledForward says a later task stands in today's work because its
	// follow-up reminder is due now. Its window's count still holds it.
	pulledForward bool
	// pastRanking says the backlog tail read this row below the ranked top.
	pastRanking bool
	// uncrowdable exempts the row from crowding: the reader's own meeting,
	// within meetingHorizon, that they have not confirmed they are ready for.
	uncrowdable bool
	// opportunity is the overnight brief's own composite for this deal, between
	// 0 and 1, and zero where the night did not rank it.
	//
	// A TIE-BREAK INSIDE A LEVEL and never a level of its own. The night ranks
	// deals against each other on facts the day's lanes do not gather; the
	// levels are the product's hard rule about what kind of work outranks what.
	// Letting this cross a level would be the second ranking system the one feed
	// exists to end, so ranksteps.go reads it only after every earlier step has
	// tied, and TestTheOpportunityStepNeverChangesARowsSemanticLevel holds it.
	opportunity float64
	waitingDays int
	waitingRank int
	strength    int
	occurredAt  time.Time
	// newestMember is a folded group's newest member moment, and subjectMovedAt
	// the lane's subject_moved_at. Both bring a row marked done back (done.go).
	newestMember   time.Time
	subjectMovedAt time.Time
	// asOf is the one instant every row in the same page was classified
	// against, carried onto the row rather than threaded through every step
	// signature. The occurrence step reads it to turn occurredAt into how many
	// days ago that was, which is the shape its comparator name (waiting_days)
	// already promises, for every source that falls through to it rather than
	// only the one lane that computes a day count for itself.
	asOf time.Time
	// ownerRef is the producer's attribution for both scope and display.
	ownerRef ownerRef
	// contact is WHO a waiting row is about, when it names one.
	//
	// The subject cannot answer this. A wait carrying both a deal and a contact
	// takes the DEAL as its subject — the deal says more about what the reply
	// is for — so the contact vanishes from the row even though the lane
	// resolved them. The decay suppressor needs exactly that contact: without
	// it a contact appears twice, once as unanswered and once as gone quiet, and
	// the pair reads as the page contradicting itself.
	//
	// Zero means the wait names no contact, which is a real state: a thread can
	// be filed under a company alone.
	contact ids.UUID
	// foldedFrom names the sources of the rows this one stands for, once per
	// member. A folded group is shown INSTEAD of its members, so a count of
	// what the reader can see has to attribute it back to them — otherwise
	// every folded source reports zero shown, which reads as "nothing from
	// this source" rather than "folded into one row".
	foldedFrom []crmcontracts.WorklistItemSource
	// members names the rows this one stands for, by their own identities.
	//
	// A folded group's id is SYNTHETIC — minted from its key and cause — so it
	// exists only while the fold produces it. A walk that froze the group row
	// would lose the whole group the moment one member is dealt with and the
	// rest fall below the fold floor: the group reads as gone and its surviving
	// members, work the reader was already walking, read as newly arrived.
	//
	// So a walk freezes these instead, and the group is whatever today's fold
	// makes of the members that remain.
	members []worklistsnap.Row
	// What a routine contact decision is ABOUT, for the group it joins. Read
	// from the staged payload rather than re-derived here: the verdict engine
	// already decided who the address belongs to, and a second opinion would
	// put the same decision in two groups on two reads.
	machineSender bool
	knownCompany  bool
	// crowded marks a row that is one of many of its kind. It sorts below its
	// unmarked siblings so one kind of work cannot fill the page, and it
	// changes nothing else: the row is still what it is, and every count that
	// reads its level still reads the truth.
	crowded bool
}

// stampAsOf marks every row with the instant the page was read at, in one
// place rather than by each classifier — so a row born from any lane or fold
// carries the same reference the occurrence step needs to turn its occurredAt
// into a day count.
func stampAsOf(rows []ranked, asOf time.Time) []ranked {
	for i := range rows {
		rows[i].asOf = asOf
	}
	return rows
}

// rankAll orders the day and explains itself.
//
// The explanation is produced HERE, during the sort, rather than by re-comparing
// on the client: the tie-breaks depend on the base-currency conversion and the
// material threshold, both of which the server holds and the browser does not.
func rankAllFor(rows []ranked, reader ids.UUID) []crmcontracts.WorklistItem {
	sortByRank(rows)
	return renderInOrder(rows, reader)
}

// renderInOrder stamps the wire fields onto rows ALREADY in the order they are
// to be drawn.
//
// Split from the sort above because a frozen walk arrives pre-ordered and must
// stay that way: its sequence is a previous run of the comparator, and running
// the comparator again returns the same rows in today's order instead of the
// one the reader was shown. That was a real defect and not a hypothetical —
// the walk's own pager kept its order correctly and this function undid it two
// lines later, which the acceptance test caught only once its fixture used a
// day whose ranking actually moves.
//
// Everything below is a function of a row's POSITION among the rows given, so
// it is correct for either caller: the comparison names the row that follows,
// and the band describes where this row sits on the page it is on.
func renderInOrder(rows []ranked, reader ids.UUID) []crmcontracts.WorklistItem {
	out := make([]crmcontracts.WorklistItem, 0, len(rows))
	for i, row := range rows {
		item := row.item
		urgent := urgentWork(row)
		item.Urgent = &urgent
		// Every row but the last says what it beat, and how. The last has
		// nothing below it, so it says nothing rather than inventing a
		// comparison against a row that is not there.
		// A row past the ranking was never compared with its neighbours. So
		// neither it nor the ranked row above it claims an order over the other.
		if i+1 < len(rows) && !row.pastRanking && !rows[i+1].pastRanking {
			comparison := compare(row, rows[i+1])
			item.AboveNext = &comparison
		}
		// What this row offers a reader who is NOT going to answer it now, and
		// which of its verbs is the step. Stamped here rather than by each
		// classifier, so a source added later carries a primary action by
		// arriving in this loop instead of by its author remembering to.
		if offered := dispositionsFor(row, reader); offered != nil {
			item.Dispositions = &offered
		}
		item.PrimaryAction = primaryActionFor(item)
		// A row built without a time states one anyway, since the wire requires it.
		item.OccurredPrecision = precisionOf(&item.OccurredPrecision)
		// The heading this row sits under. Stamped after the sort, so it
		// describes a row's place on the page it is actually on.
		band := crmcontracts.WorklistItemBand(bandOfRow(row))
		item.Band = &band
		// Which part of the morning it belongs to — a LABEL, not an order.
		// Stamped after the band because it reads the band, and after the sort
		// for the same reason the band is: it describes a row's place on the
		// page it is actually on. briefsections.go states why a client may draw
		// this and may not partition by it.
		// An unplaced category yields no section, and no section is DRAWN rather
		// than sent empty: the field is optional on the wire, and a client
		// reading "" would have an enum value its own generated types do not
		// carry. Absent is the honest answer — the row is still ranked, still
		// explained, and simply carries no heading.
		//
		// backend/gates/briefsectioncensus_test.go is what makes this arm
		// unreachable in a shipped build; this is what keeps a build where it is
		// reachable from putting a value on the wire that no client can read.
		if section := BriefSectionOf(item); section != "" {
			item.BriefSection = &section
		}
		// Who answers for it, as the PRODUCER said. Stamped here beside the
		// band and the primary action, and for the same reason those are: a
		// source added later carries it by arriving in this loop rather than by
		// its author remembering to.
		item.Owner = ownerOnTheWire(row, reader)
		// And which SCREEN it belongs on, from the one map that decides that.
		// Stamped for the same reason as the two above: a source added later
		// carries it by arriving here, not by its author remembering to.
		//
		// A folded group already carries its own, copied from the members it
		// stands for, so it is not overwritten with an answer derived from the
		// word `batch`.
		if item.Destination == nil {
			at := destinationOf(row)
			item.Destination = &at
		}
		out = append(out, item)
	}
	return out
}

// less orders one pair by walking rankSteps until one of them decides.
//
// The steps live in ranksteps.go beside their own explanations, so the order a
// reader is shown and the reason they are given come from one list rather than
// from two functions kept in step by hand. They had already come apart there:
// crowding was the first thing this compared and the one thing the explanation
// never mentioned.
func less(a, b ranked) bool {
	for _, step := range rankSteps {
		if decided, aFirst := step.decides(a, b); decided {
			return aFirst
		}
	}
	// The ids break a complete tie, so one read's order is the next read's
	// order. An unstable queue teaches a reader that the ranking means nothing.
	return a.item.Id < b.item.Id
}

// byDeadline answers whether a date decided this pair.
//
// Overdue beats merely due, and sooner beats later. An item with no date loses
// to one that has a near date and beats nothing — a task with no due date is
// not urgent, but it is not ahead of a deal closing tomorrow either.
func byDeadline(a, b ranked) (decided, order bool) {
	if a.overdue != b.overdue {
		return true, a.overdue
	}
	aNear, bNear := nearDeadline(a), nearDeadline(b)
	if aNear != bNear {
		return true, aNear
	}
	if aNear && bNear && !a.deadlineAt.Equal(b.deadlineAt) {
		return true, a.deadlineAt.Before(b.deadlineAt)
	}
	return false, false
}

// byExpected answers whether money decided this pair. A deal whose value is
// unknown sorts BELOW one whose value is known, never above: absence of a figure
// is not a large figure.
func byExpected(a, b ranked) (decided, order bool) {
	if a.hasExpected != b.hasExpected {
		return true, a.hasExpected
	}
	if a.hasExpected && a.expectedBase != b.expectedBase {
		return true, a.expectedBase > b.expectedBase
	}
	return false, false
}

func nearDeadline(r ranked) bool {
	return !r.deadlineAt.IsZero()
}

// compare names the FIRST step that decided a pair, with both sides' values.
//
// Walks the SAME slice less() walks, in the same order, and asks the step that
// decided to describe its own decision — so a row cannot claim a reason that
// did not decide it, and a step cannot join the ordering without being given
// words to explain itself.
func compare(a, b ranked) crmcontracts.WorklistComparison {
	if (a.leadPosition > 0 || b.leadPosition > 0) && less(b, a) {
		return crmcontracts.WorklistComparison{Comparator: crmcontracts.WorklistComparisonComparatorOrder}
	}
	for _, step := range rankSteps {
		if decided, _ := step.decides(a, b); decided {
			return step.explain(a, b)
		}
	}
	// Everything tied and the ids broke it. Saying so honestly is better than
	// naming a comparator that decided nothing; the client draws no reason line
	// for this case.
	return crmcontracts.WorklistComparison{Comparator: crmcontracts.WorklistComparisonComparatorOrder}
}

// sameMinute reports whether two instants read alike on screen. The card shows
// a date and a time to the minute, so anything finer is a difference the reader
// cannot see and must not be offered as an explanation.
func sameMinute(a, b time.Time) bool {
	return a.Truncate(time.Minute).Equal(b.Truncate(time.Minute))
}

func levelValue(level int) *crmcontracts.WorklistValue {
	value := level
	return &crmcontracts.WorklistValue{Kind: "level", Level: &value}
}

func dateValue(r ranked) *crmcontracts.WorklistValue {
	if r.deadlineAt.IsZero() {
		return &crmcontracts.WorklistValue{Kind: valueNone}
	}
	at := r.deadlineAt
	return &crmcontracts.WorklistValue{Kind: valueDate, Date: &at}
}

func moneyValue(r ranked) *crmcontracts.WorklistValue {
	if !r.hasExpected {
		return &crmcontracts.WorklistValue{Kind: valueNone}
	}
	minor := r.expectedBase
	value := &crmcontracts.WorklistValue{Kind: valueMoney, Minor: &minor}
	if r.expectedCurrency != "" {
		currency := r.expectedCurrency
		value.Currency = &currency
	}
	return value
}

// daysSince reads the calendar carried by the page's assembly instant.
func daysSince(from, asOf time.Time) int {
	return calendarDaysSince(occurredday.Moment{At: from}, asOf, asOf.Location())
}

// calendarDaysSince counts calendar days in loc from the activity's date to
// `asOf`. A same-day event is zero, and one across local midnight is one.
// Clamped at zero for the same clock-skew reason as daysSince.
func calendarDaysSince(from occurredday.Moment, asOf time.Time, loc *time.Location) int {
	return max(occurredday.DaysSince(from, asOf, loc), 0)
}

func daysValue(days int) *crmcontracts.WorklistValue {
	value := days
	return &crmcontracts.WorklistValue{Kind: "days", Days: &value}
}

// scoreValue carries a ranking judgement between 0 and 1 onto a comparison.
//
// Typed as its own kind rather than reused as a day count or a level, because a
// client draws it differently: the number orders the queue and is not a figure a
// reader can check, so the copy for it is a band and not a decimal.
func scoreValue(score float64) *crmcontracts.WorklistValue {
	value := float32(score)
	return &crmcontracts.WorklistValue{Kind: "score", Score: &value}
}

// overdueAt reports whether a due moment is behind the read instant, through the
// one authority that decides lateness product-wide.
//
// Held by: TestOnlyOnePlaceDecidesWhetherSomethingIsLate
// (backend/gates/overdueboundary_test.go).
func overdueAt(due *time.Time, asOf time.Time) bool {
	return deadline.Passed(due, asOf)
}

// taskLateAt keeps a task that asks whether our later mail kept it off the
// late list. Not yet removes the question, and the task is late again.
func taskLateAt(due *time.Time, asOf time.Time, asks *crmcontracts.WorklistMayBeDone) bool {
	return asks == nil && overdueAt(due, asOf)
}
