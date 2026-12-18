// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// deliveredAs records our send of the mail and answers the delivery's id. The
// rows are written here because this package may not import the comms module.
// compose/integration and compose/bounceresend drive the same cases through the
// real send, bounce and Send again. This file adds the follow-up lane, which
// needs mail days old.
func (e *loadEnv) deliveredAs(t *testing.T, activity ids.UUID, status string, sent bool, bounce string, resentFrom *ids.UUID) ids.UUID {
	t.Helper()
	delivery := ids.NewV7()
	e.exec(t, `INSERT INTO comms_outbound (id, activity_id, user_id, provider, message_id, recipients, subject, body,
		consent_purpose, sender_kind, status, sent_at, bounced_at, bounce_kind, bounce_reason, resent_from)
		VALUES ($1, $2, $3, 'gmail', $4, '[]', 'the proposal', 'Here it is.', 'business_correspondence', 'user', $5,
		        CASE WHEN $6 THEN now() END, CASE WHEN $7 <> '' THEN now() END, NULLIF($7, ''),
		        CASE WHEN $7 <> '' THEN 'mailbox unknown' END, $8)`,
		delivery, activity, e.rep, ids.NewV7().String()+"@undelivered.test", status, sent, bounce, resentFrom)
	return delivery
}

// moveOf is the History badge's move for one mail, as the thread view reads it.
func moveOf(t *testing.T, e *loadEnv, activity ids.UUID) (crmcontracts.EmailSummaryMove, *crmcontracts.EmailDelivery) {
	t.Helper()
	tx, err := e.owner.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(context.Background()); err != nil {
			t.Fatal(err)
		}
	}()
	states, err := EmailStatesFor(e.followUpReader(), tx, []ids.UUID{activity}, clocktest.Now(t))
	if err != nil {
		t.Fatal(err)
	}
	state := states[activity]
	return state.Move, contractDelivery(state.Delivery, state.Delivery.Status != "")
}

// A mail whose send was refused or came back hard never reached them. It waits
// for no reply, on the badge or on the follow-up lane. A soft bounce and a
// confirmed send still wait.
func TestAMailThatWasNotDeliveredWaitsForNoReply(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		status, bounce   string
		sent, waits      bool
		providerAccepted bool
	}{
		"parked":                            {status: "parked"},
		"parked after the provider took it": {status: "parked", providerAccepted: true, waits: true},
		"bounced hard":                      {status: "sent", sent: true, bounce: "hard"},
		"bounced soft":                      {status: "sent", sent: true, bounce: "soft", waits: true},
		"delivered":                         {status: "sent", sent: true, waits: true},
		"on its way":                        {status: "pending", waits: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := setupLoad(t)
			s := storeAddressing(e, readerAddress)
			mail, _ := e.sentTo(t, e.customerAt(t, "customer"), "", 3*24*time.Hour)
			delivery := e.deliveredAs(t, mail, c.status, c.sent, c.bounce, nil)
			if c.providerAccepted {
				e.exec(t, `UPDATE comms_outbound SET provider_message_id = 'provider-1' WHERE id = $1`, delivery)
			}

			move, _ := moveOf(t, e, mail)
			want := crmcontracts.EmailSummaryMoveNone
			if c.waits {
				want = crmcontracts.EmailSummaryMoveWaitingForThem
			}
			if move != want || awaited(t, s, e, mail) != c.waits {
				t.Errorf("badge %q, on the lane %v; want %q and %v", move, awaited(t, s, e, mail), want, c.waits)
			}
		})
	}
}

