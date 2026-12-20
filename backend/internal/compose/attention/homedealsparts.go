// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The parts of GET /home/deals that sort and count. They cover other work,
// today's meetings, what each section says about itself and the counts. All of
// them read the same rows.

import (
	"errors"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// homeParts is what only a Home read sets on its copy of the service.
type homeParts struct {
	// homeShape answers only what Home draws (cut).
	homeShape bool
	// homeAllRows answers every ranked row, with no page and no cursor, for the
	// read that sorts the day into Home's sections.
	homeAllRows bool
	// homeSystemRows keeps the System health rows no reader owns, for Home's System tab.
	homeSystemRows bool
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
func ownedByDealRow(item crmcontracts.WorklistItem, owned map[ids.UUID]bool) bool {
	return item.Category != categoryDecisions &&
		item.Subject != nil && item.Subject.Type == subjectDeal && owned[ids.UUID(item.Subject.Id)]
}

// dealOnly are the sources whose row is the deal itself. When the deal is not in
// Deals, the reader has no part in it, so the row is not theirs to carry.
func dealOnly(source crmcontracts.WorklistItemSource) bool {
	switch source {
	case crmcontracts.WorklistItemSourceDealAtRisk, crmcontracts.WorklistItemSourceRelationshipDecay,
		crmcontracts.WorklistItemSourceBriefItem, crmcontracts.WorklistItemSourceDealSuggestion:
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
	queue []crmcontracts.WorklistItem, owned map[ids.UUID]bool, represented map[string]bool,
) (other, meetings, system []crmcontracts.WorklistItem) {
	for _, item := range queue {
		if isSystemRow(item) {
			system = append(system, item)
			continue
		}
		if item.Source == crmcontracts.WorklistItemSourceMeeting {
			meetings = append(meetings, item)
			continue
		}
		// Home needs the live task's urgency and controls even when the
		// review describes its parent. The drawer groups exact task IDs.
		if item.Source == sourceTask && item.Urgent != nil && *item.Urgent {
			if item.Subject != nil && item.Subject.Type == subjectLead && represented[item.Id] {
				continue
			}
			other = append(other, item)
			continue
		}
		if item.Source == sourceTask && item.Subject != nil && item.Subject.Type == subjectDeal {
			if !represented[item.Id] {
				other = append(other, item)
			}
			continue
		}
		if ownedByDealRow(item, owned) {
			continue
		}
		if item.Subject != nil && item.Subject.Type == subjectLead {
			continue
		}
		if dealOnly(item.Source) {
			continue
		}
		other = append(other, item)
	}
	return other, meetings, system
}

// DueOnHomeDay says other work is due by the end of the reader's day. A decision
// and work with no date are owed now; a decision's date is when it expires.
// frontend/src/lib/homerows.ts dueToday mirrors this.
func DueOnHomeDay(item crmcontracts.WorklistItem, asOf time.Time, loc *time.Location) bool {
	if item.DueAt == nil || item.Category == categoryDecisions {
		return true
	}
	return !deadline.DayPassed(asOf, *item.DueAt, loc)
}

// hasLaterWork says the day holds work dated after today, which is why an empty
// Other work section can say "work outside today".
func hasLaterWork(queue []crmcontracts.WorklistItem, asOf time.Time, loc *time.Location) bool {
	for _, item := range queue {
		if !DueOnHomeDay(item, asOf, loc) {
			return true
		}
	}
	return false
}

// homeCounts names every count once, from the rows of the answer.
func homeCounts(
	rows []crmcontracts.HomeDealRow, other []crmcontracts.WorklistItem, systemIssues, leads int, asOf time.Time, loc *time.Location,
) crmcontracts.HomeDealsCounts {
	c := crmcontracts.HomeDealsCounts{OpenDeals: len(rows), SystemIssues: systemIssues, LeadsNeedYou: leads}
	needs, suggested := 0, 0
	counted := map[string]bool{}
	for _, row := range rows {
		switch row.State {
		case crmcontracts.HomeDealRowStateActNow:
			c.ByState.ActNow++
		case crmcontracts.HomeDealRowStateSuggested:
			c.ByState.Suggested++
		case crmcontracts.HomeDealRowStateReview:
			c.ByState.Review++
		case crmcontracts.HomeDealRowStateScheduled:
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
			if row.State == crmcontracts.HomeDealRowStateSuggested && row.PrivateCheck == nil {
				suggested++
			} else {
				needs++
			}
		}
	}
	for _, item := range other {
		if (item.Source != sourceTask || !counted[item.Id]) && DueOnHomeDay(item, asOf, loc) {
			c.OtherThings++
		}
	}
	c.DealsNeedYou, c.Suggested = needs, suggested
	c.WorkThrough = needs + suggested + c.OtherThings + leads
	return c
}

// unavailableNames lists the sources a read could not include.
func unavailableNames(day crmcontracts.Worklist) []string {
	var names []string
	for _, missing := range day.SourcesUnavailable {
		names = append(names, missing.Source)
	}
	return names
}

// sectionOf states how one section came out. A failed read says so and never
// reads as an empty section. Sources that failed beside a whole answer make it
// partial. An empty section says why.
func sectionOf(rows int, err error, failed []string, laterWork bool) crmcontracts.HomeSectionState {
	state := crmcontracts.HomeSectionState{State: crmcontracts.HomeSectionStateStateLoaded}
	if err != nil {
		state.State = crmcontracts.HomeSectionStateStateFailed
	} else if len(failed) > 0 {
		state.State = crmcontracts.HomeSectionStateStatePartial
	}
	if len(failed) > 0 {
		state.FailedSources = &failed
	}
	if rows > 0 {
		return state
	}
	reason := crmcontracts.HomeSectionStateEmptyReasonNothingDue
	switch {
	case err != nil || len(failed) > 0:
		reason = crmcontracts.HomeSectionStateEmptyReasonSourceUnreadable
	case laterWork:
		reason = crmcontracts.HomeSectionStateEmptyReasonWorkOutsideToday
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
