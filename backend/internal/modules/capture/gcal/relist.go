// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gcal

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// maxListedEvents bounds the ids one full list is remembered by. A list past it
// retires nothing, since its word on what is gone would be incomplete.
const maxListedEvents = 200_000

// listing is the event ids a full list named.
type listing struct {
	ids        []string
	incomplete bool
	over       bool
}

func (l *listing) add(events [][]byte) {
	for _, raw := range events {
		var ev struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &ev); err != nil || ev.ID == "" {
			l.incomplete = true
			continue
		}
		if len(l.ids) == maxListedEvents {
			l.over = true
			return
		}
		l.ids = append(l.ids, ev.ID)
	}
}

// retireUnlisted hands a complete, settled listing's event ids to the sink,
// which retires the stored meetings between from and until that it left out.
// One event whose id will not read makes the listing incomplete. Then nothing
// is retired, and settled is false so the re-list stays due. A listing too
// large to remember is settled, so it is not taken again on every pull.
func retireUnlisted(ctx context.Context, sink connector.Sink, listed *listing, from, until time.Time) (settled bool, err error) {
	retirer, ok := sink.(connector.UnlistedMeetingRetirer)
	if !ok {
		return true, nil
	}
	if listed.over {
		slog.WarnContext(ctx, "calendar list too large to retire unlisted meetings from", "provider", connectorName)
		return true, nil
	}
	if listed.incomplete {
		return false, nil
	}
	return true, retirer.RetireUnlistedMeetings(ctx, connectorName, listed.ids, from, until)
}
