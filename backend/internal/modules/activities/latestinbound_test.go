// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

var justInNoon = time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)

func justInRow(kind commonapi.ActivityKind, hoursAgo int) commonapi.Activity {
	return commonapi.Activity{
		Id: openapi_types.UUID{byte(hoursAgo), byte(len(kind))}, Kind: kind,
		OccurredAt: justInNoon.Add(-time.Duration(hoursAgo) * time.Hour),
	}
}

func webFormNote(hoursAgo int) commonapi.Activity {
	row := justInRow(commonapi.ActivityKindNote, hoursAgo)
	row.SourceSystem = new(provenance.WebFormSource)
	return row
}

func justInKinds(items []activitiesapi.LatestInbound) []activitiesapi.LatestInboundKind {
	kinds := make([]activitiesapi.LatestInboundKind, len(items))
	for i, item := range items {
		kinds[i] = item.Kind
	}
	return kinds
}

func TestUnansweredInboundMergesWaitingMailWithOpenFormsNewestFirst(t *testing.T) {
	mail := justInRow(commonapi.ActivityKindEmail, 5)
	form := webFormNote(2)
	got := unansweredInbound([]commonapi.Activity{mail}, []commonapi.Activity{form}, nil)
	want := []activitiesapi.LatestInboundKind{activitiesapi.LatestInboundKindWebForm, activitiesapi.LatestInboundKindEmail}
	if kinds := justInKinds(got); len(kinds) != 2 || kinds[0] != want[0] || kinds[1] != want[1] {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}
}

func TestUnansweredInboundKeepsOnlyTheFormsAfterTheNewestAnswer(t *testing.T) {
	answer := []commonapi.Activity{justInRow(commonapi.ActivityKindCall, 3)}
	got := unansweredInbound(nil, []commonapi.Activity{webFormNote(1), webFormNote(4)}, answer)
	if len(got) != 1 || !got[0].Activity.OccurredAt.Equal(webFormNote(1).OccurredAt) {
		t.Fatalf("got %+v, want only the form that came in after the call", got)
	}
}

func TestUnansweredInboundIgnoresWaitingRowsThatAreNotMail(t *testing.T) {
	got := unansweredInbound([]commonapi.Activity{justInRow(commonapi.ActivityKindCall, 1)}, nil, nil)
	if len(got) != 0 {
		t.Fatalf("got %v, want nothing", justInKinds(got))
	}
	if got == nil {
		t.Fatal("an empty answer must be an empty list, which the contract types as an array")
	}
}

func TestUnansweredInboundKeepsTheNewestTen(t *testing.T) {
	var waiting []commonapi.Activity
	for hours := 1; hours <= latestInboundLimit+3; hours++ {
		waiting = append(waiting, justInRow(commonapi.ActivityKindEmail, hours))
	}
	got := unansweredInbound(waiting, nil, nil)
	if len(got) != latestInboundLimit {
		t.Fatalf("len = %d, want %d", len(got), latestInboundLimit)
	}
	if !got[0].Activity.OccurredAt.Equal(justInNoon.Add(-time.Hour)) {
		t.Fatalf("first = %v, want the newest", got[0].Activity.OccurredAt)
	}
}

func TestWhoseMoveFollowsTheMailBadgeThenTheDirection(t *testing.T) {
	badge := func(m commonapi.EmailSummaryMove) *commonapi.EmailSummaryMove { return &m }
	out, in := string(commonapi.ActivityDirectionOutbound), string(commonapi.ActivityDirectionInbound)
	cases := []struct {
		name      string
		move      *commonapi.EmailSummaryMove
		direction string
		owed      bool
		want      activitiesapi.LastExchangeWhoseMove
	}{
		{"a mail we wait on", badge(commonapi.EmailSummaryMoveWaitingForThem), in, false, activitiesapi.LastExchangeWhoseMoveThem},
		{"a mail that needs our reply", badge(commonapi.EmailSummaryMoveNeedsReply), out, false, activitiesapi.LastExchangeWhoseMoveUs},
		{"a mail that settles the thread", badge(commonapi.EmailSummaryMoveNone), in, false, activitiesapi.LastExchangeWhoseMoveNeither},
		{"a call we made", nil, out, false, activitiesapi.LastExchangeWhoseMoveThem},
		{"a call they made", nil, in, false, activitiesapi.LastExchangeWhoseMoveUs},
		{"a meeting", nil, "", false, activitiesapi.LastExchangeWhoseMoveNeither},
		{"our reply that left their mail owed", badge(commonapi.EmailSummaryMoveWaitingForThem), out, true, activitiesapi.LastExchangeWhoseMoveUs},
		{"our unbadged reply that left their mail owed", badge(commonapi.EmailSummaryMoveNone), out, true, activitiesapi.LastExchangeWhoseMoveUs},
		{"their mail never turns on an earlier one", badge(commonapi.EmailSummaryMoveWaitingForThem), in, true, activitiesapi.LastExchangeWhoseMoveThem},
	}
	for _, c := range cases {
		if got := WhoseMove(c.move, c.direction, c.owed); got != c.want {
			t.Errorf("%s: whose move = %s, want %s", c.name, got, c.want)
		}
	}
}
