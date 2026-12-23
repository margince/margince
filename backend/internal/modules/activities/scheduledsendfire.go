// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Firing a scheduled message: the moment its alarm rings and it becomes a real
// send. Separate from the scheduling half because it answers a different
// question — not "what did the rep ask for" but "is that still true, and may it
// go now" — and because the whole of it runs inside one transaction whose shape
// is the point (ADR-0104 §3).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/heldreason"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// FireOutcome says what happened when a scheduled send came due.
type FireOutcome struct {
	// Released is the activity a successful fire produced. Zero when the
	// message was held or was no longer due to fire.
	Released crmcontracts.Activity
	// Sent reports whether this call actually transmitted anything.
	Sent bool
	// Held names why a human now has to look at it; empty when nothing was
	// held.
	Held string
	// Due is non-zero when the row's moment has MOVED and the caller should
	// wake again then instead of firing now.
	Due time.Time
	// Observed is the row version this attempt claimed under, or zero when it
	// never got as far as claiming. A caller holding the message AFTER a failed
	// attempt passes it back, so a rep who rescheduled in between is not held
	// under a decision made about the older intention.
	Observed int64
}

// FireScheduledSend sends one scheduled message, or holds it.
//
// The whole thing is ONE transaction, and that is the point rather than an
// optimization. The row is claimed FOR UPDATE, its state re-checked under that
// lock, the send written, and the row transitioned — so two timers waking for
// the same message produce one send, and a crash mid-flight leaves neither a
// sent message with a pending row nor a released row with no message.
//
// Every live gate runs again inside it, through the same prepareSend an
// immediate send calls. A message whose consent was withdrawn, whose recipient
// vanished or whose attachment was archived since it was scheduled is HELD
// here, never sent stale (ADR-0104 §2).
func (s *Store) FireScheduledSend(ctx context.Context, id ids.UUID, grace time.Duration, gate ConsentGate, stager DeliveryStager) (FireOutcome, error) {
	var out FireOutcome
	// Recorded OUTSIDE the transaction on purpose: a failed fire rolls the
	// transaction back and takes `out` with it, and the observation is exactly
	// what the caller needs afterwards to hold this row without holding a newer
	// one. It survives the rollback because it never entered it.
	var observed int64
	// deferred names a refusal discovered after the transaction had already
	// written, so the hold cannot ride inside it. Set only by the branch that
	// rolls back; empty means nothing was deferred.
	var deferred string
	// The fire keeps its claimed row while it prepares. A cancel or a move needs
	// that row, so a busy thread ends this attempt and the job tries again.
	ctx = storekit.WithoutThreadQueue(ctx)
	err := s.txRetryingLockCycles(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		out, observed, deferred = FireOutcome{}, 0, ""
		claimed, found, err := s.claimForFire(ctx, tx, id)
		if err != nil {
			return err
		}
		observed = claimed.RowVersion
		switch {
		case !found:
			// Cancelled, already released, or already held. The timer is a dumb
			// alarm and the row is the schedule, so this is the ordinary way a
			// cancelled message stops: nothing to do.
			return nil
		case claimed.ScheduledAt.After(s.now()):
			// Its moment moved later. Tell the caller when to come back.
			out.Due = claimed.ScheduledAt
			return nil
		case s.now().Sub(claimed.ScheduledAt) > grace:
			// The rep chose a MOMENT, and this is no longer it. Mail timed for
			// Monday 09:00 is wrong mail at 18:00 (ADR-0104 §6).
			out.Held = HeldMissedWindow
			return s.holdInTx(ctx, tx, id, HeldMissedWindow)
		}

		if claimed.Version == payloadVersionChannel {
			reason, contextErr := channelContextChanged(ctx, tx, claimed)
			if done, err := s.holdForContextTx(ctx, tx, id, reason, contextErr, &out); done || err != nil {
				return err
			}
			sent, err := s.fireChannelTx(ctx, tx, id, claimed, gate, stager)
			if err != nil {
				// Nothing it wrote survives the rollback, so the hold runs below
				// in its own transaction, as a refusal at staging does for mail.
				if reason, ok := holdReasonFor(err); ok {
					deferred = reason
				}
				return err
			}
			return s.finishFireTx(ctx, tx, id, sent, &out)
		}
		origin, in, err := claimed.replay()
		if err != nil {
			return err
		}
		reason, contextErr := changedScheduledContext(ctx, tx, in, origin.anchor.UUID, claimed.CreatedAt, claimed.RepliesSince)
		if done, err := s.holdForContextTx(ctx, tx, id, reason, contextErr, &out); done || err != nil {
			return err
		}
		// The row is the intent a review binds to, so a decision a human
		// recorded on it before this moment is spent by this send.
		in.ResumingIntentID = id
		prepared, err := s.PrepareSend(ctx, origin, in, gate, stager)
		if err != nil {
			// A gate refused. That is an answer about the world now, not a
			// transient fault, so retrying cannot heal it: hold for a human and
			// report the refusal for the caller to log.
			if reason, ok := holdReasonFor(err); ok {
				out.Held = reason
				return s.holdRefusalInTx(ctx, tx, id, reason, err, stager)
			}
			return err
		}
		sent, err := s.SendPreparedTx(ctx, tx, origin, prepared, stager)
		if err != nil {
			// The engine decides at STAGING, which happens after the activity
			// row is written — so this refusal cannot be held under the same
			// transaction the way PrepareSend's is. Rolling back is what makes
			// the hold honest: holding here would commit a logged "sent"
			// activity for a message nobody sent. The reason rides out on
			// `deferred` and the hold runs in its own transaction below,
			// bound to the version this attempt claimed under.
			if reason, ok := holdReasonFor(err); ok {
				deferred = reason
			}
			return err
		}
		return s.finishFireTx(ctx, tx, id, sent, &out)
	})
	if err != nil {
		if deferred != "" {
			// The send was refused about the world, and the rollback undid the
			// activity it had already written. Hold now, in a fresh
			// transaction, under the version this attempt claimed. A rep who
			// rescheduled since has made a newer decision, and the hold declines.
			// The review rides the same transaction, so it exists only when
			// this version was held.
			if holdErr := s.holdObserved(ctx, id, deferred, observed, func(tx pgx.Tx) error {
				return recordReviewForHoldTx(ctx, tx, stager, err, id)
			}); holdErr != nil {
				return FireOutcome{Observed: observed}, errors.Join(err, holdErr)
			}
			return FireOutcome{Held: deferred, Observed: observed}, nil
		}
		// The observation rides out with the error: it is the only thing the
		// caller can bind a follow-up hold to.
		return FireOutcome{Observed: observed}, err
	}
	out.Observed = observed
	return out, nil
}

