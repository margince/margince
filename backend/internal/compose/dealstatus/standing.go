// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// The standing of a deal: which of five states it is in, when it is due and
// whose date that is. The next move comes from nextMove and is carried along
// unchanged. This file decides only the state, the due time and the source, so
// the move rules have one copy.
//
// Order of the states, first match wins: Act now, Suggested, Review,
// Scheduled, Waiting. Every deal is in one of them.

import (
	"cmp"
	"slices"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/workweek"
)

// State is the one of five a deal is in.
type State string

// The five states, in the order they win.
const (
	StateActNow    State = "act_now"
	StateSuggested State = "suggested"
	StateReview    State = "review"
	StateScheduled State = "scheduled"
	StateWaiting   State = "waiting"
)

// Owner says whose date the due time is.
type Owner string

// The three owners of a date.
const (
	// OwnerBuyer is a date or request the buyer stated.
	OwnerBuyer Owner = "buyer"
	// OwnerSeller is a follow-up, meeting or promise the seller set.
	OwnerSeller Owner = "seller"
	// OwnerMargince is a time Margince proposes, such as a suggested call.
	OwnerMargince Owner = "margince"
)

// SourceKind says what kind of record a standing rests on.
type SourceKind string

// The kinds of source a standing cites.
const (
	SourceRequest   SourceKind = "request"
	SourceTask      SourceKind = "task"
	SourceMeeting   SourceKind = "meeting"
	SourceFollowUp  SourceKind = "follow_up"
	SourceReadiness SourceKind = "readiness"
	SourceReview    SourceKind = "review"
	SourceExchange  SourceKind = "exchange"
	SourceNone      SourceKind = "none"
)

// Source is the record a standing cites: the buyer's mail, a task, a meeting.
type Source struct {
	Kind       SourceKind
	ActivityID ids.UUID
}

const (
	// suggestionMinReadiness is how many separate pieces of evidence make a
	// call suggested. Two sentences of one mail are one piece.
	suggestionMinReadiness = 2
	// suggestionStep is the grid a suggested call time is rounded up to.
	suggestionStep = 15 * time.Minute
)

// Standing is what a deal needs on a list: its state, due time, owner and source.
type Standing struct {
	DealID ids.UUID
	State  State
	// DueAt is when the cited item is due. A day without a time of day is
	// the end of that day (DueHasTime false). Nil when nothing is dated.
	DueAt      *time.Time
	DueHasTime bool
	Owner      Owner
	Source     Source
	// EventAt is when the cited source happened or was written. Review rows
	// and Suggested rows order by it, newest first.
	EventAt *time.Time
	// SameRequest lists the other sources that state the cited request again,
	// such as the call that repeats a mail. They are one request with one row.
	SameRequest []Source
	// MoreRequests counts the open requests beyond the cited one.
	MoreRequests int
	// MoreRequestsAtLeast says a read was cut at its cap, so MoreRequests is a floor.
	MoreRequestsAtLeast bool
	// RequestIDs are the open requests counted, the cited one included. A reader
	// who may open only some of them counts only those.
	RequestIDs []ids.UUID
	// Readiness lists the separate pieces of readiness evidence, newest first,
	// one per message. The detail of an Act now row shows them too.
	Readiness []signals.Readiness
	// Move is the deal's next move as nextMove decides it. It is ActionNone
	// when the deal has none, or when the reader set it aside or may not read
	// the record it names (MoveWithheld).
	Move         crmcontracts.DealStatusCardMove
	MoveWithheld bool
}

// standingExtras are the reads a standing needs beyond the move facts.
type standingExtras struct {
	// requests are the open, readable requests, newest first.
	requests []crmcontracts.Activity
	// tasks are the open tasks, soonest due first.
	tasks     []activities.OpenTask
	readiness []signals.Readiness
	// sources hold the words and the time of each request, by activity.
	sources map[ids.UUID]activities.RequestSource
	// contradictedAt is when the newest open signal against a buy was detected.
	contradictedAt *time.Time
	// hours are the deal owner's, who is the seat the standing answers for.
	hours sellerHours
	// cut says the requests or the tasks were read to their cap.
	cut bool
}

// sellerHours is when the seller works, read on their own clock.
type sellerHours struct {
	StartMinute, EndMinute int
	Days                   []int
	Loc                    *time.Location
}

