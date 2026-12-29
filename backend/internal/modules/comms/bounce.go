// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

// A sent message the receiving system returned, recorded on its own row.
//
// The bounce is a later fact ABOUT a send, not a different outcome of it:
// status stays as it is, because the provider did accept and dispatch the
// message and every status reader depends on that. What changes is that the
// row now says the mail did not arrive — the one thing the status alone can
// never say.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// addressedSQL counts the distinct addresses a comms_outbound row went to.
const addressedSQL = `(SELECT count(DISTINCT lower(named.addr)) FROM jsonb_array_elements_text(
	recipients || coalesce(cc, '[]'::jsonb) || coalesce(bcc, '[]'::jsonb)) AS named(addr))`

// transmittedSQL holds for a row a delivery report can be about: the provider
// took the message, or may have and its receipt is still to be written.
var transmittedSQL = `(comms_outbound.status = 'pending' OR ` + storekit.ProviderAcceptedSQL("comms_outbound") + `)`

// bounceReasonCap bounds the stored reason. The text comes from the delivery
// report — external input — and is shown to operators, so it is kept short
// enough to read and too short to smuggle a transcript in.
const bounceReasonCap = 500

// RecordBounce marks the sent message the delivery report named. It reports
// whether a row was marked: false is a normal answer, not a fault — the
// report may name mail this installation never sent (the owner's own mail
// client shares the mailbox), or a redelivered report may name a row already
// marked. Once-only, first report wins. The row may still read 'pending':
// a delivery report proves the wire carried the message, and the receipt
// write can lose a race against the report that answers it — refusing the
// pending row would consume the report off the wire and lose the bounce for
// good. A park whose receipt was lost is markable too, because the provider
// took it. Any other parked delivery stays unmarkable.
//
// A report is written only when THREE facts line up, because everything on it
// is attacker-writable — a Message-ID is known to every recipient of the
// mail, and anyone can post a report-shaped message into a captured mailbox:
//   - the named message is a row this store sent (message_id + status),
//   - the row belongs to the mailbox owner whose capture is reporting
//     (user_id = the connector principal's user — the contact whose mailbox
//     the report actually arrived in), OR it is a CONTROLLER delivery, which
//     belongs to no seat at all: the installation's own mail — a disclosure, a
//     confirmation link — is staged with user_id NULL, so a check on user_id
//     alone can never match one. Before this arm a bounced Art. 14 disclosure
//     recorded nothing: the ledger never marked it, and the notice case it was
//     carrying sat in `queued` forever claiming a message was on its way. The
//     forgery surface does not widen, because the third check still holds —
//     the report must name an address that message actually went to, and the
//     message-id of a controller mail is derived from the token row rather
//     than guessable,
//   - the address the report says failed is one the message actually went to.
//
// A forged report failing any of the three records nothing. The three do not
// say who wrote the report, and every recipient of a message can read its
// message-id and the other addresses. So an address is stopped only when the
// message went to that one address, or the report's author was proven
// (stopIfHard). A report that clears the three but not that marks the row only.
func (s *Store) RecordBounce(ctx context.Context, report connector.BounceReport) (bool, error) {
	actor, err := storekit.Actor(ctx)
	if err != nil {
		return false, err
	}
	if actor.UserID.IsZero() {
		return false, errors.New("comms: a bounce report carries no capturing mailbox owner")
	}
	return s.markBounce(ctx, report, bounceMailbox{column: "user_id", id: actor.UserID})
}

// RecordSharedMailboxBounce is RecordBounce for a shared mailbox. It has no
// owner, and refusing its first report failed the mailbox's whole sync. So the
// named message must have gone out from this mailbox, or be controller mail.
// A member's reply as the shared mailbox carries its connection_id.
func (s *Store) RecordSharedMailboxBounce(
	ctx context.Context, report connector.BounceReport, connection ids.UUID,
) (bool, error) {
	if connection.IsZero() {
		return false, errors.New("comms: a shared mailbox bounce names no mailbox")
	}
	if _, err := storekit.Actor(ctx); err != nil {
		return false, err
	}
	return s.markBounce(ctx, report, bounceMailbox{column: "connection_id", id: connection})
}