// holdForContextTx holds a due message whose context changed since it was
// scheduled, and reports whether it did. A refusal of the check itself that
// is about the world holds too; any other error is returned for a retry.
func (s *Store) holdForContextTx(
	ctx context.Context, tx pgx.Tx, id ids.UUID, reason string, contextErr error, out *FireOutcome,
) (bool, error) {
	if contextErr != nil {
		held, known := holdReasonFor(contextErr)
		if !known {
			return true, contextErr
		}
		reason = held
	}
	if reason == "" {
		return false, nil
	}
	out.Held = reason
	return true, s.holdInTx(ctx, tx, id, reason)
}

// finishFireTx releases a fired row and ends a review a reschedule left live,
// since this send has answered the refusal it describes.
func (s *Store) finishFireTx(ctx context.Context, tx pgx.Tx, id ids.UUID, sent crmcontracts.Activity, out *FireOutcome) error {
	if err := s.releaseInTx(ctx, tx, id, ids.UUID(sent.Id), ScheduledStatusScheduled); err != nil {
		return err
	}
	out.Released, out.Sent = sent, true
	return s.closeReview(ctx, tx, id, ReviewOutcomeSent)
}

// HoldScheduledSend hands a pending message to a human, with the reason.
//
// The worker calls this for the refusals it discovers OUTSIDE the fire
// transaction — a scheduler whose account is gone, a timer whose attempts ran
// out. Refusals found during the fire are held inside it, under the row's own
// lock.
// observed is the row version the caller acted on. A hold is refused when the
// row has moved since: a rep who rescheduled between a failed attempt and this
// hold has made a newer decision, and stopping their fresh intention for a
// reason about the older one would undo a choice they just made.
//
// UnobservedVersion says the caller never read the row at all, so the claim
// taken here is the observation. That is only honest for a caller that refuses
// BEFORE the fire path runs — a sender whose account is already gone. A caller
// whose attempt ran and failed must pass what it saw, INCLUDING the zero it
// gets when the attempt died before claiming: zero then means "the row moved or
// I never saw it", and either way this verdict is not about the row that is
// there now. A wrongly-held row cannot be repaired by the recovery sweep, which
// reads only rows still `scheduled`, so the guard has to be right on the way in.
func (s *Store) HoldScheduledSend(ctx context.Context, id ids.UUID, reason string, observed int64) error {
	return s.holdObserved(ctx, id, reason, observed, nil)
}