// obligation is one dated or undated thing the deal owes or waits on.
type obligation struct {
	kind    SourceKind
	id      ids.UUID
	due     *time.Time
	hasTime bool
	owner   Owner
	at      *time.Time
	request bool
	// folded are the older requests of the same key that this one replaces.
	folded []ids.UUID
}

// standingOf gives a deal its state and the one obligation it cites. The move
// is then derived for that obligation by focusedFacts, so the two never name
// different things.
func standingOf(f facts, x standingExtras) Standing {
	out := Standing{DealID: ids.UUID(f.deal.Id), State: StateWaiting, Owner: OwnerBuyer, Source: Source{Kind: SourceNone}}
	pieces := distinctReadiness(x.readiness)
	out.Readiness = pieces
	obligations, requestIDs := obligationsOf(f, x)
	obligations, openRequests := mergeSameRequest(obligations, len(requestIDs), x)
	out.RequestIDs = withoutFolded(requestIDs, obligations)
	out.MoreRequestsAtLeast = x.cut
	today, later, undated := byDueDay(obligations, f.now, f.loc)
	sortObligations(today)
	sortObligations(later)
	switch {
	case len(today) > 0:
		out.State = StateActNow
		out.apply(today[0])
		out.MoreRequests = max(0, openRequests-boolInt(today[0].request))
	case len(freshReadiness(f, pieces)) >= suggestionMinReadiness && openRequests == 0 && f.deal.Status == crmcontracts.DealStatusOpen && !readinessStale(f, pieces) && !readinessContradicted(x, pieces):
		out.State, out.Owner = StateSuggested, OwnerMargince
		suggested := nextWorkingMoment(f.now, x.hours)
		out.DueAt, out.DueHasTime = &suggested, true
		out.Source = Source{Kind: SourceReadiness, ActivityID: pieces[0].ActivityID}
		out.EventAt = &pieces[0].At
	case reviewRequest(f, openRequests) != nil:
		review := reviewRequest(f, openRequests)
		out.State, out.Owner = StateReview, OwnerBuyer
		out.Source = Source{Kind: SourceReview, ActivityID: ids.UUID(review.Id)}
		at := review.OccurredAt
		out.EventAt = &at
	case len(later) > 0:
		out.State = StateScheduled
		out.apply(later[0])
	default:
		out.waiting(f, undated)
	}
	return out
}

// byDueDay splits obligations into those that act now, those due
// later and those with no date. An explicit request without a date is due today.
func byDueDay(obligations []obligation, now time.Time, loc *time.Location) (today, later, undated []obligation) {
	endOfToday := dayEnd(now, loc)
	for _, o := range obligations {
		switch {
		case o.due == nil:
			undated = append(undated, o)
		case actsNow(o.due, o.hasTime, o.owner, o.kind, now, loc):
			today = append(today, o)
		default:
			later = append(later, o)
		}
	}
	for _, o := range undated {
		if o.request {
			end := endOfToday.Add(-time.Second)
			o.due, o.hasTime = &end, false
			today = append(today, o)
		}
	}
	undated = slices.DeleteFunc(undated, func(o obligation) bool { return o.request })
	return today, later, undated
}

func (s *Standing) apply(o obligation) {
	s.Owner, s.DueAt, s.DueHasTime, s.EventAt = o.owner, o.due, o.hasTime, o.at
	s.Source = Source{Kind: o.kind, ActivityID: o.id}
	for _, id := range o.folded {
		s.SameRequest = append(s.SameRequest, Source{Kind: o.kind, ActivityID: id})
	}
}

// waiting cites what the deal waits on: the seller's own undated task, or else
// the last exchange, which is the buyer's move to make.
func (s *Standing) waiting(f facts, undated []obligation) {
	if len(undated) > 0 {
		s.Owner = OwnerSeller
		s.Source = Source{Kind: undated[0].kind, ActivityID: undated[0].id}
		return
	}
	if f.lastExchange != nil {
		s.Source = Source{Kind: SourceExchange, ActivityID: ids.UUID(f.lastExchange.Id)}
		at := f.lastExchange.OccurredAt
		s.EventAt = &at
	}
}

