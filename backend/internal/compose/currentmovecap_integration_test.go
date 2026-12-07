// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestEveryDealKeepsItsNextFollowUpBeyondTheFeedScanCap(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, stage, _ := integration.DealFixture(t, e)
	deal := e.SeedDeal(t, "Demo expansion", pipeline, stage, &e.Rep1)
	otherDeal := e.SeedDeal(t, "Demo independent", pipeline, stage, &e.Rep1)
	at := time.Date(2026, 10, 12, 9, 0, 0, 0, time.UTC)
	store := activities.NewStore(e.DB()).WithClock(func() time.Time { return at })
	meetingAt, status, duration, subject := at.Add(-72*time.Hour), "held", 3600, "Scope review"
	host := ids.From[ids.UserKind](e.Rep1)
	logMeeting := func(onDeal ids.UUID) ids.UUID {
		contact := e.SeedContact(t, "Demo attendee", &e.Rep1)
		row, _, err := store.LogActivity(e.Admin(), activities.LogActivityInput{
			Kind: "meeting", Subject: &subject, OccurredAt: &meetingAt, MeetingStatus: &status,
			DurationSeconds: &duration, HostUserID: &host, Source: "manual",
			Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: onDeal}, {EntityType: "contact", EntityID: contact}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return ids.UUID(row.Id)
	}
	e.CloneActivity(t, ids.From[ids.ActivityKind](logMeeting(deal)), activities.AwaitingReplyScanCap, nil)
	logMeeting(otherDeal)
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)
	cards, slow := newDealStatusService(e.Pool, func() time.Time { return at }), integration.SlowStatement(t, 5*time.Second)
	moves, err := cards.CurrentMoves(reader, []ids.UUID{deal, otherDeal})
	if err != nil || len(moves) != 2 || moves[deal].Action != dealstatus.ActionDraftEmail || moves[otherDeal].Action != dealstatus.ActionDraftEmail {
		t.Fatalf("the feed cap hid a deal's current follow-up: %+v, %v\nslowest statement: %s", moves, err, slow())
	}
	record, err := cards.ReadFacts(reader, ids.From[ids.DealKind](deal))
	if err != nil || record.Next == nil || record.Next.Recommendation.BasisFingerprint != moves[deal].Recommendation.BasisFingerprint {
		t.Fatalf("record and batch follow-ups disagree beyond the feed cap: %+v, %v", record.Next, err)
	}
	if got := e.WsCount(t, "SELECT count(*) FROM activity WHERE kind='meeting'"); got != activities.AwaitingReplyScanCap+2 {
		t.Fatalf("advice checking changed source history: %d meetings", got)
	}
}
