// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingwake

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type wake struct {
	invitation ids.UUID
	version    int64
}

func TestOnlyAnInvitationStillOwedToItsCalendarWakesDelivery(t *testing.T) {
	t.Parallel()
	var woken []wake
	trigger := New(func(_ context.Context, invitation ids.UUID, version int64) error {
		woken = append(woken, wake{invitation, version})
		return nil
	})
	invitation := ids.NewV7()
	for _, tc := range []struct {
		status string
		wakes  bool
	}{
		{"pending", true},
		{"rescheduling", true},
		{"canceling", true},
		{"confirmed", false},
		{"canceled", false},
		{"needs_attention", false},
		{"erased", false},
	} {
		woken = nil
		payload, err := json.Marshal(map[string]any{"status": tc.status, "version": 7})
		if err != nil {
			t.Fatal(err)
		}
		env := events.Envelope{Type: "meeting_invitation.updated", Entity: events.EntityRef{Type: "activity", ID: invitation}, Payload: payload}
		if err := trigger.HandleEvent(context.Background(), env); err != nil {
			t.Fatalf("%s: %v", tc.status, err)
		}
		want := 0
		if tc.wakes {
			want = 1
		}
		if len(woken) != want || (want == 1 && woken[0] != (wake{invitation, 7})) {
			t.Fatalf("%s woke %v, want %d wake of %s at version 7", tc.status, woken, want, invitation)
		}
	}
}

func TestAnUnreadablePayloadIsAnErrorNotASilentSkip(t *testing.T) {
	t.Parallel()
	trigger := New(func(context.Context, ids.UUID, int64) error {
		t.Fatal("an unreadable payload must not wake delivery")
		return nil
	})
	err := trigger.HandleEvent(context.Background(), events.Envelope{Type: "meeting_invitation.updated", Payload: json.RawMessage(`{"status":`)})
	if err == nil {
		t.Fatal("want an error for a payload that does not parse")
	}
}
