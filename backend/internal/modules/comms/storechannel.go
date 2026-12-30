// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

// The channel-shaped half of the comms_outbound seam (telegram-oa design §8.3).
// It writes the same table, into the same status machine, for the same
// dispatcher and the same retry ladder — only the columns differ, because a
// messaging channel has no RFC822 identity, no subject and no address lists.
//
// It lives beside StageTx rather than inside it: comms_outbound admits a
// mail-shaped row or a channel-shaped one and never half of each
// (comms_outbound_shape, 0155), and TWO input types is how that invariant
// reaches Go. One struct with a mode flag could name a subject and a channel
// recipient together, and the only thing left to refuse it would be the
// database — after the caller had already decided to write.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// StageChannelInput is one CHANNEL message staged for transmission — the
// channel-shaped twin of StageInput.
//
// There is deliberately no UserID field, for StageInput's reason: the human
// whose act this is comes from the authenticated principal (stagingUser), never
// from a caller-supplied value.
type StageChannelInput struct {
	ActivityID ids.ActivityID
	Provider   string
	// Recipient is the channel identity to deliver to. Only its Provider and
	// ChannelUserID are persisted — the username is display-only and mutable, so
	// a copy stored here would be stale by the time the message transmits, and
	// nothing routes on it.
	Recipient      connector.ChannelIdentity
	Body           string
	ConsentPurpose string
	// Attachments is the snapshot of what this message carries, written into the
	// SAME attachments column mail writes (0196). One column for both shapes
	// because the dispatcher reads one field: a channel-only column would be a
	// second place for the set to be missing from.
	Attachments []OutboundFile
	// ReplyTo anchors this message on one the provider already delivered; empty
	// starts an unanchored message. It shares the row's in_reply_to column with
	// mail's RFC822 anchor because both name the message being replied to, each
	// in the vocabulary of its own transport.
	ReplyTo string
	// ConnectionID is the business account's seat a reply goes out as; zero
	// sends from the workspace's own bot.
	ConnectionID ids.UUID
}

// ErrNoChannelRecipient marks a channel delivery staged with nobody to reach.
// It is refused here, where the caller is still inside the transaction that
// would have written the row, for ErrNoAddressee's reason: staged, it could only
// be refused later by a consent gate asked about nobody, and the operator would
// read "no consent" where the truth is "no recipient".
var ErrNoChannelRecipient = errors.New("comms: a channel delivery needs a recipient account id")

// ErrNoChannelBody marks a channel delivery staged with nothing to transmit.
// A messaging provider refuses a text-less message, so a staged one can only
// spend the whole retry ladder discovering that and then park under a reason
// about the transport rather than about the message. Whitespace counts as
// nothing: it is what an accidental send leaves in the composer.
var ErrNoChannelBody = errors.New("comms: a channel delivery needs a message body")

// StageChannelTx records one channel delivery inside the caller's transaction,
// so the delivery and the activity it reports on commit together.
//
// The mail columns are named EXPLICITLY as NULL rather than left out. cc and
// references_chain still carry the mail shape's DEFAULT of an empty JSON array
// (0136), so omitting them would write a mail default onto a channel row and the
// shape constraint would refuse it; naming all five also makes the row's shape
// readable at the one place it is written.
func (s *Store) StageChannelTx(ctx context.Context, tx pgx.Tx, in StageChannelInput) (ids.UUID, error) {
	userID, err := stagingUser(ctx)
	if err != nil {
		return ids.UUID{}, err
	}
	if in.Recipient.ChannelUserID == "" {
		return ids.UUID{}, ErrNoChannelRecipient
	}
	if strings.TrimSpace(in.Body) == "" {
		return ids.UUID{}, ErrNoChannelBody
	}
	files, err := json.Marshal(orEmptyFiles(in.Attachments))
	if err != nil {
		return ids.UUID{}, fmt.Errorf("comms: encoding the attachment snapshot: %w", err)
	}
	id := ids.NewV7()
	if _, err := tx.Exec(ctx, `
		INSERT INTO comms_outbound
		  (id, activity_id, user_id, provider, channel_user_id, channel_account_scope,
		   body, consent_purpose, in_reply_to,
		   message_id, recipients, cc, subject, references_chain,
		   status, created_at, attachments, connection_id)
		VALUES (@id, @activity, @user, @provider, @recipient, @scope,
		        @body, @purpose, NULLIF(@reply_to, ''),
		        NULL, NULL, NULL, NULL, NULL,
		        'pending', @created, @files, @connection)`,
		pgx.StrictNamedArgs{
			"id": id, "activity": in.ActivityID, "user": userID, "provider": in.Provider,
			"recipient": in.Recipient.ChannelUserID, "scope": in.Recipient.AccountScope, "body": in.Body, "purpose": in.ConsentPurpose,
			"reply_to": in.ReplyTo, "created": s.now().UTC(), "files": files, "connection": nullableID(in.ConnectionID),
		}); err != nil {
		return ids.UUID{}, fmt.Errorf("comms: staging channel delivery: %w", err)
	}
	return id, nil
}

