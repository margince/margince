// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"slices"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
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
func (r ranked) priorityClass() int {
	return workPriority(r.item, urgency{imminent: r.imminentPromise, buyer: r.confirmedBuyer})
}

type urgency struct{ imminent, buyer bool }

func workPriority(item briefapi.WorklistItem, reason urgency) int {
	if item.Level == levelPinned || item.Level == levelWaiting && (hasReason(item, "legal_deadline") || item.Source == briefapi.WorklistItemSourceMeeting) {
		return 0
	}
	if reason.imminent {
		return 1
	}
	if reason.buyer {
		return 2
	}
	return 3
}

func homeOrder(home briefapi.HomeDeals) []briefapi.HomePriorityRef {
	order := []briefapi.HomePriorityRef{}
	seen := make(map[string]bool)
	reviewed := make(map[string]bool)
	if home.Plan != nil {
		for _, d := range home.Plan.Items {
			reviewed[d.Obligation] = true
		}
	}
	add := func(key string) {
		if seen[key] {
			return
		}
		seen[key] = true
		origin := briefapi.HomePriorityRefOriginLive
		if reviewed[key] {
			origin = briefapi.HomePriorityRefOriginReviewed
		}
		order = append(order, briefapi.HomePriorityRef{Obligation: key, Origin: origin})
	}
	live := livePriorities(home)
	key := func(item briefapi.WorklistItem) string {
		if item.Source == sourceWaiting {
			return "mail:" + item.Id
		}
		return "activity:" + item.Id
	}
	for _, row := range live {
		if homeClass(row, home.AsOf) < 2 {
			add(key(row))
		}
	}
	addBuyerRequests(home, live, add)
	if home.Plan != nil {
		for _, d := range home.Plan.Items {
			add(d.Obligation)
		}
	}
	for _, row := range live {
		add(key(row))
	}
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
	return item.Source == sourceWaiting && item.Consequence == buyerWaits && item.Level == levelWaiting
}

func homeClass(item briefapi.WorklistItem, now time.Time) int {
	return workPriority(item, urgency{imminent: promiseDue(item, now), buyer: waitingBuyer(item)})
}

func livePriorities(home briefapi.HomeDeals) []briefapi.WorklistItem {
	var live []briefapi.WorklistItem
	for _, item := range home.OtherWork {
		if item.Batch == nil && (waitingBuyer(item) || promiseDue(item, home.AsOf) || item.Source == sourceTask && item.Urgent != nil && *item.Urgent) {
			live = append(live, item)
		}
	}
	slices.SortStableFunc(live, func(a, b briefapi.WorklistItem) int { return homeClass(a, home.AsOf) - homeClass(b, home.AsOf) })
	return live
}

func addBuyerRequests(home briefapi.HomeDeals, live []briefapi.WorklistItem, add func(string)) {
	shown := make(map[string]bool)
	for _, row := range live {
		if waitingBuyer(row) {
			add("mail:" + row.Id)
			shown[row.Id] = true
		}
	}
	for _, deal := range home.Deals {
		if deal.CountsForToday && deal.Source.Kind == commonapi.HomeDealSourceKindRequest && deal.Source.Ref != nil && !shown[deal.Source.Ref.Id.String()] && deal.NotRight == nil {
			add(reviewKey(deal))
		}
	}
}
