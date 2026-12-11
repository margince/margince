// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"errors"
	"fmt"
	"strings"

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
// whether a row was marked; a second report for one message marks nothing.
// The report must name the business account, provider message id and recipient
// of one sent row. Status stays sent, and no address is stopped.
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
		var activityID ids.ActivityID
		err := tx.QueryRow(ctx, `
			UPDATE comms_outbound
			   SET bounced_at = @at, bounce_kind = @kind, bounce_reason = @bounce_reason, bounce_recipient = @recipient
			 WHERE connection_id = @connection AND provider = @provider AND provider_message_id = @provider_message
			   AND ltrim(channel_user_id, '+') = @recipient
			   AND status IN ('pending', 'sent') AND bounced_at IS NULL
			RETURNING activity_id`, pgx.StrictNamedArgs{
			"at": s.now().UTC(), "kind": string(kind), "bounce_reason": reason, "recipient": recipient,
			"connection": report.Connection, "provider": report.Provider, "provider_message": report.ProviderMessageID,
		}).Scan(&activityID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("comms: recording the undelivered chat message: %w", err)
		}
		marked = true
		return auditBounceTx(ctx, tx, activityID, report.ProviderMessageID, kind, reason)
	})
	return marked, err
}