// bounceMailbox is the mailbox a delivery report arrived in. column is the
// comms_outbound column that ties a sent row to it: user_id for a member's
// mailbox, connection_id for a shared one. It is a constant, never input.
type bounceMailbox struct {
	column string
	id     ids.UUID
}

// owns is the SQL test that a comms_outbound row belongs to this mailbox, or
// is controller mail, with the mailbox id at placeholder param.
func (m bounceMailbox) owns(param string) string {
	return "(" + m.column + " = " + param + " OR sender_kind = 'controller')"
}

func (s *Store) markBounce(ctx context.Context, report connector.BounceReport, mailbox bounceMailbox) (bool, error) {
	if report.MessageID == "" || report.Recipient == "" {
		return false, errors.New("comms: a bounce names no message or no recipient")
	}
	if report.Kind != connector.BounceHard && report.Kind != connector.BounceSoft {
		return false, fmt.Errorf("comms: unknown bounce kind %q", report.Kind)
	}
	reason := textcut.Runes(report.Reason, bounceReasonCap)

	var marked bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var id ids.UUID
		var activityID ids.ActivityID
		var addressed int
		err := tx.QueryRow(ctx, `
			UPDATE comms_outbound
			   SET bounced_at = $2, bounce_kind = $3, bounce_reason = nullif($4, ''),
			       bounce_recipient = lower($6)
			 WHERE message_id = $1 AND `+transmittedSQL+` AND bounced_at IS NULL
			   AND `+mailbox.owns("$5")+`
			   AND EXISTS (
				SELECT 1 FROM jsonb_array_elements_text(
					recipients || coalesce(cc, '[]'::jsonb) || coalesce(bcc, '[]'::jsonb)
				) AS went(addr) WHERE lower(went.addr) = lower($6))
			RETURNING id, activity_id, `+addressedSQL,
			report.MessageID, s.now().UTC(), string(report.Kind), reason,
			mailbox.id, report.Recipient).Scan(&id, &activityID, &addressed)
		if errors.Is(err, pgx.ErrNoRows) {
			// Nothing to mark. Usually a report about mail this installation
			// never sent, or a redelivery of one already marked.
			//
			// It is ALSO how a SECOND RECIPIENT of the same message arrives: the
			// row carries one bounced_at, so once the first recipient's report
			// has set it, the second matches nothing above. Their address is
			// just as dead, and tying the stop to whether the ledger still had a
			// mark to set would leave the second dead mailbox live.
			//
			// So the stop is still considered — but only behind the SAME THREE
			// CHECKS the mark is, re-asked without the bounced_at clause. Every
			// field on a report is attacker-writable, and a fallback that
			// skipped them would let anyone post a report-shaped message naming
			// any address and have this installation stop writing to it.
			return s.stopVerifiedHard(ctx, tx, report, mailbox)
		}
		if err != nil {
			return fmt.Errorf("comms: recording the bounce: %w", err)
		}
		marked = true
		if err := s.auditBounceTx(ctx, tx, activityID, report.MessageID, report.Kind, reason); err != nil {
			return err
		}

		// ONLY A HARD BOUNCE stops the address. A soft one is a full mailbox or
		// a greylisting server, and the next message may well arrive — stopping
		// on one would silence a live address because its owner went on holiday
		// with a full inbox.
		//
		// In the SAME transaction as the mark, so the stop and the failure that
		// earned it commit together, and the error is returned rather than
		// swallowed: a marked bounce whose stop silently did not land leaves the
		// address dead on the record and live to the send path, which is exactly
		// the state this exists to end. The provider redelivers reports, so
		// failing costs a retry.
		return s.stopIfHard(ctx, tx, report, id, addressed)
	})
	return marked, err
}

