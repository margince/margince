// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ChatUndelivered is a messaging provider's report, after it accepted a chat
// message, that the message did not reach its reader.
type ChatUndelivered struct {
	// Connection is the business account the report arrived for.
	Connection ids.UUID
	Provider   string
	// ProviderMessageID is the number the provider gave the message when it
	// accepted it.
	ProviderMessageID string
	// Recipient is the customer's id on the network the report names.
	Recipient string
	// Cause is the connector error the provider's code maps to.
	Cause error
}

// chatUndeliveredReason is the reason of a failure the provider named no
// refusal for. It cannot say whether a second try would arrive.
const chatUndeliveredReason = "the messaging provider accepted this message and later reported it could not deliver it. " +
	"Check the conversation, then send again or reach them another way"

// RecordChatUndelivered marks the chat message the report names as bounced,
// with the reason a refused send of the same cause parks with. It reports
// whether a row was marked. It must name one transmitted row's account,
// message id and recipient. Status stays as it is, and no address is stopped.
// bounce_recipient stays empty: channel_user_id names the customer, and
// erasure clears that alone.
func (s *Store) RecordChatUndelivered(ctx context.Context, report ChatUndelivered) (bool, error) {
	if _, err := storekit.Actor(ctx); err != nil {
		return false, err
	}
	if report.Connection.IsZero() || report.Provider == "" || report.ProviderMessageID == "" || report.Recipient == "" {
		return false, errors.New("comms: a chat delivery report names no account, message or recipient")
	}
	reason, refused := recipientRefusalReason(report.Cause, report.Provider)
	if !refused {
		reason = chatUndeliveredReason
	}
	kind := connector.BounceSoft
	if errors.Is(report.Cause, connector.ErrRecipientUnreachable) && !errors.Is(report.Cause, connector.ErrRecipientNotAllowed) {
		kind = connector.BounceHard
	}
	recipient := strings.TrimPrefix(report.Recipient, "+")
	var marked bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		activityID, err := markUndeliveredTx(ctx, tx, report, recipient, pgx.StrictNamedArgs{
			"at": s.now().UTC(), "kind": string(kind), "bounce_reason": reason,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return receiptPendingTx(ctx, tx, report, recipient, s.now().UTC())
		}
		if err != nil {
			return err
		}
		marked = true
		return s.auditBounceTx(ctx, tx, activityID, report.ProviderMessageID, kind, reason)
	})
	return marked, err
}

// transmittedSQL holds for the statuses a mail bounce marks, plus a park after
// the receipt write failed: ParkTransmitted keeps the provider's id on it.
const transmittedSQL = `status IN ('pending', 'sent', 'parked')`

// markUndeliveredTx sets the bounce mark on the row the report names and
// returns its activity, or pgx.ErrNoRows when no unmarked row matches.
func markUndeliveredTx(ctx context.Context, tx pgx.Tx, report ChatUndelivered, recipient string, mark pgx.StrictNamedArgs) (ids.ActivityID, error) {
	var activityID ids.ActivityID
	err := tx.QueryRow(ctx, `
		UPDATE comms_outbound
		   SET bounced_at = @at, bounce_kind = @kind, bounce_reason = @bounce_reason
		 WHERE connection_id = @connection AND provider = @chat_provider AND provider_message_id = @provider_message
		   AND ltrim(channel_user_id, '+') = @recipient AND `+transmittedSQL+` AND bounced_at IS NULL
		RETURNING activity_id`, report.matching(recipient, mark)).Scan(&activityID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return activityID, fmt.Errorf("comms: recording the undelivered chat message: %w", err)
	}
	return activityID, err
}

// matching adds the keys that name the report's row to a statement's own
// arguments, so the mark and the pending check match the same row.
func (r ChatUndelivered) matching(recipient string, args pgx.StrictNamedArgs) pgx.StrictNamedArgs {
	args["connection"] = r.Connection
	args["chat_provider"] = r.Provider
	args["provider_message"] = r.ProviderMessageID
	args["recipient"] = recipient
	return args
}

// ErrChatReceiptPending is a failed report that came during a reply's
// handover, before its receipt was written. The receiver answers it with a
// retryable failure, so the provider reports it again.
var ErrChatReceiptPending = errors.New("comms: a chat delivery report came before its reply's send was recorded; it is reported again")

// receiptPendingWindow bounds how long an unmatched report waits for a
// receipt. A receipt lands moments after the provider answers. A handover
// older than this is a send whose answer was lost, and no report waits on it.
const receiptPendingWindow = 10 * time.Minute

// receiptPendingTx returns ErrChatReceiptPending when a reply to the recipient
// on this account was handed over within the window and has no receipt yet.
// It also does when the reported message now has its receipt: the receipt
// committed after the UPDATE's snapshot, and one statement sees both cases.
func receiptPendingTx(ctx context.Context, tx pgx.Tx, report ChatUndelivered, recipient string, now time.Time) error {
	var pending bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM comms_outbound
		 WHERE connection_id = @connection AND provider = @chat_provider AND ltrim(channel_user_id, '+') = @recipient
		   AND status = 'pending' AND provider_message_id IS NULL AND handover_at > @since)
		    OR EXISTS (SELECT 1 FROM comms_outbound
		 WHERE connection_id = @connection AND provider = @chat_provider AND provider_message_id = @provider_message
		   AND ltrim(channel_user_id, '+') = @recipient AND `+transmittedSQL+` AND bounced_at IS NULL)`,
		report.matching(recipient, pgx.StrictNamedArgs{"since": now.Add(-receiptPendingWindow)})).Scan(&pending)
	if err != nil {
		return fmt.Errorf("comms: looking for a reply in flight: %w", err)
	}
	if pending {
		return ErrChatReceiptPending
	}
	return nil
}
