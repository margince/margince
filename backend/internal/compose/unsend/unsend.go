// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package unsend is "Try again now" and "Cancel sending" on a fired message
// whose delivery has not reached the provider. The message belongs to
// activities and the delivery to comms. The lease that keeps a cancel from
// racing an attempt belongs to consent, and the queued attempt to the job
// runner. None of them may import another, so compose assembles the one
// transaction that touches all four.
package unsend

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// DeliveryJobs moves the queued attempt of one delivery. RunNowTx and CancelTx
// report whether an attempt was queued: a running attempt is neither.
type DeliveryJobs interface {
	RunNowTx(ctx context.Context, tx pgx.Tx, delivery ids.UUID) (bool, error)
	CancelTx(ctx context.Context, tx pgx.Tx, delivery ids.UUID) (bool, error)
	RunningTx(ctx context.Context, tx pgx.Tx, delivery ids.UUID) (bool, error)
	EnqueueTx(ctx context.Context, tx pgx.Tx, delivery ids.UUID) error
}

// TransmitLeases takes the lease a provider handover holds for a delivery.
type TransmitLeases interface {
	TryHoldTransmitLease(ctx context.Context, delivery ids.UUID) (release func(context.Context), held bool, err error)
}

// Service stops or hurries the delivery of a fired message.
type Service struct {
	Sends      *activities.Store
	Deliveries *comms.Store
	Leases     TransmitLeases
	Jobs       DeliveryJobs
	DB         *database.DB
}

// RetryNow moves the delivery's queued attempt to run now. It queues no second
// attempt, and the attempt passes the same send checks as any other.
func (s Service) RetryNow(ctx context.Context, id ids.UUID) (activities.ScheduledSend, error) {
	err := s.DB.Tx(ctx, func(tx pgx.Tx) error {
		delivery, err := s.Sends.WaitingDeliveryTx(ctx, tx, id)
		if err != nil {
			return err
		}
		return runAttemptNow(ctx, tx, s.Jobs, delivery)
	})
	if err != nil {
		return activities.ScheduledSend{}, err
	}
	return s.Sends.GetScheduledSend(ctx, id)
}

// runAttemptNow runs a waiting delivery's next attempt at once. A delivery whose
// job the runner discarded while it still waits has no attempt left to move,
// so it gets a new one. A running attempt is the retry, and nothing is queued.
func runAttemptNow(ctx context.Context, tx pgx.Tx, jobs DeliveryJobs, delivery ids.UUID) error {
	moved, err := jobs.RunNowTx(ctx, tx, delivery)
	if err != nil || moved {
		return err
	}
	running, err := jobs.RunningTx(ctx, tx, delivery)
	if err != nil {
		return err
	}
	if running {
		return activities.ErrAttemptRunning
	}
	return jobs.EnqueueTx(ctx, tx, delivery)
}

// CancelSending stops a delivery no attempt has handed to the provider. It
// takes the transmit lease first, so an attempt cannot start the handover
// between the check and the write. A held lease means an attempt is handing the
// message over now, and the cancel is refused.
func (s Service) CancelSending(ctx context.Context, id ids.UUID) (activities.ScheduledSend, error) {
	current, err := s.Sends.GetScheduledSend(ctx, id)
	if err != nil {
		return activities.ScheduledSend{}, err
	}
	if current.Status != activities.ScheduledStatusReleased || current.CurrentDeliveryID.IsZero() {
		return activities.ScheduledSend{}, activities.ErrSendNotWaiting
	}
	draft, err := s.Sends.PrepareWithdrawal(ctx, current)
	if err != nil {
		return activities.ScheduledSend{}, err
	}
	release, held, err := s.Leases.TryHoldTransmitLease(ctx, current.CurrentDeliveryID)
	if err != nil {
		return activities.ScheduledSend{}, fmt.Errorf("stopping a delivery: taking its transmit lease: %w", err)
	}
	if !held {
		return activities.ScheduledSend{}, activities.ErrSendOnItsWay
	}
	defer release(ctx)
	leased := current.CurrentDeliveryID
	// Mail captured from the recipient locks their contact row before this mail,
	// and archiving the mail locks the two the other way round.
	err = storekit.RetryLockCycles(ctx, func() error {
		return s.DB.Tx(ctx, func(tx pgx.Tx) error {
			return s.Sends.WithdrawUndeliveredTx(ctx, tx, draft, func(ctx context.Context, tx pgx.Tx, delivery ids.UUID) error {
				// "Send again" may have replaced the delivery since the lease was
				// taken. The lease covers only the one it names.
				if delivery != leased {
					return apperrors.ErrVersionSkew
				}
				return s.stop(ctx, tx, delivery)
			})
		})
	})
	if err != nil {
		return activities.ScheduledSend{}, err
	}
	return s.Sends.GetScheduledSend(ctx, id)
}

// stop parks the delivery and cancels its queued attempt. An attempt that is
// already running finds the delivery closed under the lease and does nothing.
func (s Service) stop(ctx context.Context, tx pgx.Tx, delivery ids.UUID) error {
	if _, err := s.Deliveries.StopBySenderTx(ctx, tx, delivery); err != nil {
		if errors.Is(err, comms.ErrTerminal) {
			return activities.ErrSendOnItsWay
		}
		return err
	}
	if _, err := s.Jobs.CancelTx(ctx, tx, delivery); err != nil {
		return err
	}
	return nil
}

// Handlers is the transport for the two verbs.
type Handlers struct{ Unsend *Service }

// RetryScheduledSendDelivery runs a fired message's delivery attempt now.
func (h Handlers) RetryScheduledSendDelivery(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if h.Unsend == nil {
		httperr.NotImplemented(w, r, "RetryScheduledSendDelivery")
		return
	}
	row, err := h.Unsend.RetryNow(r.Context(), ids.UUID(id))
	if err != nil {
		httperr.Write(w, r, fmt.Errorf("trying a delivery again now: %w", err))
		return
	}
	httperr.WriteJSON(w, http.StatusOK, activities.ScheduledSendResponse(row))
}

// CancelScheduledSendDelivery stops a fired message that has not reached the provider.
func (h Handlers) CancelScheduledSendDelivery(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if h.Unsend == nil {
		httperr.NotImplemented(w, r, "CancelScheduledSendDelivery")
		return
	}
	row, err := h.Unsend.CancelSending(r.Context(), ids.UUID(id))
	if err != nil {
		httperr.Write(w, r, fmt.Errorf("stopping a delivery: %w", err))
		return
	}
	httperr.WriteJSON(w, http.StatusOK, activities.ScheduledSendResponse(row))
}
