// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

// A member's "known personally" mark on the send path.
// Staging and the worker's transmit must answer alike.
// The mark admits only a mail to that one contact, from the member who set it.
// It holds only for the entity that member still sends for.

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const correspondenceKey = "business_correspondence"

func (e *resolveEnv) markAs(t *testing.T, member ids.UUID, contact ids.ContactID) {
	t.Helper()
	if _, err := e.store.MarkKnownPersonally(e.seatCtx(member), contact, knownReason); err != nil {
		t.Fatalf("marking the contact: %v", err)
	}
}

// second adds a contact with its own address.
func (e *resolveEnv) second(t *testing.T, address string) ids.ContactID {
	t.Helper()
	contact := ids.New[ids.ContactKind]()
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Bob Buyer', 'manual', 'human:x')`, contact); err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO contact_email (contact_id, email, is_primary, source, captured_by)
		VALUES ($1, $2, true, 'manual', 'human:x')`, contact, address); err != nil {
		t.Fatal(err)
	}
	return contact
}

func recipientsAt(addresses ...string) []connector.Recipient {
	return connector.EmailRecipients(addresses)
}

// stageCorrespondence stages one mail as sender and answers what each recipient
// was told.
func (e *resolveEnv) stageCorrespondence(
	sender context.Context, t *testing.T, delivery ids.UUID, recipients []connector.Recipient, entity ids.UUID,
) []commsauthz.Verdict {
	t.Helper()
	var set commsauthz.DecisionSet
	if err := e.store.db.Tx(sender, func(tx pgx.Tx) error {
		var err error
		set, err = e.gate.AuthorizeStagingTx(sender, tx, delivery, commsauthz.Request{
			Recipients: recipients, LegacyPurposeKey: correspondenceKey, SendingEntity: entity, Subject: "S", Body: "b",
		})
		return err
	}); err != nil {
		t.Fatalf("staging: %v", err)
	}
	out := make([]commsauthz.Verdict, len(set.Decisions))
	for i, d := range set.Decisions {
		out[i] = d.Verdict
	}
	return out
}

func (e *resolveEnv) transmitAs(worker context.Context, t *testing.T, delivery ids.UUID, recipients []connector.Recipient) commsauthz.TransmitTicket {
	t.Helper()
	ticket, err := e.gate.AuthorizeTransmit(worker, commsauthz.TransmitRequest{
		DeliveryID: delivery, Attempt: 1, Recipients: recipients, PurposeKey: correspondenceKey, Subject: "S", Body: "b",
	})
	if err != nil {
		t.Fatalf("transmitting: %v", err)
	}
	return ticket
}

func TestAMarkedMailStagedByTheMemberTransmitsUnderTheWorker(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	e.seedPurpose(t, correspondenceKey, string(ClassBusinessCorrespondence))
	to := recipientsAt(e.address)

	unmarked := e.plantDelivery(t)
	if got := e.stageCorrespondence(e.seatCtx(e.user), t, unmarked, to, ids.Nil); got[0] == commsauthz.VerdictAllow {
		t.Fatal("without a mark the mail was allowed, so the test shows nothing")
	}

	e.markAs(t, e.user, e.contact)
	delivery := e.plantDelivery(t)
	if got := e.stageCorrespondence(e.seatCtx(e.user), t, delivery, to, ids.Nil); got[0] != commsauthz.VerdictAllow {
		t.Fatalf("staging said %q for a marked contact, want allow", got[0])
	}
	if ticket := e.transmitAs(e.dispatcherCtx(), t, delivery, to); !ticket.Allowed {
		t.Fatalf("the worker refused what staging allowed: %q", ticket.Reason)
	}
}

func TestAnotherMembersMarkDoesNotAdmitThisMembersDelivery(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	e.seedPurpose(t, correspondenceKey, string(ClassBusinessCorrespondence))
	to := recipientsAt(e.address)
	other := e.colleague(t, ids.Nil)
	e.markAs(t, other, e.contact)

	delivery := e.plantDelivery(t)
	e.stageCorrespondence(e.seatCtx(e.user), t, delivery, to, ids.Nil)
	for name, worker := range map[string]context.Context{
		"the worker":                e.dispatcherCtx(),
		"the marking member asking": e.seatCtx(other),
	} {
		if ticket := e.transmitAs(worker, t, delivery, to); ticket.Allowed {
			t.Errorf("%s: a mark by another member admitted this member's delivery", name)
		}
	}
}

func TestAMarkAdmitsOnlyAMailWithNoOtherAddressee(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	e.seedPurpose(t, correspondenceKey, string(ClassBusinessCorrespondence))
	const bobAddress = "bob@buyer.test"
	bob := e.second(t, bobAddress)
	e.markAs(t, e.user, e.contact)
	e.markAs(t, e.user, bob)
	sender := e.seatCtx(e.user)

	alone := e.stageCorrespondence(sender, t, e.plantDelivery(t), recipientsAt(e.address), ids.Nil)
	if alone[0] != commsauthz.VerdictAllow {
		t.Fatalf("a mail to the marked contact alone was %q, want allow", alone[0])
	}
	copied := recipientsAt(e.address, bobAddress)
	delivery := e.plantDelivery(t)
	for i, v := range e.stageCorrespondence(sender, t, delivery, copied, ids.Nil) {
		if v == commsauthz.VerdictAllow {
			t.Errorf("recipient %d of a mail to two marked contacts was allowed on the marks", i)
		}
	}
	if ticket := e.transmitAs(e.dispatcherCtx(), t, delivery, copied); ticket.Allowed {
		t.Error("the worker admitted a mail with two addressees on the marks")
	}
}

func TestAScheduledMailFrozenForAnEntityTheMemberLeftIsNotAdmitted(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	e.seedPurpose(t, correspondenceKey, string(ClassBusinessCorrespondence))
	to := recipientsAt(e.address)
	e.markAs(t, e.user, e.contact)
	var frozen ids.UUID
	if err := e.store.db.Tx(e.seatCtx(e.user), func(tx pgx.Tx) error {
		var err error
		frozen, err = storekit.LegalEntityOf(e.seatCtx(e.user), tx, e.user)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	if got := e.stageCorrespondence(e.seatCtx(e.user), t, e.plantDelivery(t), to, frozen); got[0] != commsauthz.VerdictAllow {
		t.Fatalf("before the move the frozen entity was %q, want allow", got[0])
	}
	branch := e.secondEntity(t)
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO legal_entity_member (legal_entity_id, user_id, assigned_by) VALUES ($1, $2, 'human:x')`,
		branch, e.user); err != nil {
		t.Fatal(err)
	}
	if got := e.stageCorrespondence(e.seatCtx(e.user), t, e.plantDelivery(t), to, frozen); got[0] == commsauthz.VerdictAllow {
		t.Error("a mail frozen for the entity the member left was admitted on their mark")
	}
}

func TestAColleagueSeesNoMarkReasonInTheMergePreview(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	target := e.second(t, "bob@buyer.test")
	e.markAs(t, e.user, e.contact)
	other := e.colleague(t, ids.Nil)

	noteFor := func(viewer context.Context) *string {
		var events []commsauthz.CarriedQualifyingEvent
		if err := e.store.db.Tx(viewer, func(tx pgx.Tx) error {
			var err error
			events, err = previewCarriedQualifyingEvents(viewer, tx, e.contact, target)
			return err
		}); err != nil {
			t.Fatalf("previewing the merge: %v", err)
		}
		if len(events) != 1 {
			t.Fatalf("the preview lists %d events, want the one mark", len(events))
		}
		return events[0].Note
	}
	if note := noteFor(e.seatCtx(e.user)); note == nil || *note != knownReason {
		t.Errorf("the member sees %v, want their own reason", note)
	}
	if note := noteFor(e.seatCtx(other)); note != nil {
		t.Errorf("a colleague sees the reason %q", *note)
	}
}
