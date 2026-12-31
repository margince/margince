// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package standingline

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
)

func TestAnAudienceChangeAsksForACheck(t *testing.T) {
	trigger := NewTrigger(nil, nil, nil, slog.New(slog.DiscardHandler))
	for name, tc := range map[string]struct {
		changed eventsapi.PublicEventActivityChangedFields
		want    bool
	}{
		"opened":       {changed: eventsapi.PublicEventActivityChangedFields{Audience: new(eventsapi.Workspace)}, want: true},
		"limited":      {changed: eventsapi.PublicEventActivityChangedFields{Audience: new(eventsapi.Participants)}, want: true},
		"another edit": {},
	} {
		t.Run(name, func(t *testing.T) {
			payload, err := json.Marshal(eventsapi.PublicEventActivityUpdated{ChangedFields: tc.changed})
			if err != nil {
				t.Fatal(err)
			}
			if got := trigger.moves(context.Background(), events.Envelope{Type: activityUpdated, Payload: payload}); got != tc.want {
				t.Errorf("moves = %v, want %v", got, tc.want)
			}
		})
	}
}