// obligationsOf lists what the deal owes or waits on, with the open requests it counts.
func obligationsOf(f facts, x standingExtras) ([]obligation, []ids.UUID) {
	var out []obligation
	reminders := map[ids.UUID]activities.OpenTask{}
	for _, task := range x.tasks {
		if task.SourceSystem == activities.EmailRequestTaskSource && task.SourceActivityID != nil {
			reminders[*task.SourceActivityID] = task
		}
	}
	matched := map[ids.UUID]bool{}
	counted := map[ids.UUID]bool{}
	for _, request := range x.requests {
		at := request.OccurredAt
		o := obligation{kind: SourceRequest, id: ids.UUID(request.Id), owner: OwnerBuyer, at: &at, request: true}
		if task, ok := reminders[o.id]; ok {
			o.due, o.hasTime = taskDue(task, f.loc)
			matched[task.ID] = true
		} else if reminderHeldByAnother(request) {
			// After a cut read the reminder may be ours but too late to read.
			// It still counts toward the total.
			counted[o.id] = x.cut
			continue
		}
		out = append(out, o)
		counted[o.id] = true
	}
	for _, task := range x.tasks {
		if matched[task.ID] {
			continue
		}
		o := obligation{kind: SourceTask, id: task.ID, owner: OwnerSeller}
		o.due, o.hasTime = taskDue(task, f.loc)
		if task.SourceSystem == activities.EmailRequestTaskSource && task.SourceActivityID != nil {
			o.kind, o.id, o.owner = SourceRequest, *task.SourceActivityID, OwnerBuyer
			o.request = true
			counted[o.id] = true
			if source, ok := x.sources[o.id]; ok {
				at := source.At
				o.at = &at
			}
		}
		out = append(out, o)
	}
	if met, ok := followUpOwed(f); ok {
		at := met.SentAt
		due := dayEnd(f.now, f.loc).Add(-time.Second)
		out = append(out, obligation{kind: SourceFollowUp, id: met.ActivityID, due: &due, owner: OwnerSeller, at: &at})
	}
	if meeting, ok := meetingOwed(f); ok {
		out = append(out, meeting)
	}
	requestIDs := make([]ids.UUID, 0, len(counted))
	for id := range counted {
		requestIDs = append(requestIDs, id)
	}
	slices.SortFunc(requestIDs, func(a, b ids.UUID) int { return slices.Compare(a[:], b[:]) })
	return out, requestIDs
}

// meetingOwed is the booked next meeting; a day-precise one is due at its day's end.
func meetingOwed(f facts) (obligation, bool) {
	if f.nextMeeting == nil {
		return obligation{}, false
	}
	start := f.nextMeeting.StartsAt
	hasTime := f.nextMeeting.Precision != activities.PrecisionDay
	if !hasTime {
		start = dayEnd(meetingDay(*f.nextMeeting, f.loc), f.loc).Add(-time.Second)
	}
	return obligation{kind: SourceMeeting, id: f.nextMeeting.ID, due: &start, hasTime: hasTime, owner: OwnerSeller}, true
}

// dayEnd is the first instant after the day t falls on in loc.
func dayEnd(t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	year, month, day := t.In(loc).Date()
	return time.Date(year, month, day+1, 0, 0, 0, 0, loc)
}

func sortObligations(list []obligation) {
	slices.SortStableFunc(list, func(a, b obligation) int {
		if c := compareTime(a.due, b.due); c != 0 {
			return c
		}
		if a.request != b.request {
			return -boolInt(a.request) + boolInt(b.request)
		}
		return compareTime(a.at, b.at)
	})
}

// compareTime orders instants soonest first, with a missing one last.
func compareTime(a, b *time.Time) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	default:
		return a.Compare(*b)
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// distinctReadiness keeps one piece of readiness per message, the newest
// first. Two sentences of one mail are one piece of evidence.
func distinctReadiness(list []signals.Readiness) []signals.Readiness {
	seen := map[ids.UUID]bool{}
	var out []signals.Readiness
	for _, row := range list {
		if !seen[row.ActivityID] {
			seen[row.ActivityID] = true
			out = append(out, row)
		}
	}
	slices.SortStableFunc(out, func(a, b signals.Readiness) int { return b.At.Compare(a.At) })
	return out
}

// readinessMaxAge is how old a piece of readiness may be and still count
// toward a suggestion. Older words no longer say what the buyer wants now.
const readinessMaxAge = 30 * 24 * time.Hour

