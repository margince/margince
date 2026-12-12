// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// Review fixes of the call-request work: one request lifecycle for every
// channel, buyer words that a buyer spoke, evidence time and the worklist.

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/modules/activities"
)

func TestARequestMadeInACallIsClosedByALaterBuyerMail(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallCall, func(t *testing.T, h *homeFixture) {
		open := func() int {
			return scalar[int](t, h.e, `SELECT count(*) FROM activity WHERE source_system = 'email_request' AND source_activity_id = $1 AND is_done = false`, h.small.call)
		}
		if open() != 1 {
			t.Fatal("the call holds no open reminder before the withdrawal")
		}
		h.inbound(shapeSmall, h.words.withdraw, activities.OwedVerdictInformsUs, monday.Add(8*time.Hour+50*time.Minute))
		h.settle(h.small.call, homeNow, activities.RequestSettled, "")
		if open() != 0 {
			t.Error("the reminder of the call is still open after the buyer's mail settled it")
		}
		got, _ := h.read()
		small := got[h.deal[shapeSmall]]
		if small.State == dealstatus.StateActNow || small.Source.Kind == dealstatus.SourceRequest {
			t.Errorf("the small deal is %s citing %s, want it out of Act now once the request is withdrawn", small.State, small.Source.Kind)
		}
	})
}

func TestACallRequestIsOnlyOnTheWorklistOfTheSeatThatOwnsTheDeal(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallCall, func(t *testing.T, h *homeFixture) {
		seen := func(seat int) bool {
			assignee := h.e.Rep1
			if seat == 3 {
				assignee = h.e.Rep3
			}
			tasks, _, err := h.e.Activities.ListOpenTasks(h.reader(assignee), activities.ListOpenTasksInput{AsOf: homeNow, AssigneeID: &assignee, Limit: 200})
			if err != nil {
				t.Fatal(err)
			}
			for _, task := range tasks {
				if task.SourceActivityID != nil && *task.SourceActivityID == h.small.call {
					return true
				}
			}
			return false
		}
		if !seen(1) {
			t.Error("the seller who owns the deal does not see the reminder of the call on their worklist")
		}
		if seen(3) {
			t.Error("another seat sees the reminder of the call on its worklist")
		}
	})
}

func TestReadinessOnlyASellerSaidIsNotBuyerReadiness(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallSellerReadiness, func(t *testing.T, h *homeFixture) {
		got, _ := h.read()
		if state := got[h.deal[shapeSmall]].State; state == dealstatus.StateSuggested {
			t.Errorf("two calls in which only the seller said the readiness phrases make the deal %s, want it not Suggested", state)
		}
	})
}

func TestARiskFoundLateInAnOldMailDoesNotStaleNewerReadiness(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallReadiness, func(t *testing.T, h *homeFixture) {
		old := h.inbound(shapeSmall, h.words.paused, activities.OwedVerdictInformsUs, monday.Add(-20*24*time.Hour))
		h.contradictFrom("risk", old, monday.Add(-time.Hour))
		got, _ := h.read()
		h.assertStanding(t, got, shapeSmall, dealstatus.StateSuggested, dealstatus.OwnerMargince, dealstatus.SourceReadiness)

		fresh := h.inbound(shapeSmall, h.words.paused, activities.OwedVerdictInformsUs, monday.Add(-time.Hour))
		h.e.WsExec(t, `UPDATE signal SET status = 'dismissed' WHERE entity_id = $1 AND kind = 'risk'`, h.deal[shapeSmall])
		h.contradictFrom("risk", fresh, monday.Add(-time.Hour))
		got, _ = h.read()
		if state := got[h.deal[shapeSmall]].State; state == dealstatus.StateSuggested {
			t.Errorf("a risk the buyer wrote after the readiness leaves the deal %s, want it not Suggested", state)
		}
	})
}

func TestAMailFromAKnownContactIsRemindedOnTheContactAndTheDeal(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallMail, func(t *testing.T, h *homeFixture) {
		links := func(column string) string {
			return scalar[string](t, h.e, `SELECT coalesce(string_agg(l.`+column+`::text, ',' ORDER BY l.`+column+`), '')
				FROM activity r JOIN activity_link l ON l.activity_id = r.id
				WHERE r.source_system = 'email_request' AND r.source_activity_id = $1 AND l.`+column+` IS NOT NULL`, h.small.mail)
		}
		if got := links("contact_id"); got != h.buyers[shapeSmall].String() {
			t.Errorf("the reminder is filed on the contacts %q, want only the sender, %s", got, h.buyers[shapeSmall])
		}
		if got := links("deal_id"); got != h.deal[shapeSmall].String() {
			t.Errorf("the reminder is filed on the deals %q, want the deal of the mail, %s", got, h.deal[shapeSmall])
		}
		got, _ := h.read()
		small := h.assertStanding(t, got, shapeSmall, dealstatus.StateActNow, dealstatus.OwnerBuyer, dealstatus.SourceRequest)
		if small.DueAt == nil || !small.DueAt.Equal(h.dueEleven()) {
			t.Errorf("the small deal is due %v, want the reminder's 11:00: the deal's task read must find it", small.DueAt)
		}
	})
}
