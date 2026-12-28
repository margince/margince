// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The parts of GET /home/deals that sort and count. They cover other work,
// today's meetings, what each section says about itself and the counts. All of
// them read the same rows.

import (
	"errors"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// homeParts is what only a Home read sets on its copy of the service.
type homeParts struct {
	// Neither Home read walks the backlog or asks for counts beyond the page.
	homeShape bool
	// homeAllRows answers every ranked row, with no page and no cursor, for the
	// read that sorts the day into Home's sections.
	homeAllRows bool
	// homeDeals reads the deal rows of GET /home/deals. Nil answers that section as failed.
	homeDeals HomeDealSource
	// homeLeads reads the lead rows of GET /home/deals. Nil answers that section as failed.
	homeLeads HomeLeadSource
	// homeChanges reads the deal changes of GET /home/done. Nil is an unbound read.
	homeChanges PendingChanges
	// workspaceHealth reads the System issues of colleagues for a reader with job_health read.
	workspaceHealth WorkspaceHealth
	// ownMessaging names the account behind each of the reader's own chat seat issues.
	ownMessaging OwnMessagingHealth
}

// homeComesDueWithin is how soon a deadline must fall for Home to draw its row.
const homeComesDueWithin = 5 * time.Minute

var errHomeDealsUnbound = errors.New("attention: the deal source of Home is not bound")

func nonNil[T any](rows []T) []T {
	if rows == nil {
		return []T{}
	}
	return rows
}

// ownedByDealRow says a ranked row is about an open deal with a Deals row.
// It shows inside that row and nowhere else. A deal row has no place for a
// decision, so a decision about the deal stays in Other work.
func ownedByDealRow(item briefapi.WorklistItem, owned map[ids.UUID]bool) bool {
	return item.Category != categoryDecisions &&
		item.Subject != nil && item.Subject.Type == subjectDeal && owned[ids.UUID(item.Subject.Id)]
}

// dealOnly are the sources whose row is the deal itself. When the deal is not in
// Deals, the reader has no part in it, so the row is not theirs to carry.
func dealOnly(source briefapi.WorklistItemSource) bool {
	switch source {
	case briefapi.WorklistItemSourceDealAtRisk, briefapi.WorklistItemSourceRelationshipDecay,
		briefapi.WorklistItemSourceBriefItem, briefapi.WorklistItemSourceDealSuggestion:
		return true
	}
	return false
}

// sortHomeDay splits the ranked day into Home's three places, in rank order.
// Other work keeps distinct tasks even when they share a deal. Meetings
// holds the day's meetings. System health rows are handed back apart; they are
// no row on Home (homesystem.go). Meetings that owe an outcome sit inside their
// deal row or in Other work.
func sortHomeDay(
	queue []briefapi.WorklistItem, owned map[ids.UUID]bool, represented map[string]bool,
) (other, meetings, system []briefapi.WorklistItem) {
	for _, item := range queue {
		switch {
		case isSystemRow(item):
			system = append(system, item)
		case item.Source == briefapi.WorklistItemSourceMeeting:
			meetings = append(meetings, item)
		case separateWork(item, owned, represented):
			other = append(other, item)
		}
	}
	return other, meetings, system
}

// The drawer groups exact task IDs. Keep personal controls even when a
// deal already represents the same task.
func separateWork(item briefapi.WorklistItem, owned map[ids.UUID]bool, represented map[string]bool) bool {
	if pinnedWork(item) && workObligation(item) != "" || waitingBuyer(item) {
		return true
	}
	lead := item.Subject != nil && item.Subject.Type == subjectLead
	if item.Source == sourceTask {
		if hasReason(item, "promised") || urgentTask(item) {
			return !lead || !represented[item.Id]
		}
		if item.Subject != nil && item.Subject.Type == subjectDeal {
			return !represented[item.Id]
		}
	}
	return !lead && !ownedByDealRow(item, owned) && !dealOnly(item.Source)
}

// DueOnHomeDay says other work is due by the end of the reader's day. A decision
// and work with no date are owed now; a decision's date is when it expires.
// frontend/src/lib/homerows.ts dueToday mirrors this.
func DueOnHomeDay(item briefapi.WorklistItem, asOf time.Time, loc *time.Location) bool {
	if item.DueAt == nil || item.Category == categoryDecisions {
		return true
	}
	return !deadline.DayPassed(asOf, *item.DueAt, loc)
}

// hasLaterWork says the day holds work dated after today, which is why an empty
// Other work section can say "work outside today".
func hasLaterWork(queue []briefapi.WorklistItem, asOf time.Time, loc *time.Location) bool {
	for _, item := range queue {
		if !DueOnHomeDay(item, asOf, loc) {
			return true
		}
	}
	return false
}

// homeCounts names every count once, from the rows of the answer.
func homeCounts(
	rows []commonapi.HomeDealRow, other []briefapi.WorklistItem, systemIssues int, leads []briefapi.HomeLeadRow, asOf time.Time, loc *time.Location,
) briefapi.HomeDealsCounts {
	c := briefapi.HomeDealsCounts{OpenDeals: len(rows), SystemIssues: systemIssues, LeadsNeedYou: len(leads)}
	needs, suggested := 0, 0
	counted := map[string]bool{}
	for _, row := range rows {
		switch row.State {
		case commonapi.HomeDealRowStateActNow:
			c.ByState.ActNow++
		case commonapi.HomeDealRowStateSuggested:
			c.ByState.Suggested++
		case commonapi.HomeDealRowStateReview:
			c.ByState.Review++
		case commonapi.HomeDealRowStateScheduled:
			c.ByState.Scheduled++
		default:
			c.ByState.Waiting++
		}
		if row.NewSinceBrief {
			c.NewSinceBrief++
		}
		if needsReaderNow(row) {
			if row.Action != nil && row.Action.TaskId != nil {
				counted[row.Action.TaskId.String()] = true
			}
			if row.State == commonapi.HomeDealRowStateSuggested && row.PrivateCheck == nil {
				suggested++
			} else {
				needs++
			}
		}
	}
	replies := leadReplies(leads)
	for _, item := range other {
		if item.Source == sourceWaiting && replies[item.Id] != "" {
			continue
		}
		if (item.Source != sourceTask || !counted[item.Id]) && DueOnHomeDay(item, asOf, loc) {
			c.OtherThings++
		}
	}
	c.DealsNeedYou, c.Suggested = needs, suggested
	c.WorkThrough = needs + suggested + c.OtherThings + len(leads)
	return c
}

// unavailableNames lists the sources a read could not include.
func unavailableNames(day briefapi.Worklist) []string {
	var names []string
	for _, missing := range day.SourcesUnavailable {
		names = append(names, missing.Source)
	}
	return names
}

// sectionOf states how one section came out. A failed read says so and never
// reads as an empty section. Sources that failed beside a whole answer make it
// partial. An empty section says why.
func sectionOf(rows int, err error, failed []string, laterWork bool) briefapi.HomeSectionState {
	state := briefapi.HomeSectionState{State: briefapi.HomeSectionStateStateLoaded}
	if err != nil {
		state.State = briefapi.HomeSectionStateStateFailed
	} else if len(failed) > 0 {
		state.State = briefapi.HomeSectionStateStatePartial
	}
	if len(failed) > 0 {
		state.FailedSources = &failed
	}
	if rows > 0 {
		return state
	}
	reason := briefapi.HomeSectionStateEmptyReasonNothingDue
	switch {
	case err != nil || len(failed) > 0:
		reason = briefapi.HomeSectionStateEmptyReasonSourceUnreadable
	case laterWork:
		reason = briefapi.HomeSectionStateEmptyReasonWorkOutsideToday
	}
	state.EmptyReason = &reason
	return state
}

// homeCut is the rows a Home read answers: all of them, or what Home draws.
func (s *Service) homeCut(rows []ranked, asOf time.Time) []ranked {
	if s.homeAllRows {
		return rows
	}
	var drawn []ranked
	for _, row := range rows {
		due := row.item.DueAt
		comesDue := !deadline.Passed(due, asOf) && deadline.Passed(due, asOf.Add(homeComesDueWithin))
		if row.item.Source == sourceMeeting || comesDue {
			drawn = append(drawn, row)
		}
	}
	return drawn
}

// Use only the task text the reader's Worklist already returned. A second
// task on the same account can have a different owner and deadline.
func homeTaskInstructions(queue []briefapi.WorklistItem, deals []commonapi.HomeDealRow) map[string]*string {
	instructions := make(map[string]*string)
	for _, item := range queue {
		if item.Source == sourceTask && item.Batch == nil && item.Why != nil && item.Why.Text != "" && item.Id != "" {
			instructions[item.Id] = &item.Why.Text
		}
	}
	for i := range deals {
		row := &deals[i]
		if row.Source.TaskTitle != nil && row.Action != nil && row.Action.TaskId != nil && row.Source.Ref != nil && row.Source.Ref.Id == *row.Action.TaskId {
			row.Source.TaskInstructions = instructions[row.Action.TaskId.String()]
		}
	}
	return instructions
}
