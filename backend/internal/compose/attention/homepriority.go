// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

const promiseWindow = 30 * time.Minute

func promiseDue(item briefapi.WorklistItem, now time.Time) bool {
	if !hasReason(item, "promised") || item.MayBeDone != nil || item.DueAt == nil {
		return false
	}
	if item.DueHasTime != nil && !*item.DueHasTime {
		return item.DueGroup != nil && *item.DueGroup == dueGroupOverdue
	}
	return deadline.Arrived(item.DueAt, now.Add(promiseWindow))
}

// Keeping the classes independent of the other row makes the comparison transitive.
func (r *ranked) priorityClass() int {
	return workPriority(&r.item, urgency{imminent: r.imminentPromise, buyer: r.confirmedBuyer})
}

const (
	protectedWork = iota
	duePromise
	buyerRequest
	unreviewedInquiry
	reviewedWork
	otherUrgent
	afterUrgent
	priorityBands
)

type urgency struct{ imminent, buyer bool }

func workPriority(item *briefapi.WorklistItem, reason urgency) int {
	if item.Level == levelPinned || item.Level == levelWaiting && (hasReason(*item, "legal_deadline") || item.Source == briefapi.WorklistItemSourceMeeting) {
		return protectedWork
	}
	if reason.imminent {
		return duePromise
	}
	if reason.buyer {
		return buyerRequest
	}
	return otherUrgent
}

type priorityGroups [priorityBands][]string

func pinnedWork(item briefapi.WorklistItem) bool {
	return hasReason(item, briefapi.WorklistReasonKindPinned)
}

func urgentTask(item briefapi.WorklistItem) bool {
	return item.Source == sourceTask && item.Urgent != nil && *item.Urgent
}

func (bands *priorityGroups) collectWork(home briefapi.HomeDeals) map[string]bool {
	requests := map[string]bool{}
	for _, item := range home.OtherWork {
		key := workObligation(item)
		if item.Batch != nil || key == "" {
			continue
		}
		reason := urgency{imminent: promiseDue(item, home.AsOf), buyer: waitingBuyer(item)}
		band := workPriority(&item, reason)
		legal := band == protectedWork && hasReason(item, "legal_deadline")
		if !reason.buyer && !reason.imminent && !urgentTask(item) && !pinnedWork(item) && !legal {
			continue
		}
		if reason.buyer {
			id := item.Id
			if item.Source == sourceTask && item.SourceRecord != nil {
				id = item.SourceRecord.Id.String()
			}
			requests[id] = true
		}
		bands[band] = append(bands[band], key)
	}
	return requests
}

func (bands *priorityGroups) collectBuyers(home briefapi.HomeDeals, requests map[string]bool) {
	for _, deal := range home.Deals {
		if deal.CountsForToday && deal.Source.Kind == commonapi.HomeDealSourceKindRequest && deal.Source.Ref != nil && !requests[deal.Source.Ref.Id.String()] && deal.NotRight == nil {
			bands[buyerRequest] = append(bands[buyerRequest], reviewKey(deal))
		}
	}
	for _, lead := range home.Leads.Rows {
		if lead.Unassigned || lead.State != briefapi.HomeLeadRowStateReplyDue || lead.Reply == nil || lead.LastInboundId != nil && requests[lead.LastInboundId.String()] {
			continue
		}
		key := "lead:" + lead.Id.String()
		switch {
		case lead.LeadIntent != nil && *lead.LeadIntent == commonapi.LeadIntentBuyer:
			bands[buyerRequest] = append(bands[buyerRequest], key)
		case lead.LeadIntent == nil && lead.NewSinceBrief && lead.LastInboundId != nil:
			bands[unreviewedInquiry] = append(bands[unreviewedInquiry], key)
		}
	}
}

// A reply and the waiting message are one action only for the exact same email.
func leadReplies(rows []briefapi.HomeLeadRow) map[string]string {
	replies := map[string]string{}
	for _, row := range rows {
		if row.State == briefapi.HomeLeadRowStateReplyDue && row.LastInboundId != nil {
			replies[row.LastInboundId.String()] = "lead:" + row.Id.String()
		}
	}
	return replies
}

func replyAliases(home briefapi.HomeDeals, reviewed reviewRanks) map[string]string {
	replies := leadReplies(home.Leads.Rows)
	aliases := map[string]string{}
	for _, item := range home.OtherWork {
		lead := replies[item.Id]
		if item.Source != sourceWaiting || lead == "" || !waitingBuyer(item) {
			continue
		}
		mail := workObligation(item)
		if reviewed[lead] > 0 && reviewed[mail] == 0 {
			aliases[mail] = lead
		} else {
			aliases[lead] = mail
		}
	}
	return aliases
}

func actionableRequest(row *commonapi.HomeDealRow, checks map[string]bool) bool {
	return needsReaderNow(*row) && row.NotRight == nil &&
		(row.PrivateCheck == nil || !*row.PrivateCheck) && !checks["deal:"+row.Id.String()] && !checks[reviewKey(*row)]
}

