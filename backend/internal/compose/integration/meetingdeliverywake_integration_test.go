// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/meetingwake"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAnInvitationOwedToItsCalendarWakesOneDeliveryPassPerVersion(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	runner, err := jobs.NewInserter(e.Pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	wake := meetingwake.New(compose.EnqueueMeetingDeliveryWake(runner))
	invitation := ids.NewV7()
	updated := func(status string, version int64) events.Envelope {
		t.Helper()
		payload, err := json.Marshal(eventsapi.InternalEventMeetingInvitationUpdated{Status: status, Version: version})
		if err != nil {
			t.Fatal(err)
		}
		return events.Envelope{Type: "meeting_invitation.updated", Entity: events.EntityRef{Type: "activity", ID: invitation}, Payload: payload}
	}
	wakes := func() int {
		t.Helper()
		var count int
		if err := e.DB().Tx(e.Admin(), func(tx pgx.Tx) error {
			return tx.QueryRow(e.Admin(), `SELECT count(*) FROM river_job WHERE kind='meeting_delivery_wake' AND args->>'invitation_id'=$1`, invitation.String()).Scan(&count)
		}); err != nil {
			t.Fatal(err)
		}
		return count
	}
	for _, settled := range []events.Envelope{updated("confirmed", 2), updated("canceled", 4), updated("needs_attention", 2), {Type: "activity.updated", Entity: events.EntityRef{ID: invitation}}} {
		if err := wake.HandleEvent(e.Admin(), settled); err != nil {
			t.Fatal(err)
		}
	}
	if got := wakes(); got != 0 {
		t.Fatalf("a settled invitation woke %d delivery passes, want none", got)
	}
	for _, owed := range []events.Envelope{updated("pending", 1), updated("pending", 1), updated("canceling", 3)} {
		if err := wake.HandleEvent(e.Admin(), owed); err != nil {
			t.Fatal(err)
		}
	}
	if got := wakes(); got != 2 {
		t.Fatalf("booking then cancelling woke %d passes, want one per version (2)", got)
	}
}
