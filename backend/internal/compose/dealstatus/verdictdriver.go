// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// The floor's call on an open deal and the one fact it rests on. A deal reads
// live only when a next step is agreed and no risk the deal page prints is
// open. That is the prompt's own meaning of live, read off the records.

import (
	"cmp"
	"fmt"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/activitywhen"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/elapsed"
	"github.com/margince/margince/backend/internal/shared/kernel/nextstep"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// The floor uses two of the model's words only. It cannot name a blocker, and
// silence alone is not evidence that the buyer has gone cold.
const (
	standingLive     = "live"
	standingDrifting = "drifting"
)

// call is one reading of the records: the fact and the sentence that says it.
// A nil driver is a coverage finding this build has no code for.
type call struct {
	driver  *crmcontracts.DealVerdictDriver
	because sentence
}

type riskRead func(facts) (call, bool)

// urgentRisks outrank a missing next step; standingRisks follow it. The order
// is the contract's (DealVerdictDriverKind), so the first open one is the driver.
var (
	urgentRisks = []riskRead{
		replyOwed, overdueTasks, noActivity, stalled,
		coverageOf(crmcontracts.DealVerdictDriverKindChampionLeft), closePassed,
	}
	standingRisks = []riskRead{
		coverageOf(crmcontracts.DealVerdictDriverKindCoverageGap),
		coverageOf(crmcontracts.DealVerdictDriverKindSingleThreadedTheirs),
		coverageOf(crmcontracts.DealVerdictDriverKindStakeholderLeft),
		coverageOf(crmcontracts.DealVerdictDriverKindGoingCold),
		coverageOf(crmcontracts.DealVerdictDriverKindSingleThreadedOurs),
		unknownCoverage, healthAtRisk,
	}
	// youngRisks are the standing risks a new deal can show: events, not
	// silence. A stakeholder leaving is news on day one. Engagement, a champion
	// and the health score all need exchanges a new deal has had no time for.
	youngRisks = []riskRead{
		coverageOf(crmcontracts.DealVerdictDriverKindStakeholderLeft),
		coverageOf(crmcontracts.DealVerdictDriverKindSingleThreadedOurs),
		unknownCoverage,
	}
)

// floorVerdict makes the call on an open deal, so a card no model wrote still
// says how the deal stands and why.
func floorVerdict(f facts) *crmcontracts.DealStatusCardVerdict {
	if f.health == nil || f.deal.Status != crmcontracts.DealStatusOpen {
		return nil
	}
	if risk, open := firstOpen(f, urgentRisks); open {
		return verdict(standingDrifting, risk)
	}
	step, agreed := agreedStep(f)
	if young(f) {
		// Too new to have missed anything: a deal opened today has had no time
		// for an exchange, an agreed step or a second contact. The page then
		// says it is not assessed yet instead of calling it slipping. A risk
		// that is an event, like a stakeholder leaving, still shows.
		if risk, open := firstOpen(f, youngRisks); open {
			return verdict(standingDrifting, risk)
		}
		if agreed {
			return verdict(standingLive, step)
		}
		return nil
	}
	if !agreed {
		return verdict(standingDrifting, nothingAgreed(f))
	}
	if risk, open := firstOpen(f, standingRisks); open {
		return verdict(standingDrifting, risk)
	}
	return verdict(standingLive, step)
}

func firstOpen(f facts, reads []riskRead) (call, bool) {
	for _, read := range reads {
		if c, open := read(f); open {
			return c, true
		}
	}
	return call{}, false
}

func verdict(standing string, c call) *crmcontracts.DealStatusCardVerdict {
	return &crmcontracts.DealStatusCardVerdict{
		Standing: standing,
		Because:  crmcontracts.DealStatusCardSection{Sentences: []sentence{c.because}},
		Driver:   c.driver,
	}
}

func driverOf(kind crmcontracts.DealVerdictDriverKind, days, count *int) *crmcontracts.DealVerdictDriver {
	return &crmcontracts.DealVerdictDriver{Kind: kind, Days: days, Count: count}
}

// writtenVerdict keeps the model's call, except a live one over an open risk.
// The page prints that risk beside the word, so the records' call stands. A
// call that agrees with the records takes their driver. On a young deal only the
// records may say drifting: the model sees the silence, not that it is too early.
func writtenVerdict(f facts, floor, written *crmcontracts.DealStatusCardVerdict) *crmcontracts.DealStatusCardVerdict {
	if written != nil && written.Standing == standingDrifting && young(f) &&
		(floor == nil || floor.Standing == standingLive) {
		return floor
	}
	if floor == nil || written == nil {
		return written
	}
	risky := floor.Standing != standingLive
	if risky && written.Standing == standingLive {
		return floor
	}
	if risky || written.Standing == standingLive {
		written.Driver = floor.Driver
	}
	return written
}

// verdictKey is the floor's call as the card cache keys it: a coverage finding
// can open or close while every prompt input stands still.
func verdictKey(f facts) string {
	v := floorVerdict(f)
	if v == nil {
		return ""
	}
	key := v.Standing
	if d := v.Driver; d != nil {
		key += ":" + string(d.Kind)
		if d.Days != nil {
			key += fmt.Sprintf(":d%d", *d.Days)
		}
		if d.Count != nil {
			key += fmt.Sprintf(":n%d", *d.Count)
		}
	}
	return key + ":" + v.Because.Sentences[0].Text
}

// agreedStep is what keeps a deal moving: a booked meeting, else an open task.
// kernel/nextstep decides whether either exists, as it does for the move.
func agreedStep(f facts) (call, bool) {
	if nextstep.Missing(nextstep.Facts{DealOpen: true, MeetingBooked: f.nextMeeting != nil, OpenHumanTasks: len(f.openTasks)}) {
		return call{}, false
	}
	said := statusCopyFor(f.lang)
	if m := f.nextMeeting; m != nil {
		days := max(daysToMeeting(*m, f.now, f.loc), 0)
		subject := cmp.Or(m.Subject, said.Say(statusWords.Meeting))
		cites := crmcontracts.CompanyBriefEvidence{
			EntityType: crmcontracts.CompanyBriefEvidenceEntityTypeActivity, EntityId: openapi_types.UUID(m.ID), Name: &subject,
		}
		return call{
			driver: driverOf(crmcontracts.DealVerdictDriverKindMeetingBooked, &days, nil),
			because: sentence{
				Text:     fmt.Sprintf(said.Say(statusWords.MeetingAgreed), said.until(days)),
				Evidence: []crmcontracts.CompanyBriefEvidence{cites},
			},
		}, true
	}
	task := f.openTasks[0]
	task.Subject = task.TitleIn(f.lang)
	return call{
		driver:  driverOf(crmcontracts.DealVerdictDriverKindNextStepOpen, nil, nil),
		because: said.cited(fmt.Sprintf(said.Say(statusWords.TaskAgreed), task.Subject), taskAsActivity(task)),
	}, true
}

// nothingAgreed counts from the last recorded exchange, which is how long the
// deal has gone without anything agreed that the records can see.
func nothingAgreed(f facts) call {
	said := statusCopyFor(f.lang)
	last, ok := lastContact(f)
	if !ok {
		return call{
			driver:  driverOf(crmcontracts.DealVerdictDriverKindNoNextStep, nil, nil),
			because: plain(said.Say(statusWords.NoStepNoContact)),
		}
	}
	at := activitywhen.MomentOf(last)
	days := max(occurredday.DaysSince(at, f.now, f.loc), 0)
	text := fmt.Sprintf(said.Say(statusWords.NoStepAgreed), said.since(f.now, at, f.loc))
	if review, found := openReview(f); found && review.DueAt != nil {
		due := said.untilOrSince(elapsed.Days(f.now, *review.DueAt, f.loc))
		text = fmt.Sprintf(said.Say(statusWords.NoStepReview), due, said.since(f.now, at, f.loc))
	}
	return call{
		driver:  driverOf(crmcontracts.DealVerdictDriverKindNoNextStep, &days, nil),
		because: said.cited(text, last),
	}
}

func replyOwed(f facts) (call, bool) {
	inbound, ok := unansweredInbound(f)
	if !ok {
		return call{}, false
	}
	said := statusCopyFor(f.lang)
	at := activitywhen.MomentOf(inbound)
	days := max(occurredday.DaysSince(at, f.now, f.loc), 0)
	received := said.since(f.now, at, f.loc)
	// An untitled message has no words to quote; its kind in quotes reads as a subject.
	text := fmt.Sprintf(said.Say(statusWords.ReplyOwedUnnamed), received)
	if inbound.Subject != nil && *inbound.Subject != "" {
		text = fmt.Sprintf(said.Say(statusWords.ReplyOwed), *inbound.Subject, received)
	}
	return call{
		driver:  driverOf(crmcontracts.DealVerdictDriverKindReplyOwed, &days, nil),
		because: said.cited(text, inbound),
	}, true
}

// overdueTasks counts the tasks the card read; a deal past the task window
// counts at least that many.
func overdueTasks(f facts) (call, bool) {
	var late []activities.OpenTask
	for _, t := range f.openTasks {
		if t.Overdue {
			late = append(late, t)
		}
	}
	if len(late) == 0 {
		return call{}, false
	}
	said := statusCopyFor(f.lang)
	text := fmt.Sprintf(said.Say(statusWords.OverdueMany), len(late))
	if len(late) == 1 {
		text = fmt.Sprintf(said.Say(statusWords.OverdueOne), late[0].Subject)
	}
	count := len(late)
	return call{
		driver:  driverOf(crmcontracts.DealVerdictDriverKindOverdueTask, nil, &count),
		because: said.cited(text, taskAsActivity(late[0])),
	}, true
}

// youngDealDays is how long a new deal goes before a missing exchange, next
// step or second contact counts against it. Reps open a deal on the day they
// hear of it, so a call of drifting in its first days is a call on nothing and
// teaches them to read past the word.
const youngDealDays = 3

// young says the deal was opened in the last youngDealDays calendar days. A
// deal without a creation time reads as old, so nothing is spared by mistake.
func young(f facts) bool {
	if f.deal.CreatedAt.IsZero() {
		return false
	}
	return elapsed.Days(f.deal.CreatedAt, f.now, f.loc) < youngDealDays
}

func noActivity(f facts) (call, bool) {
	if f.health.Evidence.LastActivityAt != nil || young(f) {
		return call{}, false
	}
	return call{
		driver:  driverOf(crmcontracts.DealVerdictDriverKindNoActivity, nil, nil),
		because: plain(recencyReason(f)),
	}, true
}

func stalled(f facts) (call, bool) {
	ev := f.health.Evidence
	if !ev.Stalled || ev.LastActivityAt == nil {
		return call{}, false
	}
	days := max(occurredday.DaysSince(occurredday.Moment{At: *ev.LastActivityAt, DateOnly: ev.LastActivityDateOnly}, f.now, f.loc), 0)
	return call{
		driver:  driverOf(crmcontracts.DealVerdictDriverKindStalled, &days, nil),
		because: plain(recencyReason(f)),
	}, true
}

// recencyReason is the health formula's own sentence about the last activity,
// so the card and the health reading say it in the same words.
func recencyReason(f facts) string {
	return deals.HealthReasons(*f.health, f.now, f.loc, f.lang)[0].Reason
}

// closePassed reads the expected close date as the date it names.
func closePassed(f facts) (call, bool) {
	expected := f.deal.ExpectedCloseDate
	if expected == nil {
		return call{}, false
	}
	days := occurredday.DaysSince(occurredday.Moment{At: expected.Time, DateOnly: true}, f.now, f.loc)
	if days < 1 {
		return call{}, false
	}
	said := statusCopyFor(f.lang)
	return call{
		driver:  driverOf(crmcontracts.DealVerdictDriverKindClosePassed, &days, nil),
		because: plain(fmt.Sprintf(said.Say(statusWords.ClosePassed), said.spell(days))),
	}, true
}

// coverageOf reads one coverage finding. Its sentence is the one the deal
// page's Risk row prints under the same kind.
func coverageOf(kind crmcontracts.DealVerdictDriverKind) riskRead {
	return func(f facts) (call, bool) {
		for _, r := range f.coverageRisks {
			if r.Kind != string(kind) {
				continue
			}
			var days *int
			if kind == crmcontracts.DealVerdictDriverKindGoingCold {
				days = &r.DaysSinceTouch
			}
			return call{driver: driverOf(kind, days, nil), because: plain(r.Summary)}, true
		}
		return call{}, false
	}
}

// unknownCoverage keeps a finding the contract has no code for from reading as
// live. It drives the call by its sentence alone.
func unknownCoverage(f facts) (call, bool) {
	for _, r := range f.coverageRisks {
		if !crmcontracts.DealVerdictDriverKind(r.Kind).Valid() {
			return call{because: plain(r.Summary)}, true
		}
	}
	return call{}, false
}

func healthAtRisk(f facts) (call, bool) {
	if !f.health.AtRisk {
		return call{}, false
	}
	return call{
		driver:  driverOf(crmcontracts.DealVerdictDriverKindHealth, nil, nil),
		because: plain(weakestReason(deals.HealthReasons(*f.health, f.now, f.loc, f.lang)).Reason),
	}, true
}
