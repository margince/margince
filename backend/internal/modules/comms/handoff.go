// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ProviderHandoffBudget leaves time for a waiting stop to commit within the
// HTTP response deadline. Credential refresh and receipt reads use the job budget.
const ProviderHandoffBudget = 20 * time.Second

type handoffDisposition struct {
	outcome Outcome
	wait    time.Duration
	cause   error
}

func (e *handoffDisposition) Error() string { return "comms: provider handoff was not authorized" }
func (e *handoffDisposition) Unwrap() error { return e.cause }

func (d *Dispatcher) handToProvider(ctx context.Context, del Delivery, seam sendSeam, issued commsauthz.TransmitTicket, files []connector.OutboundFile) (connector.SendReceipt, Outcome, time.Duration, error) {
	receipt, err := seam.transmit(ctx, files, func(wire context.Context, send func(context.Context) (connector.SendReceipt, error)) (connector.SendReceipt, error) {
		receipt, outcome, wait, err := d.authorizedHandoff(wire, del, seam, issued, send)
		if outcome != outcomeUndecided {
			return receipt, &handoffDisposition{outcome: outcome, wait: wait, cause: err}
		}
		return receipt, err
	})
	if stopped, ok := errors.AsType[*handoffDisposition](err); ok {
		return receipt, stopped.outcome, stopped.wait, stopped.cause
	}
	return receipt, outcomeUndecided, 0, err
}

// Release precedes classification and receipt writers: a provider failure may
// itself record a stop, and must not wait on its own permit.
func (d *Dispatcher) authorizedHandoff(ctx context.Context, del Delivery, seam sendSeam, issued commsauthz.TransmitTicket, send func(context.Context) (connector.SendReceipt, error)) (connector.SendReceipt, Outcome, time.Duration, error) {
	var receipt connector.SendReceipt
	bounded, cancel := context.WithTimeout(ctx, ProviderHandoffBudget)
	defer cancel()
	permit, err := d.consent.AcquireTransmitPermit(bounded, transmitRequestFor(del), issued)
	if err != nil {
		outcome, wait, err := d.retry(ctx, del.ID, err)
		return receipt, outcome, wait, err
	}
	if permit == nil {
		outcome, wait, err := d.postpone(ctx, del.ID, "A communication check is finishing; this message will be checked again.", time.Second)
		return receipt, outcome, wait, err
	}
	defer permit.Close(ctx)
	// A sender's cancel commits under this same lease. An attempt loaded before
	// it must not hand a withdrawn message to the provider.
	pending, err := d.store.StillPending(bounded, del.ID)
	if err != nil {
		outcome, wait, err := d.retry(ctx, del.ID, err)
		return receipt, outcome, wait, err
	}
	if !pending {
		return receipt, OutcomeSkipped, 0, nil
	}
	if outcome, wait, err := d.gateRecheckedTicket(bounded, del, issued, permit.Ticket()); outcome != outcomeUndecided || err != nil {
		return receipt, outcome, wait, err
	}
	if err := permit.Ready(bounded); err != nil {
		outcome, wait, err := d.retry(ctx, del.ID, err)
		return receipt, outcome, wait, err
	}
	if outcome, wait, err := d.recheckBeforeWire(bounded, del, seam); outcome != outcomeUndecided {
		return receipt, outcome, wait, err
	}
	if outcome, wait, err := d.guardAtMostOnce(bounded, del, seam); outcome != outcomeUndecided || err != nil {
		return receipt, outcome, wait, err
	}
	receipt, err = send(bounded)
	if health := permit.Ready(bounded); health != nil {
		if bounded.Err() == nil {
			slog.WarnContext(ctx, "provider handoff could not confirm its stop-ordering lease", "delivery_id", del.ID, "err", health)
		}
		if err != nil {
			err = errors.Join(err, connector.ErrSendOutcomeUnknown, health)
		}
	}
	if err != nil && bounded.Err() != nil {
		err = errors.Join(err, connector.ErrSendOutcomeUnknown)
	}
	if provesNothingLeft(err) {
		d.retractHandover(ctx, del)
	}
	return receipt, outcomeUndecided, 0, err
}

// provesNothingLeft reports whether the provider's answer to the wire call
// proves the message did not leave. Any other failure may follow a request the
// provider already accepted. Then the handover marker stays, Cancel stays
// refused, and a retry's prior-send lookup settles it.
func provesNothingLeft(err error) bool {
	if err == nil || errors.Is(err, connector.ErrSendOutcomeUnknown) {
		return false
	}
	return errors.Is(err, connector.ErrAuthRejected) ||
		errors.Is(err, connector.ErrRateLimited) ||
		errors.Is(err, connector.ErrRecipientUnreachable) ||
		errors.Is(err, connector.ErrFilesNotCarried)
}

// retractHandover clears the marker this attempt set. A failed write only
// refuses a cancel that was safe. So it is logged, and the provider's answer
// still decides the disposition.
func (d *Dispatcher) retractHandover(ctx context.Context, del Delivery) {
	if err := d.store.ClearHandover(ctx, del.ID); err != nil && !errors.Is(err, ErrTerminal) {
		slog.ErrorContext(ctx, "comms: a refused send's handover marker could not be cleared; its sender cannot cancel it",
			"delivery_id", del.ID, "err", err)
	}
}

// recheckBeforeWire is the last question before the wire. It asks again whether
// the sender's seat is still live. Then it asks whether the seat may still use
// a mailbox it does not own. The earlier seat gate ran before
// consent, attachment reads and pacing. An admin's deactivation can commit in
// that time. A refusal parks the delivery. Any other failure retries.
func (d *Dispatcher) recheckBeforeWire(ctx context.Context, del Delivery, seam sendSeam) (Outcome, time.Duration, error) {
	if profileFor(del).requiresLiveSeat {
		if outcome, wait, err := d.gateSeat(ctx, del); outcome != outcomeUndecided {
			return outcome, wait, err
		}
	}
	if seam.recheck == nil {
		return outcomeUndecided, 0, nil
	}
	err := seam.recheck(ctx)
	switch {
	case err == nil:
		return outcomeUndecided, 0, nil
	case errors.Is(err, ErrNotMailboxReader):
		return d.park(ctx, del.ID, notMailboxReaderReason)
	default:
		return d.retry(ctx, del.ID, err)
	}
}