// holdObserved is HoldScheduledSend with a step that runs in the hold's own
// transaction, only when the row was actually held. The fire opens its review
// there, so a declined hold opens none and a failed review undoes the hold.
func (s *Store) holdObserved(ctx context.Context, id ids.UUID, reason string, observed int64, onHeld func(pgx.Tx) error) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		claimed, found, err := s.claimForFire(ctx, tx, id)
		if err != nil {
			return err
		}
		if !found {
			// Cancelled or already finished while this was being decided.
			// Nothing to hold, and nothing wrong.
			return nil
		}
		if observed != UnobservedVersion && claimed.RowVersion != observed {
			// Somebody moved it after the attempt read it, or the attempt never
			// got far enough to see it. Either way the live row is not the one
			// this verdict was reached about. An unobserved caller holds what it
			// has just locked, which cannot race a reschedule.
			return nil
		}
		if err := s.holdInTx(ctx, tx, id, reason); err != nil || onHeld == nil {
			return err
		}
		return onHeld(tx)
	})
}

// holdRefusalInTx holds a row a gate refused and opens the review that refusal
// owes, in one transaction. Only an engine refusal carries a review; every
// other reason holds alone.
func (s *Store) holdRefusalInTx(ctx context.Context, tx pgx.Tx, id ids.UUID, reason string, refusal error, stager DeliveryStager) error {
	if err := s.holdInTx(ctx, tx, id, reason); err != nil {
		return err
	}
	return recordReviewForHoldTx(ctx, tx, stager, refusal, id)
}

// UnobservedVersion is what a caller passes to HoldScheduledSend when it has
// not read the row and cannot: a refusal reached before the fire path ever
// claims it. It is deliberately not the zero value, so a caller that had an
// attempt and lost its observation cannot reach this arm by accident — that
// caller's zero is a failed observation, and holding on it would stop whatever
// the row says now rather than what the attempt decided about.
const UnobservedVersion int64 = -1

// claimedSend is one scheduled row locked for firing.
type claimedSend struct {
	CreatedAt      time.Time
	RepliesSince   time.Time
	ScheduledBy    ids.UUID
	PendingDraftID *ids.UUID
	ScheduledAt    time.Time
	OriginKind     string
	Anchor         *ids.UUID
	OriginLinks    []byte
	// AlsoLinks are the records a reply was told to file itself under beyond
	// its anchor's. Frozen at composition because nothing at fire could work
	// out which ones the caller meant.
	AlsoLinks []byte
	Payload   []byte
	Version   int
	// RowVersion is the scheduled row's own optimistic-concurrency version, as
	// the claim saw it. A caller that acts on this row LATER, outside the claim's
	// transaction, binds to this so it cannot act on a newer intention.
	RowVersion int64
	// HeldReason is set only by the held-row read a resume makes.
	HeldReason string
}

