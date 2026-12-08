// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/riverqueue/river"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// MeetingDeliveryWakeArgs starts a delivery pass for one invitation write. The
// pass claims whatever is due, so the worker reads neither field. Version keys
// uniqueness, so a cancel right after a booking gets its own pass. A key of the
// invitation alone would coalesce into the pass still running.
type MeetingDeliveryWakeArgs struct {
	InvitationID string `json:"invitation_id"`
	Version      int64  `json:"version"`
}

// Kind is the stable job identifier River persists in river_job.
func (MeetingDeliveryWakeArgs) Kind() string { return "meeting_delivery_wake" }

// MeetingDeliveryWake turns an invitation write that left work for the
// calendar into a delivery pass now, rather than at the next sweep tick.
type MeetingDeliveryWake struct {
	enqueue *jobs.Runner
}

// NewMeetingDeliveryWake builds the consumer over the worker's job inserter.
func NewMeetingDeliveryWake(enqueue *jobs.Runner) *MeetingDeliveryWake {
	return &MeetingDeliveryWake{enqueue: enqueue}
}

// HandleEvent enqueues a wake for an invitation still owed to its calendar.
// A settled status needs nothing: the pass that settled it already ran.
func (w *MeetingDeliveryWake) HandleEvent(ctx context.Context, env events.Envelope) error {
	if !events.MeetingDeliveryWakeTypes.Has(env.Type) {
		return nil
	}
	var payload crmcontracts.InternalEventMeetingInvitationUpdated
	if err := json.Unmarshal(env.Payload, &payload); err != nil {
		return fmt.Errorf("meeting delivery wake: read %s payload: %w", env.Type, err)
	}
	if !activities.InvitationAwaitsCalendar(payload.Status) {
		return nil
	}
	return w.enqueue.Enqueue(ctx, MeetingDeliveryWakeArgs{InvitationID: env.Entity.ID.String(), Version: payload.Version},
		&river.InsertOpts{MaxAttempts: sweptJobMaxAttempts, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: activeSweepStates}})
}

// meetingDeliveryWakeWorker runs the sweep's delivery step alone: reconcile
// and reminders keep their own cadence, and a wake must not wait on them.
type meetingDeliveryWakeWorker struct {
	delivery *meetingDeliveryWorker
}

func (w meetingDeliveryWakeWorker) Work(ctx context.Context, _ *river.Job[MeetingDeliveryWakeArgs]) error {
	pass := principal.SystemActing(ctx, "meeting_delivery")
	return jobs.FaultContext(pass, w.delivery.deliveryStore().DeliverInvitations(pass))
}
