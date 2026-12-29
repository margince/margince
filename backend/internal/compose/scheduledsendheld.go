// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The cross-module edge between a scheduled message the system stopped and the
// rep who has to decide about it. activities owns the message and approvals owns
// the inbox; neither imports the other, so the edge is injected here.
//
// The card a rep sees carries the same two buttons every other card carries, and
// both do real work: Accept re-arms the message for a fresh moment, Reject
// abandons it. A card whose buttons dismissed it while the message stayed held
// would be worse than no card — it would report a decision that never happened.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// heldRetryDelay is how far ahead Accept re-arms a held message.
//
// A rep accepting a held card is saying "yes, still send this" — not choosing a
// new moment, which is what the message's own reschedule surface is for. The
// delay is short enough to feel like "shortly" and long enough that a rep who
// has just fixed a consent record is not racing the timer.
const heldRetryDelay = 15 * time.Minute

// heldScheduledSendKind is the approval kind a stopped message files under —
// its own kind rather than a send kind, because what a rep decides here is
// whether to try again or give up, not whether to send.
const heldScheduledSendKind = approvals.KindScheduledSendHeld

// heldScheduledSendTarget is the entity type the card declares.
//
// `activity`, not `scheduled_send`, and the reason is the inbox rather than the
// domain: every staged target passes an object-read floor
// (approvals/targetvisibility.go objectReadable) that asks auth.Require for a
// READ grant on the named type. There is no scheduled_send RBAC object — the
// message is governed by the activity it would become, which is also the grant
// scheduling it required — so naming one here makes every card undecidable and
// invisible: written to the table and filtered out of the surface that exists to
// show it. The message itself is named in the payload.
const heldScheduledSendTarget = "activity"

// scheduledSendHeldNotifier files a stopped message in its scheduler's inbox.
type scheduledSendHeldNotifier struct {
	approvals *approvals.Service
}

// NewScheduledSendHeldNotifier builds the seam the send path holds through.
func NewScheduledSendHeldNotifier(service *approvals.Service) scheduledSendHeldNotifier {
	return scheduledSendHeldNotifier{approvals: service}
}

// heldProposal is what the card carries: enough for a rep to recognise the
// message and know which gate refused. The body is deliberately absent — the
// card points at a message the rep can open, it is not a second copy of it.
type heldProposal struct {
	ScheduledSendID string `json:"scheduled_send_id"`
	Reason          string `json:"reason"`
	Subject         string `json:"subject"`
	ScheduledAt     string `json:"scheduled_at"`
}