func dealRequestKeys(deals []commonapi.HomeDealRow, checks map[string]bool) map[string]string {
	requests := map[string]string{}
	for _, row := range deals {
		if row.Source.Kind == commonapi.HomeDealSourceKindRequest && row.Source.Ref != nil && actionableRequest(&row, checks) {
			requests[row.Source.Ref.Id.String()] = reviewKey(row)
		}
	}
	return requests
}

func responseTask(item *briefapi.WorklistItem) bool {
	return item.Source == sourceTask && item.Batch == nil && item.Subject != nil && item.Subject.Type == subjectDeal &&
		item.SourceRecord != nil && item.SourceRecord.Type == activityScope && item.MayBeDone == nil && item.RequestCheck == nil &&
		item.TaskType != nil && (*item.TaskType == commonapi.TaskTypeReply || *item.TaskType == commonapi.TaskTypeReachOut)
}

func useResponseTask(deal *commonapi.HomeDealRow, item *briefapi.WorklistItem) bool {
	a := deal.Action
	if a.TaskId != nil {
		return MayCarryConversation(*deal) && a.TaskId.String() == item.Id
	}
	ref := deal.Source.Ref
	if a.Kind != commonapi.HomeDealActionKindCreateTask || deal.Source.Kind != commonapi.HomeDealSourceKindRequest ||
		ref == nil || ref.Type != activityScope || ref.Id != item.SourceRecord.Id {
		return false
	}
	id, err := ids.Parse(item.Id)
	if err != nil || id == (ids.UUID{}) {
		return false
	}
	action := *a
	action.Kind = commonapi.HomeDealActionKindOpenTask
	action.Label.Verb = string(action.Kind)
	action.TaskId, action.TaskSubject = optionalID(id), item.Title
	deal.Action = &action
	return true
}

// Another task on the same deal can cover a separate promise.
func linkRequestTasks(home *briefapi.HomeDeals, checks map[string]bool, loc *time.Location) {
	deals := map[string]*commonapi.HomeDealRow{}
	covered := map[string]*commonapi.HomeDealRow{}
	for i := range home.Deals {
		row := &home.Deals[i]
		if row.Action != nil && row.Source.DeliveryIssue == nil && actionableRequest(row, checks) {
			deals[row.Id.String()] = row
		}
		// A deferred request also has a waiting-mail row for the same message.
		if row.Source.Kind == commonapi.HomeDealSourceKindRequest && row.Source.Ref != nil &&
			row.State == commonapi.HomeDealRowStateWaiting && row.Action == nil && !row.CountsForToday &&
			row.Sentence.MadeBy == commonapi.HomeDealSentenceMadeByModel && !checks["mail:"+row.Source.Ref.Id.String()] {
			covered[row.Source.Ref.Id.String()] = row
		}
	}
	for _, item := range home.OtherWork {
		if !responseTask(&item) || !DueOnHomeDay(item, home.AsOf, loc) || checks[workObligation(item)] {
			continue
		}
		mail := item.SourceRecord.Id.String()
		deal := deals[item.Subject.Id.String()]
		if deal != nil && !checks["mail:"+mail] && useResponseTask(deal, &item) {
			covered[mail] = deal
		}
	}
	home.OtherWork = slices.DeleteFunc(home.OtherWork, func(item briefapi.WorklistItem) bool {
		return foldWaiting(item, covered[item.Id], home.Plan)
	})
}

func foldWaiting(item briefapi.WorklistItem, deal *commonapi.HomeDealRow, plan *briefapi.HomePlan) bool {
	if item.Source != sourceWaiting || deal == nil || item.Subject == nil || item.Subject.Type != subjectDeal || item.Subject.Id != deal.Id || pinnedWork(item) {
		return false
	}
	retainRequestRank(plan, workObligation(item), reviewKey(*deal))
	return true
}

func retainRequestRank(plan *briefapi.HomePlan, mail, task string) {
	if plan == nil {
		return
	}
	message, response := -1, -1
	for i, d := range plan.Items {
		switch d.Obligation {
		case mail:
			message = i
		case task:
			response = i
		}
	}
	if message < 0 {
		return
	}
	plan.Items = slices.Clone(plan.Items)
	if response < 0 {
		plan.Items[message].Obligation = task
		plan.Items[message].PriorityOnly = new(true)
		return
	}
	plan.Items[min(message, response)] = plan.Items[response]
	later := max(message, response)
	plan.Items = slices.Delete(plan.Items, later, later+1)
}

// A waiting message can also be the request on a deal. A pinned lead task
// can already be the displayed attempt. Keep each pin on the row that survives.
func mergeHomeSteps(other []briefapi.WorklistItem, deals []commonapi.HomeDealRow, represented, checks map[string]bool) ([]briefapi.WorklistItem, []string) {
	requests := dealRequestKeys(deals, checks)
	kept := other[:0]
	var pins []string
	for _, item := range other {
		var key string
		switch {
		case item.Source == sourceWaiting && !checks[workObligation(item)]:
			key = requests[item.Id]
		case item.Source == sourceTask && buildsPipeline(item) && represented[item.Id]:
			key = "lead:" + item.Subject.Id.String()
		}
		if key == "" {
			kept = append(kept, item)
			key = workObligation(item)
		}
		if pinnedWork(item) && key != "" {
			pins = append(pins, key)
		}
	}
	return kept, pins
}

