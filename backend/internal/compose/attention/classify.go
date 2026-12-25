// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// What each item IS, in the queue's own terms: which band it belongs to, why it
// is there, and what happens if the reader does nothing.
//
// This is the editorial layer the lane feed does not have. A lane says "this
// came from the bounce reader"; a queue has to say "a customer never received
// your quote, and nobody else is going to notice".
//
// The consequence is derived per ITEM rather than per source, because one source
// has several honest answers: a deal past its close date SLIPS, while one merely
// idle DRIFTS, and a reader who is told the wrong one stops believing the
// right ones.

import (
	"slices"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// classifyDay turns the assembled lanes into ranked candidates.
//
// Order of appearance does not matter — rankAll decides the order — so the lanes
// are walked in whatever order reads clearest here.
func classifyDay(day briefapi.Attention, asOf time.Time, money dayMoney) []ranked {
	rows := make([]ranked, 0, 64)
	bar := materialBarOf(day, money)
	rows = appendLane(rows, briefapi.WorklistItemSourceMeeting, day.Meetings, asOf, classifyMeeting)
	admitted := admittedBriefItems(day, asOf)
	rows = appendLane(rows, briefapi.WorklistItemSourceBriefItem, &admitted, asOf, func(item briefapi.AttentionItem, at time.Time) ranked {
		return classifyBriefItem(item, at, money)
	})
	rows = appendLane(rows, briefapi.WorklistItemSourceConversationClaim, day.Commitments, asOf, classifyCommitment)
	rows = appendLane(rows, briefapi.WorklistItemSourceFailedApproval, day.DidNotRun, asOf, classifyFailedApproval)
	rows = appendLane(rows, briefapi.WorklistItemSourceDsr, day.Dsr, asOf, classifyLegalDeadline)
	rows = appendLane(rows, briefapi.WorklistItemSourceNoticeCase, day.NoticeCases, asOf, classifyLegalDeadline)
	rows = appendLane(rows, briefapi.WorklistItemSourceDealAtRisk, day.AtRisk, asOf, riskClassifier(bar, money))
	rows = appendLane(rows, briefapi.WorklistItemSourceTask, &day.Planned, asOf, classifyTask)
	rows = appendLane(rows, briefapi.WorklistItemSourceBounce, day.Bounces, asOf, classifyBounce)
	rows = appendLane(rows, briefapi.WorklistItemSourceUndelivered, day.Undelivered, asOf, classifyUndelivered)
	rows = appendLane(rows, briefapi.WorklistItemSourceApproval, &day.NeedsYou, asOf, classifyDecision)
	rows = appendLane(rows, briefapi.WorklistItemSourceCaptureHealth, day.CaptureHealth, asOf, classifySystem)
	rows = appendLane(rows, briefapi.WorklistItemSourceBookingHealth, day.BookingHealth, asOf, classifySystem)
	rows = appendLane(rows, briefapi.WorklistItemSourceRecipientSuggestion, day.RecipientSuggestions, asOf, classifyRecipientSuggestion)
	rows = appendLane(rows, briefapi.WorklistItemSourceDomainQuestion, day.DomainQuestions, asOf, classifyDomainQuestion)
	rows = appendLane(rows, briefapi.WorklistItemSourceAiWorkHealth, day.AiWorkHealth, asOf, classifySystem)
	rows = appendLane(rows, briefapi.WorklistItemSourceAutomationRun, day.AutomationHealth, asOf, classifySystem)
	rows = appendLane(rows, briefapi.WorklistItemSourceNotice, day.Notices, asOf, classifySystem)
	rows = appendLane(rows, briefapi.WorklistItemSourceIntroductionRequest, day.Introductions, asOf, classifyIntroduction)
	return rows
}

// appendLane classifies one lane, skipping a lane the feed did not serve. Each
// row remembers the lane it came from, so admission can name that lane when a
// row of it is refused.
func appendLane(
	rows []ranked,
	from briefapi.WorklistItemSource,
	lane *[]briefapi.AttentionItem,
	asOf time.Time,
	classify func(briefapi.AttentionItem, time.Time) ranked,
) []ranked {
	if lane == nil {
		return rows
	}
	for _, item := range *lane {
		row := classify(item, asOf)
		row.lane = from
		// Read by no classifier, so carried here once for every lane.
		if item.SubjectMovedAt != nil {
			row.subjectMovedAt = *item.SubjectMovedAt
		}
		rows = append(rows, row)
	}
	return rows
}

// base carries across every fact the two feeds share, so a field the lane feed
// already resolved — a title, a subject, an overdue flag — is never re-derived
// here and never allowed to disagree with the card the same item draws there.
func base(
	item briefapi.AttentionItem,
	level int,
	category briefapi.WorklistItemCategory,
	consequence briefapi.WorklistItemConsequence,
) briefapi.WorklistItem {
	return briefapi.WorklistItem{
		Id:                      item.Id,
		Source:                  briefapi.WorklistItemSource(item.Source),
		Category:                category,
		Level:                   level,
		Consequence:             consequence,
		Kind:                    item.Kind,
		Title:                   item.Title,
		SystemDisplay:           item.SystemDisplay,
		WebsiteInquiry:          item.WebsiteInquiry,
		BusinessReply:           item.BusinessReply,
		SummaryParts:            item.SummaryParts,
		Detail:                  item.Detail,
		Why:                     item.Why,
		NoticeOrigin:            item.NoticeOrigin,
		PromiseRecipients:       item.PromiseRecipients,
		MayBeDone:               item.MayBeDone,
		RequestCheck:            item.RequestCheck,
		DomainReasonCode:        item.DomainReasonCode,
		DomainNote:              item.DomainNote,
		RunReasonCode:           item.RunReasonCode,
		EffectFailureCode:       item.EffectFailureCode,
		DomainContext:           item.DomainContext,
		ConversationSuggestions: item.ConversationSuggestions,
		CauseRef:                item.CauseRef,
		// The identity AND the words for it. The identity groups the row; the
		// label is what the group says. Forwarding only the first is how the
		// client came to interpolate an identity into a sentence.
		CauseLabel:   item.CauseLabel,
		AiTask:       item.AiTask,
		Connection:   item.Connection,
		Subject:      item.Subject,
		SourceRecord: item.SourceRecord,
		// Carried so the worklist's duty dialog shows what the deadline rests on.
		Acquisition: item.Acquisition,
		// The row the card's own verbs write to, forwarded like every other fact
		// the lane already resolved. A worklist row that offers `complete` and
		// then cannot pin the write is the last-write-wins this field ends.
		Version: item.Version,
		Deal:    dealFactsOf(item),
		// The human behind the row, where the lane named one: a rep reads
		// whose row it is before choosing a verb (contacttouch.go).
		Contact: contactOf(item),
		// Whose page a meeting's brief opens on. Forwarded rather than derived
		// here: the lane already decided whether the reader may see anybody on
		// the meeting, and an absent value is that decision rather than a gap.
		WithContact: item.WithContact,
		// Forwarded, never re-derived here. The lane already applied the
		// both-sides-visible rule and set `merge` only where it held, so
		// carrying the payload keeps the verb and the records it acts on
		// travelling together: a row offering merge with no pair beneath it
		// would be a button over records the client cannot name.
		Pair:        item.Pair,
		ContactCase: item.ContactCase,
		DueAt:       item.DueAt,
		DueHasTime:  item.DueHasTime,
		DueIntent:   item.DueIntent,
		TaskType:    item.TaskType,
		Move:        item.FollowUpMove,
		Overdue:     item.Overdue,
		// Carried rather than recomputed, for the reason the deadline itself
		// is: the group was resolved against the assembly's own boundary and
		// zone, and a second derivation here would need both again.
		DueGroup: carriedDueGroup(item.DueGroup),
		// Carried, not re-derived: the lane decided whether there was a way
		// back, and a queue that answered it again could offer the verb on a
		// row the lane had already reversed.
		Undo:              carriedUndo(item.Undo),
		OccurredAt:        item.OccurredAt,
		OccurredPrecision: precisionOf(item.OccurredPrecision),
		Actions:           carriedActions(item.Actions),
		Because:           []briefapi.WorklistReason{},
	}
}

// A team claim alone does not identify the colleague who promised.
func classifyCommitment(item briefapi.AttentionItem, asOf time.Time) ranked {
	row := base(item, levelPromise, "tasks", "promise_breaks")
	stampDeadline(&row, item.DueAt, asOf)
	row.Because = []briefapi.WorklistReason{reason("promised", nil)}
	if overdueAt(item.DueAt, asOf) {
		row.Because = append(row.Because, reason("overdue", nil))
	}
	row.Because = appendReadOnly(row, briefapi.WorklistItemActionsComplete)
	return ranked{
		imminentPromise: promiseDue(row, asOf),
		ownerRef:        unassigned(),
		item:            row,
		deadlineAt:      deadlineOf(item.DueAt),
		overdue:         overdueAt(item.DueAt, asOf),
		occurredAt:      occurredOf(item, asOf),
	}
}

// classifyFailedApproval: the rep pressed Accept and believes it happened. That
// belief is the damage, which is why it sits beside a broken promise rather
// than with the other system news.
func classifyFailedApproval(item briefapi.AttentionItem, asOf time.Time) ranked {
	row := base(item, levelPromise, "system", "you_believe_it_happened")
	row.Because = []briefapi.WorklistReason{reason("approved_and_failed", nil)}
	return ranked{
		item:       row,
		occurredAt: occurredOf(item, asOf),
		// Carried back to the contact who APPROVED it, by a lane bound to them.
		ownerRef: ownedByWhoeverIsReading(),
	}
}

// classifyIntroduction: a colleague is waiting on this reader to answer.
//
// levelBlocking, which is "a decision that holds up customer work", because
// that is precisely what it is: a rep's deal is stopped until this colleague
// says yes, no, or ask somebody else. It is a DECISION rather than system news
// — a contact must choose, and only this contact can.
//
// The deadline is stamped like the DSR's, because both are somebody else's
// clock running and the queue orders by it. An ask that lapses reads to the
// requester exactly like a refusal, and the difference is whether anybody
// looked in time.
func classifyIntroduction(item briefapi.AttentionItem, asOf time.Time) ranked {
	row := base(item, levelBlocking, "decisions", "work_blocked")
	stampDeadline(&row, item.DueAt, asOf)
	row.Because = []briefapi.WorklistReason{reason("blocks_customer_work", nil)}
	return ranked{
		ownerRef:   ownedByWhoeverIsReading(),
		item:       row,
		deadlineAt: deadlineOf(item.DueAt),
		overdue:    overdueAt(item.DueAt, asOf),
		occurredAt: occurredOf(item, asOf),
	}
}

// dropDealsAlreadyInHand removes the at-risk row for a deal somebody is
// already waiting on, or that has a task about it due within nearTaskDays.
// waitingPastScan names deals whose waiting card the lane's scan did not reach.
// Such a deal loses its at-risk facts, as in the tail: its card is not here to
// carry them.
//
// One job must not become two rows. The waiting row names the message to reply
// to, and the near task names the step already planned, so either one wins.
// The drifting row's ground rides along as a reason rather than as a second
// obligation. A task due later, or undated, leaves the deal at risk, so a deal
// cannot hide behind a step nobody means to take soon.
func dropDealsAlreadyInHand(rows []ranked, asOf time.Time, waitingPastScan map[ids.UUID]bool) []ranked {
	inHand := map[string]bool{}
	for deal := range waitingPastScan {
		inHand[deal.String()] = true
	}
	for _, row := range rows {
		if absorbsRisk(row, asOf) {
			inHand[row.item.Subject.Id.String()] = true
		}
	}
	if len(inHand) == 0 {
		return rows
	}
	// Everything the drifting row was going to say, kept: a reader told a
	// customer is waiting still needs to know the deal is material, has been
	// quiet a month, and is past the date it was meant to close.
	facts := map[string]*briefapi.WorklistDealFacts{}
	grounds := map[string][]briefapi.WorklistReason{}
	for _, row := range rows {
		if row.item.Source == sourceAtRisk && inHand[row.item.Id] {
			facts[row.item.Id] = row.item.Deal
			grounds[row.item.Id] = row.item.Because
		}
	}
	kept := make([]ranked, 0, len(rows))
	for _, row := range rows {
		if row.item.Source == sourceAtRisk && inHand[row.item.Id] {
			continue
		}
		if absorbsRisk(row, asOf) && row.item.Deal == nil {
			deal := row.item.Subject.Id.String()
			row.item.Deal = facts[deal]
			row.item.Because = append(row.item.Because, grounds[deal]...)
		}
		kept = append(kept, row)
	}
	return kept
}

// nearTaskDays is how soon a task about a deal must be due to stand in for the
// deal's at-risk row.
const nearTaskDays = 7

// absorbsRisk says whether a row stands in for its deal's at-risk row. Two
// kinds do: a waiting card about the deal, and a task about it due soon.
func absorbsRisk(row ranked, asOf time.Time) bool {
	if row.item.Subject == nil || row.item.Subject.Type != subjectDeal {
		return false
	}
	switch row.item.Source {
	case sourceWaiting:
		return true
	case sourceTask:
		return !row.deadlineAt.IsZero() && row.deadlineAt.Before(nearTaskCutoff(asOf))
	}
	return false
}

// nearTaskCutoff is the instant a task about a deal must be due before to
// absorb the deal's at-risk row.
func nearTaskCutoff(asOf time.Time) time.Time { return asOf.AddDate(0, 0, nearTaskDays) }

// classifyTask: work already agreed. Overdue is the fact that moves it; a task
// without a date stays actionable without claiming an invented deadline.
func classifyTask(item briefapi.AttentionItem, asOf time.Time) ranked {
	websiteInquiry := item.Kind != nil && *item.Kind == provenance.WebsiteInquirySource
	pastDue := taskPastDue(item, asOf)
	late := taskLate(item, pastDue)
	row := base(item, levelAgreed, "tasks", "task_slips")
	if item.DueAt != nil {
		row.Overdue = &late
	}
	row.Because = appendDueReason(row.Because, item, pastDue)
	if item.Kind != nil && *item.Kind == provenance.CommitmentTaskSource {
		row.Because = append(row.Because, reason("promised", nil))
	}
	imminent := promiseDue(row, asOf)
	request := item.Kind != nil && *item.Kind == provenance.EmailRequestSource && item.RequestCheck == nil && item.MayBeDone == nil && !isUpcoming(item.DueGroup)
	switch {
	case request || websiteInquiry || item.BusinessReply != nil:
		row.Level, row.Consequence = levelWaiting, buyerWaits
	case imminent || dueCustomerObligation(item, late):
		row.Level = levelPromise
	}
	// Nobody has taken it. The same fact the lead lane states, and this lane
	// has a whole scope devoted to surfacing it — a sweep of unowned work whose
	// rows could not say that was what they were.
	if item.AssigneeId == nil {
		row.Because = append(row.Because, reason("unassigned", nil))
	}
	row.Because = appendReadOnly(row, briefapi.WorklistItemActionsComplete)
	out := ranked{
		imminentPromise: imminent,
		confirmedBuyer:  request,
		item:            row,
		deadlineAt:      deadlineOf(item.DueAt),
		overdue:         late,
		occurredAt:      occurredOf(item, asOf),
		// The assignee the lane read, which is the same fact the reason above
		// states in words. Absent means nobody has taken it — the state the
		// unassigned scope exists to surface — and the two must agree: a row
		// saying "unassigned" in its reasons while naming an owner beside them
		// is a row a reader cannot make sense of.
		ownerRef: ownerFromAssignee(item.AssigneeId),
	}
	// The reader asked to be reminded, so the reminder is the first thing the
	// row says and the row leads the page.
	if item.ReminderDue != nil && *item.ReminderDue {
		out.item.Because = append([]briefapi.WorklistReason{reason("reminder_due", nil)}, out.item.Because...)
		out.reminded = true
		raiseToTop(&out)
	}
	// Work due after today waits in Today's Upcoming section, unless its
	// reminder already asks for it now.
	if isUpcoming(item.DueGroup) && !out.reminded && !out.overdue && !websiteInquiry {
		out.item.Category = categoryUpcoming
	}
	return out
}

// taskPastDue is whether a task's due moment has passed as of asOf.
func taskPastDue(item briefapi.AttentionItem, asOf time.Time) bool {
	if item.DueGroup != nil && item.DueHasTime != nil && !*item.DueHasTime && item.DueIntent != nil {
		// A date without a time is late by its calendar day, which the item's
		// group already counted; the instant it resolves to is another zone's.
		return *item.DueGroup == briefapi.AttentionItemDueGroupOverdue
	}
	return overdueAt(item.DueAt, asOf)
}

// dueCustomerObligation is whether a task owed to a customer is late or due today,
// whatever its deal's size. A lead's follow-up keeps to the lead-response lane's clock.
func dueCustomerObligation(item briefapi.AttentionItem, late bool) bool {
	dueToday := item.DueGroup != nil && *item.DueGroup == briefapi.AttentionItemDueGroupToday
	return item.DueAt != nil && (late || dueToday) && (item.Subject == nil || item.Subject.Type != subjectLead)
}

// taskLate is whether a past-due task is still owed, rather than maybe done already.
func taskLate(item briefapi.AttentionItem, pastDue bool) bool {
	return pastDue && item.MayBeDone == nil
}

// appendDueReason says a task is overdue, or due today, when either is so.
func appendDueReason(because []briefapi.WorklistReason, item briefapi.AttentionItem, pastDue bool) []briefapi.WorklistReason {
	if taskLate(item, pastDue) {
		return append(because, reason("overdue", nil))
	}
	if item.DueAt != nil && !pastDue && !isUpcoming(item.DueGroup) {
		// Only work that is due today says so. The lane also carries what is
		// coming, and a task due next week must not contradict its own row's group.
		return append(because, reason("due_today", nil))
	}
	return because
}

func waitingSubject(waiting WaitingCustomer) *commonapi.AttentionSubject {
	switch {
	case !waiting.DealID.IsZero():
		return subjectOf(subjectDeal, waiting.DealID)
	case !waiting.ContactID.IsZero():
		return subjectOf("contact", waiting.ContactID)
	case !waiting.CompanyID.IsZero():
		return subjectOf("company", waiting.CompanyID)
	default:
		return nil
	}
}

// appendReadOnly says why a row offers no verb that finishes it. The reader
// may read the record and not change it, so verb is withheld.
func appendReadOnly(row briefapi.WorklistItem, verb briefapi.WorklistItemActions) []briefapi.WorklistReason {
	if slices.Contains(row.Actions, verb) {
		return row.Because
	}
	return append(row.Because, reason("read_only", nil))
}

func overdue(item briefapi.AttentionItem) bool {
	return item.Overdue != nil && *item.Overdue
}
