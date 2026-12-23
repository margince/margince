// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package conversationlinks

// Who a reply is addressed to, resolved from a real thread.
//
// The defect this is written against is the one an address resolver makes and
// a greeting resolver cannot: on an OUTBOUND message the `from` participant is
// US, so a rank that simply prefers `from` answers with our own address and
// mails the message straight back to the sender. The greeting beside it can
// afford that mistake — it produces a slightly wrong salutation. An address
// cannot.

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// seedReplyThread writes one activity with the participants a test names.
type replyParty struct {
	role    string
	address string
	contact *ids.UUID
	// ours marks a participant as one of this installation's own users, which
	// is what activity_participant.user_id records and what tells "the contact
	// we are answering" apart from "the colleague who sent it".
	ours bool
}

func seedReplyThread(t *testing.T, e *recordfixture.Env, direction string, parties ...replyParty) ids.ActivityID {
	t.Helper()
	owner := testworkspace.OwnerConn(t)
	activity := testworkspace.SeedIDRow(t, owner, `
		INSERT INTO activity (id, kind, direction, subject, occurred_at, source, captured_by)
		VALUES ($1, 'email', '`+direction+`', 'Kickoff', now(), 'test', 'human:seed')`)
	for _, p := range parties {
		var userID *ids.UUID
		if p.ours {
			id := e.Rep1
			userID = &id
		}
		e.WsExec(t, `
			INSERT INTO activity_participant (id, activity_id, role, contact_id, user_id, address)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			ids.NewV7(), activity, p.role, p.contact, userID, p.address)
	}
	return ids.From[ids.ActivityKind](activity)
}

func TestAReplyIsAddressedToTheCounterpartyWhoWroteIn(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	anchor := seedReplyThread(t, e, "inbound",
		replyParty{role: "from", address: "anna@example.com"},
		replyParty{role: "to", address: "rep@ourcompany.test", ours: true},
	)

	got, err := e.Activities.ReplyAddressFor(e.Admin(), anchor, nil)
	if err != nil {
		t.Fatalf("ReplyAddressFor → %v, want the counterparty's address", err)
	}
	if got != "anna@example.com" {
		t.Errorf("reply address = %q, want the sender we are answering", got)
	}
}

// The case a `from`-first rank gets wrong. On our own outbound message the
// sender is us, and the contact to answer is the ADDRESSEE.
func TestAReplyToOurOwnOutboundGoesToTheAddresseeNotOurselves(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	anchor := seedReplyThread(t, e, "outbound",
		replyParty{role: "from", address: "rep@ourcompany.test", ours: true},
		replyParty{role: "to", address: "anna@example.com"},
	)

	got, err := e.Activities.ReplyAddressFor(e.Admin(), anchor, nil)
	if err != nil {
		t.Fatalf("ReplyAddressFor → %v, want the addressee", err)
	}
	if got == "rep@ourcompany.test" {
		t.Fatal("the reply was addressed to our own sender — this message would have gone back to the contact who wrote it")
	}
	if got != "anna@example.com" {
		t.Errorf("reply address = %q, want the counterparty %q", got, "anna@example.com")
	}
}

// A participant recorded by identity alone falls back to the contact's PRIMARY
// email, and "primary" has to mean the flag rather than whichever row the
// planner emitted first. A contact with a personal address on file and a work
// one marked primary must be answered at work.
func TestAParticipantWithNoAddressFallsBackToThePrimaryEmail(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	contact := e.SeedContact(t, "Anna Weber", nil)
	// Inserted with the NON-primary first, so a query that ignores the flag
	// returns this one on insertion order and the test fails loudly.
	e.WsExec(t, `
		INSERT INTO contact_email (contact_id, email, is_primary, position, source, captured_by)
		VALUES ($1, 'anna.private@example.com', false, 0, 'test', 'human:seed')`, contact)
	e.WsExec(t, `
		INSERT INTO contact_email (contact_id, email, is_primary, position, source, captured_by)
		VALUES ($1, 'anna@work.example.com', true, 1, 'test', 'human:seed')`, contact)

	anchor := seedReplyThread(t, e, "inbound",
		replyParty{role: "from", contact: &contact},
	)

	got, err := e.Activities.ReplyAddressFor(e.Admin(), anchor, nil)
	if err != nil {
		t.Fatalf("ReplyAddressFor → %v, want the primary email", err)
	}
	if got != "anna@work.example.com" {
		t.Errorf("reply address = %q, want the primary %q — an unordered pick sends business mail to whichever address sorted first", got, "anna@work.example.com")
	}
}

// A thread with nobody on it but us has no counterparty, and the honest answer
// is a refusal an operator can act on — not an empty string that reaches the
// send and arrives there as "no recipients", which reads as a different bug.
func TestAThreadWithNoCounterpartyRefusesRatherThanGuessing(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	anchor := seedReplyThread(t, e, "outbound",
		replyParty{role: "from", address: "rep@ourcompany.test", ours: true},
	)

	_, err := e.Activities.ReplyAddressFor(e.Admin(), anchor, nil)
	var refusal *activities.NoReplyAddressError
	if !errors.As(err, &refusal) {
		t.Fatalf("ReplyAddressFor → %v, want NoReplyAddressError", err)
	}
	field, code, _ := refusal.FieldFault()
	if field != "to" || code != "no_reply_address" {
		t.Errorf("field fault = (%q, %q), want it to point at the addressee an operator must fix", field, code)
	}
}