// The briefing and OtherWork share one order. Starting from factual order
// keeps ties stable when live work overtakes a recommendation.
func homeOrder(home briefapi.HomeDeals, pins ...string) []briefapi.HomePriorityRef {
	var bands priorityGroups
	bands[protectedWork] = pins
	requests := bands.collectWork(home)
	bands.collectBuyers(home, requests)
	reviewed := reviewRanks{}
	if home.Plan != nil {
		band := reviewedWork
		for i, d := range home.Plan.Items {
			// Leave the plan intact except where a live urgent task must precede a check.
			if planCheck(d) {
				band = afterUrgent
			}
			reviewed[d.Obligation] = len(home.Plan.Items) - i
			bands[band] = append(bands[band], d.Obligation)
		}
	}
	aliases := replyAliases(home, reviewed)
	for alias, key := range aliases {
		reviewed[key] = max(reviewed[key], reviewed[alias])
		reviewed[alias] = reviewed[key]
	}
	for _, band := range []int{buyerRequest, otherUrgent} {
		slices.SortStableFunc(bands[band], func(a, b string) int {
			return cmp.Compare(reviewed[b], reviewed[a])
		})
	}
	order := []briefapi.HomePriorityRef{}
	ranks := reviewRanks{}
	for _, band := range bands {
		for _, key := range band {
			if canonical := aliases[key]; canonical != "" {
				key = canonical
			}
			if ranks[key] != 0 {
				continue
			}
			ranks[key] = math.MaxInt - len(order)
			origin := briefapi.HomePriorityRefOriginLive
			if reviewed[key] > 0 {
				origin = briefapi.HomePriorityRefOriginReviewed
			}
			order = append(order, briefapi.HomePriorityRef{Obligation: key, Origin: origin})
		}
	}
	for alias, key := range aliases {
		ranks[alias] = ranks[key]
	}
	ranks.orderWork(home.OtherWork)
	return order
}

// HomeVersionBackstop is how long a Home with no raised counter keeps one
// version. Home also shows what no trigger raises: system issues, approvals and
// what the clock alone changes (a due time passing). Each of those reaches the
// screen at the latest this long after it changed. A seller with
// an idle tab costs one build in this time and one statement a minute.
const HomeVersionBackstop = 10 * time.Minute

// A time-only promotion must not reuse a counter tag across its boundary.
func changesBeforeBackstop(home briefapi.HomeDeals) bool {
	return slices.ContainsFunc(home.OtherWork, func(item briefapi.WorklistItem) bool {
		return !promiseDue(item, home.AsOf) && promiseDue(item, home.AsOf.Add(HomeVersionBackstop))
	})
}

const buyerWaits = "buyer_waits"

func waitingBuyer(item briefapi.WorklistItem) bool {
	request := item.Source == sourceTask && item.Kind != nil && *item.Kind == provenance.EmailRequestSource
	return (item.Source == sourceWaiting || request) && item.Consequence == buyerWaits && (item.Level == levelWaiting || pinnedWork(item))
}

// The seller still owes the task when the review asks for a separate check on the deal.
func countSeparateTasks(home *briefapi.HomeDeals, checks map[string]bool) {
	if home.Plan == nil || (home.Plan.Mode != briefapi.HomePlanModePersonal && home.Plan.Mode != briefapi.HomePlanModeDated) {
		return
	}
	for i := range home.Deals {
		row := &home.Deals[i]
		if !checks["deal:"+row.Id.String()] || row.PauseEndsAt != nil {
			continue
		}
		if !needsReaderNow(*row) && row.State != commonapi.HomeDealRowStateScheduled {
			home.Counts.WorkThrough++
		}
		if row.Action == nil || row.Action.TaskId == nil {
			continue
		}
		separate := separateSellerTask(row) && !checks["activity:"+row.Action.TaskId.String()]
		row.SeparateTask = &separate
		if separate {
			home.Counts.WorkThrough++
		}
	}
}

func planCheck(item briefapi.HomeDecision) bool {
	position := item.PriorityOnly != nil && *item.PriorityOnly && strings.HasPrefix(item.Obligation, "activity:")
	return item.Action == briefapi.HomeDecisionActionCheck && !position
}

func planChecks(items []briefapi.HomeDecision) map[string]bool {
	checks := make(map[string]bool)
	for _, item := range items {
		if _, seen := checks[item.Obligation]; !seen {
			checks[item.Obligation] = planCheck(item)
		}
	}
	return checks
}

func separateSellerTask(row *commonapi.HomeDealRow) bool {
	own := row.ReaderRole == commonapi.HomeDealRowReaderRoleDealOwner || row.ReaderRole == commonapi.HomeDealRowReaderRoleBoth
	seller := row.Source.Kind == commonapi.HomeDealSourceKindTask || row.Due != nil && row.Due.Owner == commonapi.HomeDealDueOwnerSeller
	return own && seller && needsReaderNow(*row) && (row.PrivateCheck == nil || !*row.PrivateCheck) &&
		row.Source.TaskAssigneeId == nil
}
