// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
)

// A public booking says the contact booked. Any other meeting with the
// contact says a meeting is booked, which is all that is known.
func TestAMeetingReceiptDoesNotSayTheContactBookedIt(t *testing.T) {
	written := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		changed activities.TaskCompletion
		want    string
	}{
		"a public booking": {
			activities.TaskCompletion{Evidence: "booking", Contact: "Lena Kunde", WrittenAt: written},
			"Done because Lena Kunde booked a meeting for 2026-11-21",
		},
		"any other meeting": {
			activities.TaskCompletion{Evidence: "meeting", Contact: "Lena Kunde", WrittenAt: written},
			"Done because a meeting with Lena Kunde is booked",
		},
		"another meeting with an unreadable contact": {
			activities.TaskCompletion{Evidence: "meeting", WrittenAt: written},
			"Done because a meeting with the contact is booked",
		},
	} {
		if got := TaskReceiptReason(context.Background(), c.changed); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
