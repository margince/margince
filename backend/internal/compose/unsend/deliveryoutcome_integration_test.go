// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package unsend_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func (f fixture) eraseTheBuyer(t *testing.T) {
	t.Helper()
	buyer := ids.MustParse(f.e.WsScalar(t, `SELECT contact_id::text FROM contact_email WHERE email = $1`, buyerAddress))
	eraser := privacy.NewEraser(compose.InstallationDB(f.e.Pool)).WithEdgeInvalidator(search.RecomputeEdgesForActivities)
	if err := eraser.EraseContact(f.e.Admin(), buyer, "art-17"); err != nil {
		t.Fatalf("erasing the buyer: %v", err)
	}
	if got := f.e.WsScalar(t, `SELECT (reason IS NULL)::text FROM comms_outbound`); got != "true" {
		t.Fatal("the erasure left the delivery's reason, so this proves nothing about a scrubbed one")
	}
}

// lists reports whether the filtered list holds the fixture's message.
func (f fixture) lists(t *testing.T, filter activities.ScheduledSendFilter) bool {
	t.Helper()
	rows, err := f.svc.Sends.ListScheduledSends(f.rep, filter)
	if err != nil {
		t.Fatalf("listing with %+v: %v", filter, err)
	}
	return f.among(rows)
}

func (f fixture) among(rows []activities.ScheduledSend) bool {
	for _, row := range rows {
		if row.ID == f.scheduled {
			return true
		}
	}
	return false
}

func TestAStoppedMessageReadsStoppedBySenderEvenAfterAnErasure(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if _, err := f.svc.CancelSending(f.rep, f.scheduled); err != nil {
		t.Fatalf("CancelSending: %v", err)
	}
	if row := f.read(t); row.DeliveryStatus != "stopped_by_sender" || row.CanSendAgain {
		t.Errorf("the stopped message reads %q, send again %v, want stopped_by_sender and no Send again", row.DeliveryStatus, row.CanSendAgain)
	}
	f.eraseTheBuyer(t)
	if row := f.read(t); row.DeliveryStatus != "stopped_by_sender" {
		t.Errorf("after the erasure it reads %q, want stopped_by_sender", row.DeliveryStatus)
	}
}

func TestAMessageTheProviderTookWithoutARecordedReceiptReadsSent(t *testing.T) {
	t.Parallel()
	// A provider may accept a message and answer with no id of its own.
	for name, providerID := range map[string]string{"numbered": "4711", "unnumbered": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			delivery := ids.MustParse(f.e.WsScalar(t, `SELECT id::text FROM comms_outbound`))
			worker := compose.SendWorkerContext(context.Background(), f.e.WS)
			if err := compose.NewMailDeliveryStore(f.e.Pool, nil).ParkTransmitted(worker, delivery, "receipt not written", providerID); err != nil {
				t.Fatalf("ParkTransmitted: %v", err)
			}
			f.assertSentWithoutAMoment(t)
			f.assertTheSavedCopyWaitsForAReply(t)
			f.eraseTheBuyer(t)
			f.assertSentWithoutAMoment(t)
		})
	}
}

func (f fixture) assertSentWithoutAMoment(t *testing.T) {
	t.Helper()
	row := f.read(t)
	if row.Status != activities.ScheduledStatusSent || row.DeliveryStatus != "sent" || row.SentAt != nil || row.CanSendAgain {
		t.Errorf("the message reads %q %q, sent at %v, send again %v, want sent and sent, no moment and no Send again",
			row.Status, row.DeliveryStatus, row.SentAt, row.CanSendAgain)
	}
	if !f.lists(t, activities.ScheduledSendFilter{Status: activities.ScheduledStatusSent}) {
		t.Error("the sent filter leaves the message out")
	}
	if f.lists(t, activities.ScheduledSendFilter{OpenOnly: true}) {
		t.Error("the open list still holds the message")
	}
	history, _, err := f.svc.Sends.ScheduledSendHistory(f.rep, nil, nil)
	if err != nil {
		t.Fatalf("reading the history: %v", err)
	}
	if !f.among(history) {
		t.Error("the history leaves the message out")
	}
}

func (f fixture) assertTheSavedCopyWaitsForAReply(t *testing.T) {
	t.Helper()
	mail := f.read(t).ActivityID
	buyer := ids.MustParse(f.e.WsScalar(t, `SELECT contact_id::text FROM contact_email WHERE email = $1`, buyerAddress))
	if err := database.WithTx(f.rep, f.e.Pool, func(tx pgx.Tx) error {
		states, err := activities.EmailStatesFor(f.rep, tx, []ids.UUID{mail}, clocktest.Now(t))
		if err != nil {
			return err
		}
		if move := states[mail].Move; move != commonapi.EmailSummaryMoveWaitingForThem {
			t.Errorf("the saved copy's move is %q, want it waiting for them", move)
		}
		nothing, err := activities.MailsAwaitingNothing(f.rep, tx, []ids.UUID{mail}, ids.From[ids.ContactKind](buyer))
		if nothing[mail] {
			t.Error("the saved copy reads as a mail that never reached the buyer")
		}
		return err
	}); err != nil {
		t.Fatalf("reading what the saved copy waits for: %v", err)
	}
}

