// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestOwedDayCompletesOnlyTheLinkedPromise(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	// Tomorrow mid-day: after the rows are written, and an hour on is still the same day.
	now := clocktest.Now(t).UTC().Truncate(24 * time.Hour).Add(36 * time.Hour)
	owner := ids.From[ids.UserKind](e.AdminUser)
	contact := e.SeedContact(t, "Taylor Buyer", &e.AdminUser)
	task := func(subject string, links ...activities.ActivityLinkInput) ids.UUID {
		t.Helper()
		due := now.Add(time.Hour)
		row, _, err := e.Activities.LogActivity(ctx, activities.LogActivityInput{Kind: "task", Subject: &subject, Source: "manual", DueAt: &due, AssigneeID: &owner, Links: links})
		if err != nil {
			t.Fatal(err)
		}
		return ids.UUID(row.Id)
	}
	promise := task("Send the annual offer", activities.ActivityLinkInput{EntityType: "contact", EntityID: contact})
	separate := task("Prepare for the meeting")
	day := OwedDay{Attention: newAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })}
	day.Attention.WithBookingHealth(lateBookings{})
	check := func(want int) {
		t.Helper()
		page, err := day.Briefing(ctx, 100, "")
		if err != nil {
			t.Fatal(err)
		}
		unavailable := false
		for _, source := range page.SourcesUnavailable {
			if source.Source == "booking_health" {
				unavailable = true
			}
		}
		if !unavailable {
			t.Fatalf("missing booking failure: %+v", page.SourcesUnavailable)
		}
		count := 0
		for source, indices := range page.BySource {
			for _, i := range indices {
				if page.Queue[i].Source != source {
					t.Fatal("source moved")
				}
				count++
			}
		}
		if count != len(page.Queue) {
			t.Fatal("incomplete page")
		}
		counts := map[string]int{}
		for _, item := range page.Queue {
			counts[item.Id]++
		}
		if counts[promise.String()] != want || counts[separate.String()] != 1 {
			t.Fatalf("queue: %v", counts)
		}
	}
	check(1)
	if done, err := e.Activities.CompleteTask(ctx, ids.From[ids.ActivityKind](promise), now.Add(time.Hour)); err != nil || !done {
		t.Fatalf("complete: %v %v", done, err)
	}
	check(0)
}

type lateBookings struct{}

func (lateBookings) BookingConcerns(context.Context) ([]attention.BookingConcern, error) {
	return nil, context.DeadlineExceeded
}