// ParkTransmitted closes a delivery whose message the provider ALREADY accepted
// and whose receipt could not be written, keeping the provider's message id on
// the row.
//
// A transport whose retries cannot discover a prior send cannot record that
// receipt later. This park is the last chance to write down that the message went.
// IMAP and the installation's own mail are such transports.
//
// The id is the whole reason this is not Park. Once the receipt write failed,
// nothing else in this installation holds the identity the provider filed the
// message under, and nothing can go and ask for it. Parked without it, the send
// log would carry a message the recipient is holding with no way to point at it.
// An empty id is stored as given, because null means the provider took nothing.
//
// It runs DETACHED from the caller's context for commitReceipt's reason, one
// step further along: the message is out, this is the second attempt to write
// that fact down, and a job deadline expiring must not be what turns it into no
// record at all.
//
// The provider took the message, so what waits on the send settles as after
// RecordSent. No identity is reconciled: these transports report no new one.
func (s *Store) ParkTransmitted(ctx context.Context, id ids.UUID, reason, providerMessageID string) error {
	parked, err := s.commitTransmittedPark(ctx, id, reason, providerMessageID)
	if err != nil {
		return err
	}
	s.settleAccepted(ctx, parked)
	return nil
}

func (s *Store) commitTransmittedPark(ctx context.Context, id ids.UUID, reason, providerMessageID string) (sentReceipt, error) {
	ctx, cancel := detachedWrite(ctx)
	defer cancel()
	parked := sentReceipt{sentAt: s.now().UTC()}
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			UPDATE comms_outbound
			   SET status = 'parked', party_admission_pending = true, reason = $2, provider_message_id = $3
			 WHERE id = $1 AND status = 'pending'
			RETURNING activity_id, coalesce(message_id, ''), `+sentAsAccountSQL, id, reason, providerMessageID).Scan(&parked.activity, &parked.staged, &parked.asAccount)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return sentReceipt{}, ErrTerminal
	}
	if err != nil {
		return sentReceipt{}, fmt.Errorf("comms: updating delivery: %w", err)
	}
	return parked, nil
}

// MarkInFlight records — DURABLY, before anything reaches the provider — that
// this delivery is about to be transmitted through a seam whose retries cannot
// detect a prior send (design §8.4).
//
// The ordering is the entire guarantee. Marked afterwards, a worker that died
// mid-send would leave a row that looks untried, the job would be redelivered,
// and Telegram — which has no idempotency key and no prior-send lookup — would
// deliver a second copy with nothing able to notice. Marked first, the next
// attempt can see that the outcome was never learned and stop.
//
// It is not a status and not a claim. An in-flight status would make River's
// redelivery skip mail too, and so disable the connector's retransmission check
// in the crash it exists for.
//
// Guarded on status = 'pending' like every other transition here: a stale
// attempt that lost a race to one which already closed the row reports
// ErrTerminal rather than marking a finished delivery live again.
//
// The same write stamps the handover marker: a send in flight has begun its handover.
func (s *Store) MarkInFlight(ctx context.Context, id ids.UUID) error {
	return s.update(ctx, `
		UPDATE comms_outbound SET inflight_at = $2, handover_at = $2
		 WHERE id = $1 AND status = 'pending'`, id, s.now().UTC())
}

// MarkHandover records, committed before the provider call, that the message
// may leave from here on. A sender's cancel is refused while it stands.
func (s *Store) MarkHandover(ctx context.Context, id ids.UUID) error {
	return s.update(ctx, `
		UPDATE comms_outbound SET handover_at = $2
		 WHERE id = $1 AND status = 'pending'`, id, s.now().UTC())
}

// ClearHandover retracts the handover marker once the provider's answer to
// this attempt proves the message did not leave (provesNothingLeft).
func (s *Store) ClearHandover(ctx context.Context, id ids.UUID) error {
	return s.update(ctx, `
		UPDATE comms_outbound SET handover_at = NULL
		 WHERE id = $1 AND status = 'pending'`, id)
}

// ClearInFlight retracts the marker, and its caller is the one place that may:
// a DEFINITE answer from the provider, which proves the message did not go.
// Anything less — a timeout, a reset, a response that could not be read — leaves
// the marker standing, because that is the whole fact it exists to carry.
//
// It ignores the row's shape. Clearing does nothing where the seam never set
// the marker, so the send path needs no branch on provider class.
func (s *Store) ClearInFlight(ctx context.Context, id ids.UUID) error {
	return s.update(ctx, `
		UPDATE comms_outbound SET inflight_at = NULL
		 WHERE id = $1 AND status = 'pending'`, id)
}