// auditBounceTx writes the audit row and the bounced event of one marked
// delivery, on the transaction that marked it. Mail and chat bounces both call it.
func (s *Store) auditBounceTx(
	ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, messageID string, kind connector.BounceKind, reason string,
) error {
	// The ledger's verb list is closed, and a bounce is an update to the
	// delivery's record. The evidence carries what changed.
	auditID, err := storekit.AuditEvent(ctx, tx, "update", "activity", activityID.UUID,
		map[string]any{"bounce": map[string]any{"message_id": messageID, "kind": string(kind), "reason": reason}})
	if err != nil {
		return err
	}
	err = storekit.EmitEvent(ctx, tx, auditID, activityID.UUID, eventsapi.PublicEventCommsDeliveryBounced{
		MessageId: messageID,
		Kind:      eventsapi.PublicEventCommsDeliveryBouncedKind(kind),
		Reason:    reasonPtr(reason),
	})
	if err != nil || s.partySettlement == nil {
		return err
	}
	return s.partySettlement(ctx, tx, activityID)
}

// stopVerifiedHard stops an address whose report named a message this
// installation really sent, when the ledger had no mark left to set.
//
// It re-asks the two checks that make a report trustworthy. The message is a
// row this store sent from the reporting mailbox. The address is one that
// message went to. It drops only `bounced_at IS NULL`, the clause that makes a
// second recipient's report look like nothing. Anyone can post a report-shaped
// message into a captured mailbox, so the checks stay.
func (s *Store) stopVerifiedHard(
	ctx context.Context, tx pgx.Tx, report connector.BounceReport, mailbox bounceMailbox,
) error {
	if s.bounce == nil || report.Kind != connector.BounceHard {
		return nil
	}
	var deliveryID ids.UUID
	var addressed int
	err := tx.QueryRow(ctx, `
		SELECT id, `+addressedSQL+` FROM comms_outbound
		 WHERE message_id = $1 AND `+transmittedSQL+`
		   AND `+mailbox.owns("$2")+`
		   AND EXISTS (
			SELECT 1 FROM jsonb_array_elements_text(
				recipients || coalesce(cc, '[]'::jsonb) || coalesce(bcc, '[]'::jsonb)
			) AS went(addr) WHERE lower(went.addr) = lower($3))
		 LIMIT 1`, report.MessageID, mailbox.id, report.Recipient).Scan(&deliveryID, &addressed)
	if errors.Is(err, pgx.ErrNoRows) {
		// The report names no message this installation sent to this address.
		// Nothing is stopped, which is the same silence an unverifiable report
		// has always earned.
		return nil
	}
	if err != nil {
		return fmt.Errorf("comms: verifying the bounce that named no markable row: %w", err)
	}
	return s.stopIfHard(ctx, tx, report, deliveryID, addressed)
}

// stopIfHard tells the observer that this address is permanently gone.
//
// ONLY A HARD BOUNCE stops an address. A soft one is a full mailbox or a
// greylisting server, and the next message may well arrive — stopping on one
// would silence a live address because its owner went away with a full inbox.
//
// Reached from BOTH arms of RecordBounce, which is the point. The marked arm is
// the ordinary case; the unmarked arm is a second recipient of a message whose
// row is already marked, or a report for a message this ledger cannot mark. The
// address is dead either way, and tying the stop to whether the LEDGER had a
// row left to mark would leave the second dead mailbox live.
//
// Both callers hand it a real delivery id: the marked arm the row it just
// marked, the unmarked arm the row stopVerifiedHard found and verified.
//
// A stop binds every seat and the controller's own mail, so the report must be
// one no other recipient could have written. addressed is how many distinct
// addresses the message went to. With one, the message-id has been read by no
// address but the one the report condemns. With more, any recipient can read the
// id and name another, so only a report whose author the receiving server proved
// (AuthorProven) stops an address. Any other still marks the row.
func (s *Store) stopIfHard(
	ctx context.Context, tx pgx.Tx, report connector.BounceReport, deliveryID ids.UUID, addressed int,
) error {
	if s.bounce == nil || report.Kind != connector.BounceHard {
		return nil
	}
	if addressed != 1 && !report.AuthorProven {
		return nil
	}
	return s.bounce.HardBounceTx(ctx, tx, HardBounceFact{
		Address:    strings.ToLower(report.Recipient),
		DeliveryID: deliveryID,
	})
}

// reasonPtr keeps an empty reason ABSENT from the payload rather than
// present-and-empty, matching the contract's optional field.
func reasonPtr(reason string) *string {
	if reason == "" {
		return nil
	}
	return &reason
}
