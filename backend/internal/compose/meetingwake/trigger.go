// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package meetingwake starts calendar delivery the moment a booking, move or
// cancel commits, rather than at the next tick of the periodic sweep.
package meetingwake

import (
	"context"
	"encoding/json"
	"fmt"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Enqueue queues one delivery pass for an invitation at the version a write
// left. Compose owns the job kind, so it hands this in.
type Enqueue func(ctx context.Context, invitation ids.UUID, version int64) error

// Trigger is the cg:meeting-delivery-wake consumer.
type Trigger struct {
	enqueue Enqueue
}

// New builds the consumer over compose's wake enqueue.
func New(enqueue Enqueue) *Trigger {
	return &Trigger{enqueue: enqueue}
}

// HandleEvent wakes delivery for an invitation still owed to its calendar.
// A settled status needs nothing: the pass that settled it already ran.
func (t *Trigger) HandleEvent(ctx context.Context, env events.Envelope) error {
	if !events.MeetingDeliveryWakeTypes.Has(env.Type) {
		return nil
	}
	var payload eventsapi.InternalEventMeetingInvitationUpdated
	if err := json.Unmarshal(env.Payload, &payload); err != nil {
		return fmt.Errorf("meeting delivery wake: read %s payload: %w", env.Type, err)
	}
	if !activities.InvitationAwaitsCalendar(payload.Status) {
		return nil
	}
	return t.enqueue(ctx, env.Entity.ID, payload.Version)
}
