// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// MeetingDeliveryArgs carries no tenant data; each pass resolves the installation.
type MeetingDeliveryArgs struct{}

// Kind names the declared periodic delivery job.
func (MeetingDeliveryArgs) Kind() string { return "meeting_delivery" }

// InsertOpts uses the job catalog’s retry and queue policy.
func (MeetingDeliveryArgs) InsertOpts() river.InsertOpts {
	return *jobs.QueuedAs[MeetingDeliveryArgs](&river.InsertOpts{MaxAttempts: 1, UniqueOpts: river.UniqueOpts{ByState: activeSweepStates}})
}

type meetingDeliveryWorker struct {
	pool      *pgxpool.Pool
	registry  *capture.Registry
	vault     keyvault.Vault
	origin    SendOrigin
	reminders *scheduledSendWorker
}

func (w *meetingDeliveryWorker) Work(ctx context.Context, _ *river.Job[MeetingDeliveryArgs]) error {
	pass := principal.SystemActing(ctx, "meeting_delivery")
	store := w.deliveryStore()
	deliveryErr := store.DeliverInvitations(pass)
	reconcileErr := store.ReconcileInvitations(pass)
	return jobs.FaultContext(pass, errors.Join(deliveryErr, reconcileErr, w.remind(pass, store)))
}

// deliveryStore is the one store both the periodic sweep and a wake deliver
// through, so a woken pass sends what the sweep would.
func (w *meetingDeliveryWorker) deliveryStore() *activities.Store {
	store := activities.NewStore(InstallationDB(w.pool))
	return store.WithClock(time.Now).WithMeetingVault(w.vault).WithPublicBaseURL(w.origin.PublicBaseURL).WithRuntimeEnvironment(w.origin.Environment).
		WithWorkingHours(workingHoursResolver(w.pool)).WithSchedulingCalendar(newSchedulingCalendar(w.pool, w.registry)).
		WithInvitationAttention(invitationAttention{pool: w.pool}).WithBookedCopyFolder(foldBookedCopy(store))
}

func addMeetingDeliveryJob(reg *jobRegistry, pool *pgxpool.Pool, cfg JobRunnerConfig) []*river.PeriodicJob {
	if cfg.GmailRegistry == nil {
		return nil
	}
	reminders := newScheduledSendWorker(pool, cfg.SendDelivery, cfg.SendBlob, cfg.SendOrigin, cfg.DisabledCoreFeatures...)
	reminders.store = reminders.store.WithSendAuthority(workerMailAuthority(cfg.SendRegistry, cfg.Extensions))
	delivery := &meetingDeliveryWorker{pool: pool, registry: cfg.GmailRegistry, vault: cfg.ControllerVault, origin: cfg.SendOrigin, reminders: reminders}
	addDeclaredWorker[MeetingDeliveryArgs](reg, delivery)
	addDeclaredWorker[MeetingDeliveryWakeArgs](reg, meetingDeliveryWakeWorker{delivery: delivery})
	return periodicFor(cfg, MeetingDeliveryArgs{})
}

func (w *meetingDeliveryWorker) remind(ctx context.Context, store *activities.Store) error {
	due, err := store.DueMeetingReminders(ctx)
	if err != nil {
		return err
	}
	var faults []error
	for _, reminder := range due {
		fireCtx, refused, err := w.reminders.fireAs(ctx, schedulerOf{UserID: reminder.Host.UUID, Kind: "human"})
		if err != nil {
			faults = append(faults, err)
			continue
		}
		if refused != "" {
			if err := store.RefuseMeetingReminder(ctx, reminder); err != nil {
				faults = append(faults, err)
			}
			continue
		}
		sender := w.reminders.store.WithClock(time.Now).WithWorkingHours(workingHoursResolver(w.pool)).WithMeetingVault(w.vault).WithSchedulingCalendar(newSchedulingCalendar(w.pool, w.registry)).WithInvitationAttention(invitationAttention{pool: w.pool})
		err = sender.SendMeetingReminder(fireCtx, reminder.ID, w.reminders.consent, w.reminders.delivery)
		if err := reminderFault(err, func() error { return store.RefuseMeetingReminder(ctx, reminder) }); err != nil {
			faults = append(faults, err)
		}
	}
	return errors.Join(faults...)
}

// reminderFault is what one reminder's send leaves the pass to answer for. A
// host who may no longer send settles the reminder as unavailable, as a refused
// fireAs does. The host is told, and the reminder is no longer due. No retry
// changes it, so the pass counts no fault for it. Only a refusal it could not
// record stays a fault.
func reminderFault(sendErr error, refuse func() error) error {
	if !errors.Is(sendErr, apperrors.ErrPermissionDenied) {
		return sendErr
	}
	if err := refuse(); err != nil {
		return errors.Join(sendErr, err)
	}
	return nil
}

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

// EnqueueMeetingDeliveryWake queues the wake pass for one invitation write. A
// version keys each pass, so a running sweep never swallows it.
func EnqueueMeetingDeliveryWake(runner *jobs.Runner) func(context.Context, ids.UUID, int64) error {
	return func(ctx context.Context, invitation ids.UUID, version int64) error {
		return runner.Enqueue(ctx, MeetingDeliveryWakeArgs{InvitationID: invitation.String(), Version: version},
			&river.InsertOpts{MaxAttempts: sweptJobMaxAttempts, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: activeSweepStates}})
	}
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
