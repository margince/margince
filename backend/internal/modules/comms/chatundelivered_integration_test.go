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

// chatReplyOnAccount stages a Telegram reply under a connected account and
// returns it with the report a provider would send about it.
func (e *storeEnv) chatReplyOnAccount(t *testing.T, providerMessage string) (ids.UUID, ChatUndelivered) {
	t.Helper()
	delivery := e.stageReply(t)
	var connection ids.UUID
	if err := e.owner.QueryRow(context.Background(), `INSERT INTO capture_connection (provider, user_id, status)
		VALUES ('telegram', $1, 'connected') RETURNING id`, e.user).Scan(&connection); err != nil {
		t.Fatalf("connecting the chat account: %v", err)
	}
	e.exec(t, `UPDATE comms_outbound SET connection_id = $1 WHERE id = $2`, connection, delivery)
	return delivery, ChatUndelivered{
		Connection: connection, Provider: "telegram", ProviderMessageID: providerMessage, Recipient: channelRecipient,
	}
}

// sentChatReply is chatReplyOnAccount with the send's receipt recorded.
func (e *storeEnv) sentChatReply(t *testing.T, providerMessage string) ChatUndelivered {
	t.Helper()
	delivery, report := e.chatReplyOnAccount(t, providerMessage)
	if err := e.store.RecordSent(e.ctx, delivery, connector.SendReceipt{ProviderMessageID: providerMessage}); err != nil {
		t.Fatalf("recording the send: %v", err)
	}
	return report
}

// The receipt commits on another connection after the mark found no row and
// before the pending check runs. The check sees it, so the report is asked for
// again, and the next report marks the reply.
func TestAReceiptCommittedBetweenTheTwoLookupsKeepsTheReport(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	delivery, report := e.chatReplyOnAccount(t, "tg-between")
	if err := e.store.MarkHandover(e.ctx, delivery); err != nil {
		t.Fatalf("handing the reply over: %v", err)
	}
	mark := pgx.StrictNamedArgs{"at": e.clockValue, "kind": string(connector.BounceSoft), "bounce_reason": chatUndeliveredReason}

	err := database.WithTx(e.ctx, e.store.db.Pool(), func(tx pgx.Tx) error {
		if _, err := markUndeliveredTx(e.ctx, tx, report, channelRecipient, mark); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("marking before the receipt = %v, want no row", err)
		}
		if err := e.store.RecordSent(e.ctx, delivery, connector.SendReceipt{ProviderMessageID: "tg-between"}); err != nil {
			t.Fatalf("recording the send on another connection: %v", err)
		}
		return receiptPendingTx(e.ctx, tx, report, channelRecipient, e.clockValue)
	})
	if !errors.Is(err, ErrChatReceiptPending) {
		t.Fatalf("the pending check after the receipt committed = %v, want ErrChatReceiptPending", err)
	}
	if marked, err := e.store.RecordChatUndelivered(e.asCapturingConnector(e.user.UUID), report); err != nil || !marked {
		t.Fatalf("the report sent again = (%v, %v), want marked", marked, err)
	}
}

// A reply the provider took, parked because its receipt write failed, keeps
// the provider's id. A failed report for it marks it, and the park's own
// reason stays.
func TestAFailedReportMarksAReplyParkedAfterItsReceiptFailed(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	delivery, report := e.chatReplyOnAccount(t, "tg-parked")
	if err := e.store.ParkTransmitted(e.ctx, delivery, "receipt not written", "tg-parked"); err != nil {
		t.Fatalf("parking the transmitted reply: %v", err)
	}
	if marked, err := e.store.RecordChatUndelivered(e.asCapturingConnector(e.user.UUID), report); err != nil || !marked {
		t.Fatalf("the failed report = (%v, %v), want marked", marked, err)
	}
	var status, reason string
	var bounced bool
	if err := e.owner.QueryRow(context.Background(),
		`SELECT status, reason, bounced_at IS NOT NULL FROM comms_outbound WHERE id = $1`, delivery).Scan(&status, &reason, &bounced); err != nil {
		t.Fatalf("reading the reply: %v", err)
	}
	if status != "parked" || reason != "receipt not written" || !bounced {
		t.Fatalf("the reply = (%s, %q, bounced %v), want parked with its reason and marked", status, reason, bounced)
	}
}

// A report for a message already marked is a repeat, and nothing waits on it.
func TestARepeatedReportForAMarkedMessageIsNotAskedForAgain(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	report := e.sentChatReply(t, "tg-repeat")
	report.Cause = connector.ErrRecipientUnreachable
	ctx := e.asCapturingConnector(e.user.UUID)
	if marked, err := e.store.RecordChatUndelivered(ctx, report); err != nil || !marked {
		t.Fatalf("the first report = (%v, %v), want marked", marked, err)
	}
	if marked, err := e.store.RecordChatUndelivered(ctx, report); err != nil || marked {
		t.Fatalf("the repeated report = (%v, %v), want neither marked nor asked for again", marked, err)
	}
}
