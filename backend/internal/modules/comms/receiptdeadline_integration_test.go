// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package comms

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/noticekeys"
)

func TestAReceiptTheRelayTookIsNotOverdueWhenItsOwnReceiptWasLost(t *testing.T) {
	t.Parallel()
	for name, providerID := range map[string]string{"with the relay's id": "relay-1", "with an empty id": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := setupStore(t)
			ctx, now := e.asSendWorker(), e.clockValue
			delivery := plantControllerPayload(t, e, "", nil)
			var messageID string
			if err := e.owner.QueryRow(context.Background(), `UPDATE comms_outbound SET delivery_due_at = $2 WHERE id = $1 RETURNING message_id`,
				delivery, now.Add(-time.Hour)).Scan(&messageID); err != nil {
				t.Fatal(err)
			}
			if _, err := e.owner.Exec(context.Background(), `INSERT INTO notice (recipient_user_id, kind, subject, captured_by, dedupe_key)
				VALUES ($1, 'optout_receipt_missed', 'Receipt missed', 'system:optout_receipt', $2)`, e.user, noticekeys.OptOutReceipt(messageID)); err != nil {
				t.Fatal(err)
			}
			if overdue, err := e.store.OverdueReceiptBacklog(ctx, now); err != nil || overdue != 1 {
				t.Fatalf("%d overdue receipts while it waits (%v), want 1", overdue, err)
			}

			if err := e.store.ParkTransmitted(ctx, delivery, receiptUnrecordedReason, providerID); err != nil {
				t.Fatalf("ParkTransmitted: %v", err)
			}
			if overdue, err := e.store.OverdueReceiptBacklog(ctx, now); err != nil || overdue != 0 {
				t.Errorf("%d overdue receipts after the relay took it (%v), want none", overdue, err)
			}
			sent, err := e.store.SentReceiptsWithOpenNotice(ctx, noticekeys.OptOutReceiptPrefix)
			if err != nil || len(sent) != 1 || sent[0] != messageID {
				t.Errorf("receipts whose notice may close: %v (%v), want %s", sent, err, messageID)
			}
		})
	}
}
