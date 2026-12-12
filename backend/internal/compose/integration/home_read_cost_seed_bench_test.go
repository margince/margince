// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration && bench

package integration

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/clocktest"
)

// A seller of the home-read-cost bench: a seat with Deals owned open deals and
// Leads owned leads. They are written through the product's own endpoints as
// that seat.
type costSeller struct {
	Seat    Seat
	Deals   int
	Leads   int
	DealIDs []string
}

// The sizes the new Home read is budgeted for, with the leads each seller owns.
var costSellerSizes = []struct{ deals, leads int }{{2, 8}, {30, 30}, {300, 100}}

// signInCostSellers invites one seat for each seller size. The admin session
// idles out while the corpus is written, so the seats are made before it.
func signInCostSellers(t *testing.T, e *apptest.AppEnv, team string) []Seat {
	t.Helper()
	var seats []Seat
	for _, size := range costSellerSizes {
		seats = append(seats, signInSeat(t, e, fmt.Sprintf("cost-seller-%d", size.deals), "rep", team))
	}
	return seats
}

// signInAgain signs a seat in once more, as its session may have idled out
// while the corpus was written.
func signInAgain(t *testing.T, e *apptest.AppEnv, seat Seat) {
	t.Helper()
	mustCall(t, seat.env(e), "POST", "/v1/auth/login", AnyMap{
		"email": seat.Email, "password": dailySeatPassword,
	}, http.StatusOK, nil)
}

// seedCostSeller adds one seller on top of the corpus. Every deal has a company
// the seller owns, a buyer contact, two open tasks and four mails. Every fourth
// deal ends on an unanswered buyer mail. Every second deal has a booked meeting.
// Every tenth has a past meeting nobody reported on. One deal in ten is a
// colleague's deal on a company the seller owns, with no activity of the seller's.
func seedCostSeller(t *testing.T, e *apptest.AppEnv, seat Seat, stages apptest.SeededStages, colleague Seat, deals, leads int) costSeller {
	t.Helper()
	start := time.Now()
	s := costSeller{Seat: seat, Deals: deals, Leads: leads}
	env := seat.env(e)
	now := clocktest.Now(t).UTC()
	create := func(env *apptest.AppEnv, path string, body AnyMap) string {
		t.Helper()
		var out struct {
			ID string `json:"id"`
		}
		if status := env.Call(t, "POST", path, body, nil, &out); status != http.StatusCreated || out.ID == "" {
			t.Fatalf("home-read-cost seed: POST %s answered %d: %v", path, status, body)
		}
		return out.ID
	}
	shared := deals / 10
	for i := 0; i < deals; i++ {
		company := create(env, "/v1/companies", AnyMap{"display_name": fmt.Sprintf("Cost %d Account %d", deals, i), "source": "manual"})
		contact := create(env, "/v1/contacts", AnyMap{
			"full_name": fmt.Sprintf("Buyer %d-%d", deals, i), "linkedin_url": apptest.ContactProfile(), "source": "manual",
		})
		create(env, "/v1/relationships", AnyMap{"kind": "employment", "contact_id": contact, "company_id": company, "source": "manual"})
		dealBody := AnyMap{
			"name": fmt.Sprintf("Cost %d Deal %d", deals, i), "pipeline_id": stages.PipelineID, "stage_id": stages.Open,
			"company_id": company, "amount_minor": 1_000_00 * (i%40 + 1), "currency": "EUR", "source": "manual",
			"expected_close_date": now.AddDate(0, 0, 10+i%60).Format(time.DateOnly),
		}
		owner := env
		if i < shared {
			dealBody["owner_id"] = colleague.UserID
			owner = colleague.env(e)
		} else {
			dealBody["owner_id"] = seat.UserID
		}
		deal := create(owner, "/v1/deals", dealBody)
		s.DealIDs = append(s.DealIDs, deal)
		create(owner, "/v1/relationships", AnyMap{"kind": "deal_stakeholder", "contact_id": contact, "deal_id": deal, "role": "champion", "source": "manual"})
		if i < shared {
			continue
		}
		links := []AnyMap{{"entity_type": "deal", "entity_id": deal}, {"entity_type": "contact", "entity_id": contact}}
		for n := range 2 {
			due := now.AddDate(0, 0, (i+n)%9-2)
			create(env, "/v1/activities", AnyMap{
				"kind": "task", "subject": fmt.Sprintf("Follow up %d.%d", i, n), "due_at": due.Format(time.RFC3339),
				"assignee_id": seat.UserID, "links": links, "source": "manual",
			})
		}
		for n := range 4 {
			direction := "outbound"
			if n == 1 || (n == 3 && i%4 == 0) {
				direction = "inbound"
			}
			at := now.Add(-time.Duration(4-n)*24*time.Hour*time.Duration(1+i%5) - time.Hour)
			create(env, "/v1/activities", AnyMap{
				"kind": "email", "direction": direction, "subject": fmt.Sprintf("Quote %d.%d", i, n),
				"body":        "Thanks for the call. Can you send the revised terms before Friday?",
				"occurred_at": at.Format(time.RFC3339), "links": links, "source": "manual",
			})
		}
		if i%2 == 0 {
			create(env, "/v1/activities", AnyMap{
				"kind": "meeting", "subject": fmt.Sprintf("Review %d", i), "meeting_status": "booked",
				"occurred_at": now.Add(time.Duration(24+i%72) * time.Hour).Format(time.RFC3339), "links": links, "source": "manual",
			})
		}
		if i%10 == 0 {
			create(env, "/v1/activities", AnyMap{
				"kind": "meeting", "subject": fmt.Sprintf("Workshop %d", i), "meeting_status": "booked",
				"occurred_at": now.Add(-72 * time.Hour).Format(time.RFC3339), "links": links, "source": "manual",
			})
		}
	}
	for i := 0; i < leads; i++ {
		body := AnyMap{
			"full_name": fmt.Sprintf("Lead %d-%d", deals, i), "email": fmt.Sprintf("lead-%d-%d@cost-bench.example", deals, i),
			"company_name": fmt.Sprintf("Lead Account %d-%d", deals, i), "source": "manual", "owner_id": seat.UserID,
		}
		create(env, "/v1/leads", body)
	}
	t.Logf("home-read-cost: seeded seller %s with %d deals (%d on a colleague's name) and %d leads in %s",
		seat.Name, deals, shared, leads, time.Since(start).Round(time.Millisecond))
	return s
}