// discardedThenSentByHand gives up on the message, discards it, and matches the
// copy its author then sent by hand.
func discardedThenSentByHand(t *testing.T) (f fixture, delivery ids.UUID) {
	t.Helper()
	var mailbox ids.UUID
	f = newFixtureSentFrom(t, func(e *integration.Env) ids.UUID {
		mailbox = seedSendingMailbox(t, e, "rep@example.test")
		return mailbox
	})
	delivery = ids.MustParse(f.e.WsScalar(t, `SELECT id::text FROM comms_outbound`))
	f.e.WsExec(t, `UPDATE comms_outbound SET connection_id = $2 WHERE id = $1`, delivery, mailbox)
	worker := compose.SendWorkerContext(context.Background(), f.e.WS)
	if err := compose.NewMailDeliveryStore(f.e.Pool, nil).Park(worker, delivery, "the retry ladder is exhausted after 5 attempts"); err != nil {
		t.Fatalf("Park: %v", err)
	}
	if err := f.svc.Sends.CancelScheduledSend(f.rep, f.scheduled); err != nil {
		t.Fatalf("discarding the failed message: %v", err)
	}
	if err := database.WithTx(f.rep, f.e.Pool, func(tx pgx.Tx) error {
		sentCopy := comms.HandSentCopy{Seat: f.e.Rep1, Connection: mailbox, Activity: f.anchor, Provider: "gmail", To: []string{buyerAddress}}
		var created time.Time
		if err := tx.QueryRow(f.rep, `SELECT subject, created_at FROM comms_outbound WHERE id = $1`, delivery).Scan(&sentCopy.Subject, &created); err != nil {
			return err
		}
		sentCopy.SentAt = created.Add(time.Minute)
		return f.svc.Deliveries.AdoptHandSentTx(f.rep, tx, sentCopy)
	}); err != nil {
		t.Fatalf("matching the hand-sent copy: %v", err)
	}
	return f, delivery
}

func TestADiscardedMessageItsAuthorSentByHandNeverReadsStoppedBySender(t *testing.T) {
	t.Parallel()
	f, _ := discardedThenSentByHand(t)
	if row := f.read(t); row.Status != activities.ScheduledStatusCancelled || row.DeliveryStatus != "sent_by_hand" {
		t.Errorf("the message reads %q %q, want cancelled and sent_by_hand", row.Status, row.DeliveryStatus)
	}
	f.eraseTheBuyer(t)
	if row := f.read(t); row.DeliveryStatus != "privacy_stopped" {
		t.Errorf("after the erasure it reads %q, want privacy_stopped", row.DeliveryStatus)
	}
}

func TestADiscardedMessageSentAnywayReadsSent(t *testing.T) {
	t.Parallel()
	f, delivery := discardedThenSentByHand(t)
	if err := f.svc.RetryHandSent(f.rep, ids.From[ids.ActivityKind](f.read(t).ActivityID)); err != nil {
		t.Fatalf("sending it anyway: %v", err)
	}
	if row := f.read(t); row.Status != activities.ScheduledStatusCancelled || row.DeliveryStatus != "in_progress" {
		t.Fatalf("the resumed message reads %q %q, want cancelled and in progress", row.Status, row.DeliveryStatus)
	}
	worker := compose.SendWorkerContext(context.Background(), f.e.WS)
	if err := compose.NewMailDeliveryStore(f.e.Pool, nil).RecordSent(worker, delivery, connector.SendReceipt{ProviderMessageID: "4711"}); err != nil {
		t.Fatalf("RecordSent: %v", err)
	}
	if row := f.read(t); row.Status != activities.ScheduledStatusSent || row.DeliveryStatus != "sent" || row.SentAt == nil {
		t.Errorf("the message reads %q %q, sent at %v, want sent with its moment", row.Status, row.DeliveryStatus, row.SentAt)
	}
	if !f.lists(t, activities.ScheduledSendFilter{Status: activities.ScheduledStatusSent}) {
		t.Error("the sent filter leaves the message out")
	}
	if f.lists(t, activities.ScheduledSendFilter{Status: activities.ScheduledStatusCancelled}) {
		t.Error("the cancelled filter still holds the message")
	}
	if err := f.svc.Sends.CancelScheduledSend(f.rep, f.scheduled); !errors.Is(err, apperrors.ErrVersionSkew) {
		t.Errorf("discarding a sent message = %v, want the version refusal", err)
	}
	if _, err := f.svc.CancelSending(f.rep, f.scheduled); !errors.Is(err, activities.ErrSendNotWaiting) {
		t.Errorf("CancelSending on a sent message = %v, want the not-waiting refusal", err)
	}
}