// replay rebuilds the origin and the message this row froze.
func (c claimedSend) replay() (SendOrigin, SendEmailInput, error) {
	if c.Version == payloadVersionChannel {
		return SendOrigin{}, SendEmailInput{}, errHeldChannelReply
	}
	if c.Version != payloadVersionCurrent {
		return SendOrigin{}, SendEmailInput{}, fmt.Errorf(
			"scheduled send: frozen payload version %d, this build writes %d", c.Version, payloadVersionCurrent)
	}
	var payload scheduledPayload
	if err := json.Unmarshal(c.Payload, &payload); err != nil {
		return SendOrigin{}, SendEmailInput{}, fmt.Errorf("scheduled send: reading the frozen message: %w", err)
	}
	in, err := payload.thaw()
	if err != nil {
		return SendOrigin{}, SendEmailInput{}, err
	}
	if c.OriginKind == originKindReply {
		if c.Anchor == nil {
			return SendOrigin{}, SendEmailInput{}, errors.New("scheduled send: a reply with no anchor")
		}
		origin := FromActivity(ids.ActivityID{UUID: *c.Anchor})
		if len(c.AlsoLinks) == 0 {
			return origin, in, nil
		}
		var also []ActivityLinkInput
		if err := json.Unmarshal(c.AlsoLinks, &also); err != nil {
			return SendOrigin{}, SendEmailInput{}, fmt.Errorf(
				"scheduled send: reading the frozen added record links: %w", err)
		}
		// Re-probed at fire by resolve, like every other link on this path: a
		// record the scheduler could read when they composed may be one they
		// cannot read now, and a scheduled send runs the whole guard sequence
		// again for exactly that reason.
		return origin.AlsoFiledUnder(also), in, nil
	}
	links, err := thawOriginLinks(c.OriginLinks)
	if err != nil {
		return SendOrigin{}, SendEmailInput{}, err
	}
	return FromAccount(links), in, nil
}

// claimForFire locks one scheduled row for this transaction, or reports that
// there is nothing to fire. The lock is what makes two timers safe.
func (s *Store) claimForFire(ctx context.Context, tx pgx.Tx, id ids.UUID) (claimedSend, bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+scheduleInstantSQL+`, origin_kind, anchor_activity_id,
		       origin_links, also_links, payload, payload_version, version, created_at,
		       coalesce((payload->>'replies_reviewed_at')::timestamptz, created_at)
		  FROM scheduled_send
		 WHERE id = $1 AND status = 'scheduled'
		 FOR UPDATE`, id)
	if err != nil {
		return claimedSend{}, false, fmt.Errorf("scheduled send: claiming: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return claimedSend{}, false, fmt.Errorf("scheduled send: claiming: %w", err)
		}
		// Cancelled, already released, or already held. Not an error: the alarm
		// rang for a message that no longer wants sending.
		return claimedSend{}, false, nil
	}
	var c claimedSend
	if err := rows.Scan(&c.ScheduledAt, &c.OriginKind, &c.Anchor,
		&c.OriginLinks, &c.AlsoLinks, &c.Payload, &c.Version, &c.RowVersion, &c.CreatedAt, &c.RepliesSince); err != nil {
		return claimedSend{}, false, fmt.Errorf("scheduled send: claiming: %w", err)
	}
	return c, true, nil
}