// NotifyHeldInTx stages the card in the caller's transaction, so the hold and
// the card a rep acts on commit together or not at all.
//
// JoinPending, because the fire path is at-least-once: a timer waking twice for
// one message must find the existing card rather than multiply rows in somebody's
// inbox. The identity is the message, so a message held twice for two reasons
// supersedes rather than competes — the live reason is the one a rep needs, and a
// stale one beside it would only ask them to guess which stopped it.
func (n scheduledSendHeldNotifier) NotifyHeldInTx(ctx context.Context, tx pgx.Tx, in activities.HeldNotice) error {
	proposal, err := json.Marshal(heldProposal{
		ScheduledSendID: in.ScheduledSendID.String(),
		Reason:          in.Reason,
		Subject:         in.Subject,
		ScheduledAt:     in.ScheduledAt.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return fmt.Errorf("compose: describing the held message: %w", err)
	}
	identity, err := json.Marshal(map[string]string{"scheduled_send_id": in.ScheduledSendID.String()})
	if err != nil {
		return fmt.Errorf("compose: identifying the held message: %w", err)
	}
	digest := sha256.Sum256(proposal)
	_, err = n.approvals.StageOrJoinPendingInTx(ctx, tx, approvals.StageInput{
		Why:            approvals.HeadlineSaysWhy,
		Kind:           heldScheduledSendKind,
		ProposedChange: proposal,
		DiffHash:       hex.EncodeToString(digest[:]),
		TargetType:     heldScheduledSendTarget,
		Summary:        heldSummary(approvalSummaryCopyIn(ctx, tx), in),
		SystemText:     &systemtext.Message{Version: 1, Subject: systemtext.Sentence("approval.heldNotSent", systemtext.Text(in.Subject), heldReasonArgument(in.Reason))},
		JoinPending:    true,
		Identity:       identity,
	})
	return err
}

// ResolveHeldInTx withdraws the card once the message is answered: the rep
// rescheduled or cancelled it, or it was sent after a confirmed review.
// Without this a rep answers once and the card asks again.
//
// Found by the message named in the payload: the card carries no target id, for
// the reason heldScheduledSendTarget gives.
func (n scheduledSendHeldNotifier) ResolveHeldInTx(ctx context.Context, tx pgx.Tx, scheduledSendID ids.UUID, how activities.HeldResolution) error {
	pending, err := n.pendingCardsFor(ctx, tx, scheduledSendID)
	if err != nil {
		return err
	}
	for _, id := range pending {
		if _, err := n.approvals.WithdrawInTx(ctx, tx, id, heldWithdrawalReasons[how]); err != nil {
			return fmt.Errorf("compose: clearing the held message's card: %w", err)
		}
	}
	return nil
}

// heldWithdrawalReasons is the audit reason a withdrawn card records.
var heldWithdrawalReasons = map[activities.HeldResolution]string{
	activities.HeldResolvedByRep:     "the rep rescheduled or cancelled this message",
	activities.HeldResolvedBySending: "the message was sent after its review was confirmed",
}

// pendingCardsFor finds the live cards raised for one message.
func (n scheduledSendHeldNotifier) pendingCardsFor(ctx context.Context, tx pgx.Tx, scheduledSendID ids.UUID) ([]ids.ApprovalID, error) {
	rows, err := tx.Query(ctx, `
		SELECT id FROM approval
		 WHERE kind = $1 AND status = 'pending'
		   AND proposed_change->>'scheduled_send_id' = $2`,
		heldScheduledSendKind, scheduledSendID.String())
	if err != nil {
		return nil, fmt.Errorf("compose: finding the held message's card: %w", err)
	}
	defer rows.Close()
	var pending []ids.ApprovalID
	for rows.Next() {
		var id ids.ApprovalID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("compose: reading the held message's card: %w", err)
		}
		pending = append(pending, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("compose: reading the held message's cards: %w", err)
	}
	return pending, nil
}

// heldSummary is the line a rep reads at a glance. "A scheduled send was held"
// tells them nothing they can act on, so it names the message and what stopped it.
func heldSummary(said approvalSummaryCopy, in activities.HeldNotice) string {
	return fmt.Sprintf(said.heldNotSent, in.Subject, heldReasonText(said, in.Reason))
}

// heldReasonText renders a hold reason as the sentence a rep needs. The codes are
// the durable record; this is the half a human reads.
var heldReasonCodes = map[string]string{
	activities.HeldConsentWithdrawn: "approval.heldConsentWithdrawn",
	activities.HeldSenderInactive:   "approval.heldSenderInactive",
	activities.HeldPassportRevoked:  "approval.heldPassportRevoked",
	activities.HeldMissedWindow:     "approval.heldMissedWindow",
	activities.HeldTimerExhausted:   "approval.heldTimerExhausted",
	activities.HeldSendRefused:      "approval.heldSendRefused",
	activities.HeldFollowupSettled:  "approval.heldFollowupSettled",
	activities.HeldMeetingCanceled:  "approval.heldMeetingCanceled",
	activities.HeldRecipientStopped: "approval.heldRecipientStopped",
	activities.HeldRecipientReplied: "approval.heldRecipientReplied",
	activities.HeldSentByHand:       "approval.heldSentByHand",
}

func heldReasonText(said approvalSummaryCopy, reason string) string {
	if code, ok := heldReasonCodes[reason]; ok {
		return systemtext.Copy(code, said.lang)
	}
	return reason
}

func heldReasonArgument(reason string) systemtext.Argument {
	if code, ok := heldReasonCodes[reason]; ok {
		return systemtext.MessageArgument(code)
	}
	return systemtext.Text(reason)
}

var _ activities.HeldNotifier = scheduledSendHeldNotifier{}

// heldAcceptEffect is what Accept does: re-arm the message for a fresh moment.
//
// "Yes, still send this", shortly; a rep who wants a moment reschedules the
// message. The gates run again at fire, so accepting without a fix holds again.
func heldAcceptEffect(svc *approvals.Service, store *activities.Store, timer activities.ScheduleTimer, gate activities.ConsentGate, stager activities.DeliveryStager) approvals.ApprovedEffect {
	return func(ctx context.Context, approvalID ids.ApprovalID, proposedChange json.RawMessage, diffHash string) error {
		id, err := heldMessageID(proposedChange)
		if err != nil {
			return err
		}
		// Read the row for its version: reschedule is version-guarded, and the
		// hold that raised this card bumped it.
		current, err := store.GetScheduledSend(ctx, id)
		if err != nil {
			return err
		}
		// heldAcceptPrecheck asked before the decision; this asks again for
		// what changed since. A refusal here leaves the card approved and
		// owed, so a second Accept drives it again.
		if err := store.PreflightWaiting(ctx, id, gate, stager); err != nil {
			return err
		}
		// RedeemAndApply, not a bare call: the approval is consumed and the
		// message moved in ONE transaction, so a failed move leaves the card
		// unconsumed and retryable. Without it a transient error would commit
		// the decision, remove the card, and leave the message held — exactly
		// the silent stop this card exists to prevent.
		return svc.RedeemAndApply(ctx, approvalID, heldScheduledSendKind, diffHash, func(tx pgx.Tx) error {
			return store.RescheduleInTx(ctx, tx, id, activities.SendSchedule{
				At: time.Now().Add(heldRetryDelay),
				TZ: current.ScheduledTZ,
			}, current.Version, current, timer)
		})
	}
}

// heldAcceptPrecheck runs the check a new schedule passes before Accept is
// decided. A message the engine still refuses is not re-armed, and the card
// stays pending with the reason.
func heldAcceptPrecheck(store *activities.Store, gate activities.ConsentGate, stager activities.DeliveryStager) approvals.ReleasePrecheck {
	return func(ctx context.Context, staged, _ json.RawMessage) error {
		id, err := heldMessageID(staged)
		if err != nil {
			return err
		}
		return store.PreflightWaiting(ctx, id, gate, stager)
	}
}

// heldDeclineEffect is what Reject does: abandon the message. Without it the
// card would leave the inbox while the message stayed held forever.
func heldDeclineEffect(store *activities.Store) approvals.DeclinedEffect {
	return func(ctx context.Context, tx pgx.Tx, _ ids.ApprovalID, proposedChange json.RawMessage) error {
		id, err := heldMessageID(proposedChange)
		if err != nil {
			return err
		}
		// The DECISION's transaction, handed in: the rejection and the
		// cancellation commit together, so a failed cancel takes the rejection
		// with it and the rep can try again. Rejected-but-still-held is the one
		// outcome this card cannot produce.
		return store.CancelInTx(ctx, tx, id)
	}
}

// heldMessageID reads which message a card is about.
func heldMessageID(proposedChange json.RawMessage) (ids.UUID, error) {
	var proposal heldProposal
	if err := json.Unmarshal(proposedChange, &proposal); err != nil {
		return ids.UUID{}, fmt.Errorf("compose: reading the held message's card: %w", err)
	}
	id, err := ids.Parse(proposal.ScheduledSendID)
	if err != nil {
		return ids.UUID{}, fmt.Errorf("compose: the card names no readable message: %w", err)
	}
	return id, nil
}

// heldSendActors builds what the two held-card effects need: the store that owns
// the message and the timer that re-arms it. It also builds the stager the send check asks.
//
// Insert-only runner: the api enqueues and the worker runs it. A pool with no
// runner reports false, and TestEveryRegisteredEffectKind… makes that loud.
//
//nolint:ireturn // hands on the DeliveryMachinery seam NewDeliveryStager returns, whose concrete type is unexported
func heldSendActors(pool *pgxpool.Pool) (*activities.Store, scheduleTimer, DeliveryMachinery, bool) {
	if pool == nil {
		return nil, scheduleTimer{}, nil, false
	}
	inserter, err := jobs.NewInserter(pool, slog.New(slog.DiscardHandler))
	if err != nil {
		return nil, scheduleTimer{}, nil, false
	}
	return sendStore(pool, SendPath{}), NewScheduleTimer(inserter), NewDeliveryStager(pool, inserter), true
}
