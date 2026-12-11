// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package comms

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// sentChatReply stages and sends a Telegram reply under a connected account,
// returning the report a provider would send about it.
func (e *storeEnv) sentChatReply(t *testing.T, providerMessage string) (ids.UUID, ChatUndelivered) {
	t.Helper()
	delivery := e.stageReply(t)
	if err := e.store.RecordSent(e.ctx, delivery, connector.SendReceipt{ProviderMessageID: providerMessage}); err != nil {
		t.Fatalf("recording the send: %v", err)
	}
	var connection ids.UUID
	ctx := context.Background()
	if err := e.owner.QueryRow(ctx, `INSERT INTO capture_connection (provider, user_id, status)
		VALUES ('telegram', $1, 'connected') RETURNING id`, e.user).Scan(&connection); err != nil {
		t.Fatalf("connecting the chat account: %v", err)
	}
	e.exec(t, `UPDATE comms_outbound SET connection_id = $1 WHERE id = $2`, connection, delivery)
	return delivery, ChatUndelivered{
		Connection: connection, Provider: "telegram", ProviderMessageID: providerMessage, Recipient: channelRecipient,
	}
}

// The receipt can commit after the UPDATE found no row and before the pending
// check runs. The check then sees the message with its receipt and unmarked, and
// asks for the report again instead of dropping it.
func TestAReceiptCommittedBetweenTheTwoLookupsKeepsTheReport(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	_, report := e.sentChatReply(t, "tg-between")

	err := database.WithTx(e.ctx, e.store.db.Pool(), func(tx pgx.Tx) error {
		return receiptPendingTx(e.ctx, tx, report, channelRecipient, e.clockValue)
	})
	if !errors.Is(err, ErrChatReceiptPending) {
		t.Fatalf("a report whose message has just got its receipt = %v, want ErrChatReceiptPending", err)
	}
}

// A report for a message already marked is a repeat, and nothing waits on it.
func TestARepeatedReportForAMarkedMessageIsNotAskedForAgain(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	_, report := e.sentChatReply(t, "tg-repeat")
	report.Cause = connector.ErrRecipientUnreachable
	ctx := e.asCapturingConnector(e.user.UUID)
	if marked, err := e.store.RecordChatUndelivered(ctx, report); err != nil || !marked {
		t.Fatalf("the first report = (%v, %v), want marked", marked, err)
	}
	if marked, err := e.store.RecordChatUndelivered(ctx, report); err != nil || marked {
		t.Fatalf("the repeated report = (%v, %v), want neither marked nor asked for again", marked, err)
	}
}