// Once Send again delivers a repeat, the first copy reads as a sent mail and
// waits again. A repeat that is still on its way or bounced too changes nothing.
func TestADeliveredRepeatMakesTheFirstCopyWaitAgain(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	s := storeAddressing(e, readerAddress)
	mail, _ := e.sentTo(t, e.customerAt(t, "customer"), "", 3*24*time.Hour)
	first := e.deliveredAs(t, mail, "sent", true, "hard", nil)
	// The lane follows a contact's newest mail, so the repeat goes to another
	// contact and the lane still reads the first copy.
	repeat, _ := e.sentTo(t, e.customerAt(t, "customer"), "", 20*time.Hour)
	again := e.deliveredAs(t, repeat, "pending", false, "", &first)

	if move, delivery := moveOf(t, e, mail); move != crmcontracts.EmailSummaryMoveNone ||
		delivery.State != crmcontracts.EmailDeliveryStateBounced {
		t.Fatalf("with the repeat on its way the first copy reads %q, %q; want none and bounced", move, delivery.State)
	}
	e.exec(t, `UPDATE comms_outbound SET status = 'sent', sent_at = now() WHERE id = $1`, again)
	move, delivery := moveOf(t, e, mail)
	if move != crmcontracts.EmailSummaryMoveWaitingForThem || !awaited(t, s, e, mail) {
		t.Errorf("after the repeat arrived the first copy reads %q (on the lane %v); want it waiting", move, awaited(t, s, e, mail))
	}
	if delivery.State != crmcontracts.EmailDeliveryStateSent || delivery.DeliveredAt == nil || delivery.Reason != nil {
		t.Errorf("after the repeat arrived the first copy's delivery is %+v; want sent, with the repeat's instant and no reason", delivery)
	}
}

// A mail to two contacts that came back hard from one of them still reached
// the other. The contact page of the one it bounced from awaits nothing; the
// other's still waits.
func TestAHardBounceFromOneContactLeavesTheOtherWaiting(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	refused, reached := e.customerAt(t, "customer"), e.customerAt(t, "customer")
	for contact, address := range map[ids.UUID]string{refused: "gone@buyer.test", reached: "here@buyer.test"} {
		e.exec(t, `INSERT INTO contact_email (contact_id, email, email_type, is_primary, source, captured_by)
			VALUES ($1, $2, 'work', true, 'seed', 'system')`, contact, address)
	}
	mail, _ := e.sentTo(t, refused, "", 3*24*time.Hour)
	delivery := e.deliveredAs(t, mail, "sent", true, "hard", nil)
	e.exec(t, `UPDATE comms_outbound SET recipients = '["gone@buyer.test", "here@buyer.test"]',
		bounce_recipient = 'gone@buyer.test' WHERE id = $1`, delivery)

	tx, err := e.owner.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(context.Background()); err != nil {
			t.Fatal(err)
		}
	}()
	for contact, want := range map[ids.UUID]bool{refused: true, reached: false} {
		nothing, err := MailsAwaitingNothing(e.followUpReader(), tx, []ids.UUID{mail}, ids.From[ids.ContactKind](contact))
		if err != nil {
			t.Fatal(err)
		}
		if nothing[mail] != want {
			t.Errorf("contact %s awaits nothing: %v, want %v", contact, nothing[mail], want)
		}
	}
	if move, _ := moveOf(t, e, mail); move != crmcontracts.EmailSummaryMoveWaitingForThem {
		t.Errorf("the mail reads %q, want it waiting on the contact it reached", move)
	}
}

// A later send on the thread settles the earlier mail only when it reached
// them. One that came back hard asked nothing, so the earlier mail still waits.
func TestALaterSendThatBouncedLeavesTheEarlierMailWaiting(t *testing.T) {
	t.Parallel()
	for name, bounce := range map[string]string{"delivered": "", "bounced hard": "hard"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := setupLoad(t)
			s := storeAddressing(e, readerAddress)
			buyer := e.customerAt(t, "customer")
			mail, thread := e.sentTo(t, buyer, "", 4*24*time.Hour)
			later, _ := e.sentTo(t, buyer, "", 3*24*time.Hour)
			e.exec(t, `UPDATE activity SET thread_key = $1 WHERE id = $2`, thread, later)
			e.deliveredAs(t, later, "sent", true, bounce, nil)

			waits := bounce != ""
			move, _ := moveOf(t, e, mail)
			if (move == crmcontracts.EmailSummaryMoveWaitingForThem) != waits || awaited(t, s, e, mail) != waits {
				t.Errorf("the earlier mail reads %q (on the lane %v); want it waiting: %v", move, awaited(t, s, e, mail), waits)
			}
		})
	}
}