// freshReadiness keeps the pieces no older than readinessMaxAge.
func freshReadiness(f facts, pieces []signals.Readiness) []signals.Readiness {
	var out []signals.Readiness
	for _, piece := range pieces {
		if !piece.At.Before(f.now.Add(-readinessMaxAge)) {
			out = append(out, piece)
		}
	}
	return out
}

// readinessStale reports that the seller has been in touch since the newest
// readiness was found. The suggestion has then been taken up.
func readinessStale(f facts, pieces []signals.Readiness) bool {
	last := f.lastExchange
	if last == nil || len(pieces) == 0 {
		return false
	}
	ours, known := activities.WroteItOurSide(*last)
	return known && ours && deadline.Passed(&pieces[0].At, last.OccurredAt)
}

// reviewRequest is the newest request the reader should look at, when no
// request is open. It stands for something new and unseen without a request.
func reviewRequest(f facts, openRequests int) *crmcontracts.Activity {
	if openRequests > 0 {
		return nil
	}
	for i := range f.requests {
		if !withheld(f.requests[i]) {
			return &f.requests[i]
		}
	}
	return nil
}

// nextWorkingMoment is the first time on the quarter hour, at or after now,
// that falls inside the seller's working hours.
func nextWorkingMoment(now time.Time, hours sellerHours) time.Time {
	loc := cmp.Or(hours.Loc, time.UTC)
	end := cmp.Or(hours.EndMinute, 17*60)
	start := hours.StartMinute
	at := now.In(loc).Truncate(suggestionStep)
	if deadline.Passed(&at, now) {
		at = at.Add(suggestionStep)
	}
	for range 14 {
		minute := at.Hour()*60 + at.Minute()
		works := workweek.Works(hours.Days, at)
		switch {
		case works && minute >= start && minute < end:
			return at
		case works && minute < start:
			return time.Date(at.Year(), at.Month(), at.Day(), 0, start, 0, 0, loc)
		}
		at = time.Date(at.Year(), at.Month(), at.Day()+1, 0, start, 0, 0, loc)
	}
	return at
}

// rank orders the states: lower comes first on Home.
func (s Standing) rank() int {
	switch s.State {
	case StateActNow:
		return 0
	case StateSuggested:
		return 1
	case StateReview:
		return 2
	case StateScheduled:
		return 3
	default:
		return 4
	}
}

// Compare orders standings as Home lists them. Act now goes by due time, the
// soonest first. Suggested and Review go by the time of their event, the
// newest first. Scheduled and Waiting go by their next date. The amount of a
// deal never enters. Ties are left to the caller's softer signals.
func Compare(a, b Standing) int {
	if c := cmp.Compare(a.rank(), b.rank()); c != 0 {
		return c
	}
	switch a.State {
	case StateSuggested, StateReview:
		if c := -compareTime(a.EventAt, b.EventAt); c != 0 && a.EventAt != nil && b.EventAt != nil {
			return c
		}
	default:
		if c := compareTime(a.DueAt, b.DueAt); c != 0 {
			return c
		}
	}
	return 0
}

// focus names the obligation a standing cites. The move engine then acts on
// that one, not on the one its own rungs would reach first.
type focus struct {
	Kind SourceKind
	ID   ids.UUID
}

// focusedFacts hands the move engine the cited obligation. It returns the facts
// unchanged when the standing cites none, or when the record is not at hand.
func focusedFacts(f facts, x standingExtras, s Standing) facts {
	if s.State != StateActNow && s.State != StateScheduled {
		return f
	}
	cited := focus{Kind: s.Source.Kind, ID: s.Source.ActivityID}
	found := false
	switch cited.Kind {
	case SourceMeeting:
		found = f.nextMeeting != nil && f.nextMeeting.ID == cited.ID
	case SourceFollowUp:
		met, ok := followUpOwed(f)
		found = ok && met.ActivityID == cited.ID
	case SourceTask:
		for _, task := range x.tasks {
			if task.ID == cited.ID && task.SourceSystem != activities.EmailRequestTaskSource {
				f.openTasks, found = []activities.OpenTask{task}, true
			}
		}
	case SourceRequest:
		for _, request := range x.requests {
			if ids.UUID(request.Id) == cited.ID {
				f.currentRequests, f.requests, found = []crmcontracts.Activity{request}, []crmcontracts.Activity{request}, true
			}
		}
	}
	if found {
		f.focus = &cited
	}
	return f
}