// releaseInTx records that a waiting message reached the delivery machinery.
// The fire releases a 'scheduled' row and a resume releases a 'held' one. One
// function writes both, so the release audit row is the same either way.
//
// 'released', not 'sent': the provider has not been called yet. held_reason is
// cleared with the move, which the row's shape CHECK requires.
func (s *Store) releaseInTx(ctx context.Context, tx pgx.Tx, id, activityID ids.UUID, from string) error {
	var deliveryID ids.UUID
	if err := tx.QueryRow(ctx, `
		SELECT id FROM comms_outbound WHERE activity_id = $1`, activityID).Scan(&deliveryID); err != nil {
		return fmt.Errorf("scheduled send: finding the delivery it staged: %w", err)
	}
	// A CAS on the claimed status, so a caller that never claimed the row
	// fails instead of overwriting a cancelled message.
	tag, err := tx.Exec(ctx, `
		UPDATE scheduled_send
		   SET status = 'released', held_reason = NULL,
		       activity_id = $1, delivery_id = $2,
		       version = version + 1, updated_at = now()
		 WHERE id = $3 AND status = $4`, activityID, deliveryID, id, from)
	if err != nil {
		return fmt.Errorf("scheduled send: recording the release: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("scheduled send: %s was no longer %s when its send committed: %w", id, from, apperrors.ErrConflict)
	}
	_, err = storekit.Audit(ctx, tx, "release", "scheduled_send", id, nil, map[string]any{
		"activity_id": activityID,
		"delivery_id": deliveryID,
	})
	return err
}

// holdInTx parks a scheduled message for a human, with the reason they need to
// decide what to do about it.
func (s *Store) holdInTx(ctx context.Context, tx pgx.Tx, id ids.UUID, reason string) error {
	// Same CAS as the release above, for the same reason.
	tag, err := tx.Exec(ctx, `
		UPDATE scheduled_send
		   SET status = 'held', held_reason = $1,
		       version = version + 1, updated_at = now()
		 WHERE id = $2 AND status = 'scheduled'`, reason, id)
	if err != nil {
		return fmt.Errorf("scheduled send: holding: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("scheduled send: %s was no longer pending when it was held", id)
	}
	if err := s.notifyHeld(ctx, tx, id, reason); err != nil {
		return err
	}
	_, err = storekit.Audit(ctx, tx, "hold", "scheduled_send", id, nil, map[string]any{"reason": reason})
	return err
}

// notifyHeld puts the stopped message in front of its rep, in the SAME
// transaction as the hold: a hold that committed without its item would be a
// message that stopped and told nobody, which is the whole failure this closes.
//
// A surface with no notifier wired holds silently rather than refusing to hold.
// Refusing would leave the message pending and let a gate's refusal turn into a
// send — the one outcome worse than a quiet stop.
func (s *Store) notifyHeld(ctx context.Context, tx pgx.Tx, id ids.UUID, reason string) error {
	if s.heldNotifier == nil {
		return nil
	}
	var (
		scheduledBy ids.UUID
		payloadRaw  []byte
		scheduledAt time.Time
	)
	if err := tx.QueryRow(ctx, `
		SELECT scheduled_by, payload, `+scheduleInstantSQL+` FROM scheduled_send WHERE id = $1`,
		id).Scan(&scheduledBy, &payloadRaw, &scheduledAt); err != nil {
		return fmt.Errorf("scheduled send: reading the held message for its rep: %w", err)
	}
	var payload scheduledPayload
	if err := json.Unmarshal(payloadRaw, &payload); err != nil {
		return fmt.Errorf("scheduled send: reading the held message's subject: %w", err)
	}
	return s.heldNotifier.NotifyHeldInTx(ctx, tx, HeldNotice{
		ScheduledSendID: id,
		ScheduledBy:     scheduledBy,
		Reason:          reason,
		Subject:         payload.Subject,
		ScheduledAt:     scheduledAt,
	})
}

// holdReasonFor maps a gate's refusal to the reason a rep is shown.
//
// Only refusals about the WORLD are held: a withdrawn consent, a departed
// sender, an unreadable attachment are all answers that retrying cannot
// change. Anything else — a wiring fault, a database error — is returned so
// the job runner can retry it.
func holdReasonFor(err error) (string, bool) {
	if _, changed := errors.AsType[*changedFollowUp](err); changed {
		return HeldSendRefused, true
	}
	var notSendCapable *MailboxNotSendCapableError
	var notConnected *MailboxNotConnectedError
	if reason, ok := heldreason.Of(err); ok {
		return reason, true
	}
	switch {
	case errors.Is(err, apperrors.ErrConsentNotGranted):
		return HeldConsentWithdrawn, true
	case errors.As(err, &notSendCapable), errors.As(err, &notConnected):
		return HeldSenderInactive, true
	case errors.Is(err, apperrors.ErrPermissionDenied), errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived):
		// The scheduler lost the rights they had, or something the message
		// named is gone. Both are refusals a human has to resolve.
		return HeldSendRefused, true
	}
	return "", false
}
