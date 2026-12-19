// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// A seat's OTHER addresses, through the production sink.
//
// The connector decides direction by comparing the From header against the one
// address the grant was made for, so a message sent from an alias arrives
// looking like inbound mail from a stranger — and the creation ladder then
// decides whether to mint a record for the mailbox owner. These prove the sink
// corrects that, and that a seat's claim binds their own mail only.

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// ownerAlias is the founder's own private domain in these fixtures — the shape
// that actually produced a contact record: a second address the same contact
// reads, on a domain the workspace never registered as its own.
const (
	ownerAlias       = "lars@private.example"
	ownerAliasDomain = "private.example"
)

// declareIdentity records one of the acting seat's own addresses through the
// real store, so the fixture exercises the gate the product ships rather than
// a row hand-inserted in a shape no writer produces.
func declareIdentity(t *testing.T, e *testworkspace.TwoTeams, user ids.UUID, kind, value string) {
	t.Helper()
	store := capturemod.NewOwnerIdentityStore(e.DB())
	if _, err := store.Add(seatContext(user), kind, value); err != nil {
		t.Fatalf("declaring %s %q: %v", kind, value, err)
	}
}

// seatContext is one human seat, which is all declaring your own address takes.
func seatContext(user ids.UUID) context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user,
		SeatType: principal.SeatFull,
	})
}

func TestMailAmongTheOwnersOwnAddressesLeavesNoRow(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync
	declareIdentity(t, e, e.Rep1, capturemod.IdentityKindAddress, ownerAlias)

	// Both legs: the owner writing to their own alias, and the alias writing
	// back. The second is the one that used to mint a contact — it reads as
	// inbound mail from a stranger, because the connector knows one address.
	sync(t,
		email(captureOwner, "", ownerAlias, "self1@myco.example", ""),
		email(ownerAlias, "Lars Private", captureOwner, "self2@private.example", "self1@myco.example"),
	)

	if n := countRows(t, e, `
		SELECT count(*) FROM contact p JOIN contact_email pe ON pe.contact_id = p.id
		WHERE pe.email = '`+ownerAlias+`'`); n != 0 {
		t.Errorf("%d contact(s) for the owner's own alias, want 0 — an alias is not a contact", n)
	}
	if n := countRows(t, e, `SELECT count(*) FROM activity WHERE kind = 'email'`); n != 0 {
		t.Errorf("%d activity row(s) for mail among the owner's own addresses, want 0 — "+
			"one contact talking to themselves is not correspondence the CRM was asked to hold", n)
	}
}

func TestAnOwnersAliasCopiedOnACustomerThreadStillCapturesTheCustomer(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync
	declareIdentity(t, e, e.Rep1, capturemod.IdentityKindAddress, ownerAlias)

	// The alias is a party, and a customer is too. The message is external and
	// the customer is who the ladder is about — the alias must not stand in for
	// them, and must not be minted beside them.
	sync(t, emailCC("alice@acme.example", "Alice Example", captureOwner,
		ownerAlias, "cc1@acme.example"))

	if n := countRows(t, e, `SELECT count(*) FROM activity WHERE kind = 'email'`); n != 1 {
		t.Fatalf("%d activity row(s), want 1 — a message naming a customer is not internal", n)
	}
	if n := countRows(t, e, `
		SELECT count(*) FROM contact p JOIN contact_email pe ON pe.contact_id = p.id
		WHERE pe.email = '`+ownerAlias+`'`); n != 0 {
		t.Errorf("%d contact(s) for the owner's alias, want 0", n)
	}
}

func TestAnOwnersOwnDomainCoversTheAddressesOnIt(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync
	// A domain claim, not an address claim: a founder reads several addresses
	// on their own domain and cannot list them one by one.
	declareIdentity(t, e, e.Rep1, capturemod.IdentityKindDomain, ownerAliasDomain)

	sync(t, email("family@"+ownerAliasDomain, "Family", captureOwner, "dom1@private.example", ""))

	if n := countRows(t, e, `SELECT count(*) FROM activity WHERE kind = 'email'`); n != 0 {
		t.Errorf("%d activity row(s) from the owner's own domain, want 0 — "+
			"a declared domain covers the addresses on it, the way the workspace's own domains do", n)
	}
}

func TestAColleaguesIdentityIsNotMine(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	// Rep3 claims the address; Rep1 is the seat whose mailbox syncs. One seat's
	// claim says nothing about another seat's mail — otherwise anyone could
	// silence a colleague's counterparty by claiming their address.
	declareIdentity(t, e, e.Rep3, capturemod.IdentityKindAddress, "claimed@acme.example")

	// The owner's reply is ATTESTED, which is what makes T1 mint the contact:
	// only a provider-vouched send counts as the workspace writing to them.
	// Without it the sender defers to the verdict engine and this test would
	// read a deferral as a colleague's claim taking effect.
	env.syncSent(t, map[string]bool{"other2@myco.example": true},
		email("claimed@acme.example", "Claimed Party", captureOwner, "other1@acme.example", ""),
		email(captureOwner, "", "claimed@acme.example", "other2@myco.example", "other1@acme.example"),
	)

	if n := countRows(t, e, `SELECT count(*) FROM activity WHERE kind = 'email'`); n != 2 {
		t.Fatalf("%d activity row(s), want 2 — a colleague's claim must not drop this mailbox's mail", n)
	}
	if n := countRows(t, e, `
		SELECT count(*) FROM contact p JOIN contact_email pe ON pe.contact_id = p.id
		WHERE pe.email = 'claimed@acme.example'`); n != 1 {
		t.Errorf("%d contact(s) for the address, want 1 — Rep3's claim binds Rep3's mail, not Rep1's", n)
	}
}

// The internal-only check judges from the workspace's own domains and the
// acting seat's own addresses. A colleague's private address is not among
// them, and a dropped message cannot be brought back.
func TestMailWithAColleaguesPrivateAddressIsStoredNotDroppedAsInternal(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	const colleaguePrivate = "colleague@private.example"
	declareIdentity(t, e, e.Rep3, capturemod.IdentityKindAddress, colleaguePrivate)

	env.sync(t, email(colleaguePrivate, "Colleague Private", captureOwner, "colleague1@private.example", ""))

	if n := countRows(t, e, `SELECT count(*) FROM activity WHERE kind = 'email'`); n != 1 {
		t.Fatalf("%d activity row(s), want 1: another seat's declared address must not make this mailbox's mail internal", n)
	}
}

func TestWithdrawingAnIdentityJudgesTheAddressLikeAnyOther(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync
	store := capturemod.NewOwnerIdentityStore(e.DB())
	seat := seatContext(e.Rep1)

	identity, err := store.Add(seat, capturemod.IdentityKindAddress, ownerAlias)
	if err != nil {
		t.Fatalf("declaring the alias: %v", err)
	}
	sync(t, email(ownerAlias, "Lars Private", captureOwner, "with1@private.example", ""))
	if n := countRows(t, e, `SELECT count(*) FROM activity WHERE kind = 'email'`); n != 0 {
		t.Fatalf("%d activity row(s) while the claim stood, want 0 — the fixture proves nothing about withdrawing it", n)
	}

	if err := store.Remove(seat, identity.ID); err != nil {
		t.Fatalf("withdrawing the alias: %v", err)
	}
	// Not retroactive: the message already dropped stays dropped, and the NEXT
	// one is judged like mail from anybody.
	sync(t, email(ownerAlias, "Lars Private", captureOwner, "with2@private.example", ""))
	if n := countRows(t, e, `SELECT count(*) FROM activity WHERE kind = 'email'`); n != 1 {
		t.Errorf("%d activity row(s) after withdrawing the claim, want 1 — "+
			"the address is judged like any other sender from the next message on", n)
	}
}

func TestAnotherSeatsIdentityIsNotListedOrRemovable(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	store := capturemod.NewOwnerIdentityStore(e.DB())

	theirs, err := store.Add(seatContext(e.Rep3), capturemod.IdentityKindAddress, ownerAlias)
	if err != nil {
		t.Fatalf("Rep3 declaring their own alias: %v", err)
	}
	mine, err := store.List(seatContext(e.Rep1))
	if err != nil {
		t.Fatalf("listing Rep1's identities: %v", err)
	}
	if len(mine) != 0 {
		t.Errorf("Rep1 sees %d of Rep3's identities — a colleague's alias says which of THEIR mail is private, "+
			"which is the thing the list exists to protect", len(mine))
	}
	if err := store.Remove(seatContext(e.Rep1), theirs.ID); err == nil {
		t.Error("Rep1 withdrew Rep3's claim")
	}
}

// The audit trail records that a claim was made, and never which address. An
// owner identity is always one contact's, and its whole purpose is keeping a
// private address out of the CRM — the trail must not put it back in.
func TestTheAuditTrailNamesNoDeclaredAddress(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	store := capturemod.NewOwnerIdentityStore(e.DB())
	if _, err := store.Add(seatContext(e.Rep1), capturemod.IdentityKindAddress, ownerAlias); err != nil {
		t.Fatalf("declaring the alias: %v", err)
	}

	var images int
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			SELECT count(*) FROM audit_log
			 WHERE coalesce(before::text, '') || coalesce(after::text, '') LIKE '%' || $1 || '%'`,
			ownerAlias).Scan(&images)
	}); err != nil {
		t.Fatal(err)
	}
	if images != 0 {
		t.Errorf("%d audit image(s) name the declared address — the trail is where nothing erases it "+
			"and every admin reads it", images)
	}
}

// The LADDER's own correction, reached where the drop gate cannot help.
//
// A message the owner sent FROM an alias to a customer is external — it names a
// customer, so it is captured — and the connector still derives the ALIAS as
// its counterparty, because the From header is not the address the grant was
// made for. The creation ladder is then deciding about the mailbox owner.
//
// The assertion is on WHO the ladder is asked about, read from the pending
// ledger it records that in, rather than on a minted contact: whether a subject
// becomes a record depends on the tier rules, and this is a claim about the
// subject.
//
// The drop gate cannot answer this one: it refuses a message whose every party
// is internal, and this message has a customer on it.
func TestAThreadTheOwnerWroteFromAnAliasIsAboutTheCustomer(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	declareIdentity(t, e, e.Rep1, capturemod.IdentityKindAddress, ownerAlias)

	env.syncSent(t, map[string]bool{"alias1@private.example": true},
		emailCC(ownerAlias, "Lars Private", "alice@acme.example", captureOwner, "alias1@private.example"),
	)

	if n := countRows(t, e, `SELECT count(*) FROM activity WHERE kind = 'email'`); n != 1 {
		t.Fatalf("%d activity row(s), want 1 — a message naming a customer is not internal", n)
	}
	if n := countRows(t, e, `
		SELECT count(*) FROM capture_pending_counterparty WHERE email = '`+ownerAlias+`'`); n != 0 {
		t.Errorf("the ladder is deciding about the owner's own alias — it was asked whether to create " +
			"a record for the mailbox owner")
	}
	if n := countRows(t, e, `
		SELECT count(*) FROM contact p JOIN contact_email pe ON pe.contact_id = p.id
		WHERE pe.email = '`+ownerAlias+`'`); n != 0 {
		t.Errorf("%d contact(s) for the owner's own alias, want 0", n)
	}
}

// The sender's address proves authorship only on the owner's row. A second
// row for the alias would put the owner at both ends of their own message.
func TestTheOwnersOwnAliasIsNeverTheOtherEndOfTheirMessage(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	declareIdentity(t, e, e.Rep1, capturemod.IdentityKindAddress, ownerAlias)

	env.syncSent(t, map[string]bool{"alias2@private.example": true},
		emailCC(ownerAlias, "Lars Private", "alice@acme.example", captureOwner, "alias2@private.example"),
	)

	var from, owner, aliases, buyers int
	err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `
			SELECT count(*) FILTER (WHERE role = 'from'),
			       count(*) FILTER (WHERE role = 'from' AND user_id = @owner AND address = @alias AND contact_id IS NULL),
			       count(*) FILTER (WHERE address = @alias),
			       count(*) FILTER (WHERE role = 'to' AND address = 'alice@acme.example' AND user_id IS NULL)
			  FROM activity_participant`, pgx.StrictNamedArgs{"owner": e.Rep1, "alias": ownerAlias}).
			Scan(&from, &owner, &aliases, &buyers)
	})
	if err != nil {
		t.Fatal(err)
	}
	if from != 1 || owner != 1 || aliases != 1 || buyers != 1 {
		t.Fatalf("senders %d, owner senders %d, alias rows %d, buyer recipients %d, want one each", from, owner, aliases, buyers)
	}

	// A matching contact can appear after capture. That cannot turn the
	// member's own sent copy into a message from that contact.
	contact := ensureGuestContact(t, e, ownerAlias)
	var sender, byContact, byParticipant bool
	err = database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT `+relstrength.SenderSQL("@contact", "a")+`,
			EXISTS (SELECT FROM `+relstrength.ParticipantRowsOfContactSQL("@contact")+` p WHERE p.activity_id = a.id),
			EXISTS (SELECT FROM activity_participant p WHERE p.activity_id = a.id AND @contact IN `+
			relstrength.ParticipantContactsSQL("p")+`)
			FROM activity a WHERE a.source_id = 'alias2@private.example'`,
			pgx.StrictNamedArgs{"contact": contact.UUID}).Scan(&sender, &byContact, &byParticipant)
	})
	if err != nil {
		t.Fatal(err)
	}
	if sender || byContact || byParticipant {
		t.Fatalf("member alias identified a contact as sender %t, by contact %t, by participant %t", sender, byContact, byParticipant)
	}
}

// The connected mailbox's OWN address is part of the set, and nobody declares
// it — the grant established it.
//
// Without it the gates protect a seat's aliases and leave their primary address
// exposed. On a consumer mailbox the workspace's own domains do not cover that
// address either, so a message between the owner's two addresses stands the
// OWNER in as their own counterparty and the ladder is asked whether to create
// a record for them.
//
// The fixture's mailbox is on the workspace's own domain, so the case is made
// by claiming the alias and asserting the ladder never reaches the owner: with
// the primary address absent from the set, standInSubject picks it.
func TestTheConnectedMailboxsOwnAddressIsNeverTheLaddersSubject(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	declareIdentity(t, e, e.Rep1, capturemod.IdentityKindAddress, ownerAlias)

	// Alias → alias, with the owner's primary address Cc'd. Every party is the
	// owner; nothing external is left for the ladder to be about.
	env.syncSent(t, map[string]bool{"prim1@private.example": true},
		emailCC(ownerAlias, "Lars Private", ownerAlias, captureOwner, "prim1@private.example"),
	)

	if n := countRows(t, e, `
		SELECT count(*) FROM capture_pending_counterparty WHERE email = '`+captureOwner+`'`); n != 0 {
		t.Errorf("the ladder is deciding about the mailbox's own address — a seat's primary address is " +
			"part of who they are, and nobody declares it")
	}
	if n := countRows(t, e, `
		SELECT count(*) FROM contact p JOIN contact_email pe ON pe.contact_id = p.id
		WHERE pe.email = '`+captureOwner+`'`); n != 0 {
		t.Errorf("%d contact(s) for the mailbox's own address, want 0", n)
	}
}

// A claim settles the seat's OWN open questions about that address.
//
// Without this the gates bind only mail that arrives from now on: an address
// deferred moments before the claim keeps its pending row, a verdict lands on
// it afterwards, and the seat's own address becomes a contact through exactly
// the door the claim was made to close.
func TestDeclaringAnIdentitySettlesTheOpenQuestionsAboutIt(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e

	// An unattested first message from the alias defers: T1 has no evidence the
	// workspace wrote to it, so the address waits on a verdict.
	env.sync(t, email(ownerAlias, "Lars Private", captureOwner, "pend1@private.example", ""))
	if n := countRows(t, e, `
		SELECT count(*) FROM capture_pending_counterparty
		 WHERE email = '`+ownerAlias+`' AND status IN ('pending', 'unsure')`); n != 1 {
		t.Fatalf("%d open ledger row(s) for the alias, want 1 — the fixture never reaches the case under test", n)
	}

	declareIdentity(t, e, e.Rep1, capturemod.IdentityKindAddress, ownerAlias)

	if n := countRows(t, e, `
		SELECT count(*) FROM capture_pending_counterparty
		 WHERE email = '`+ownerAlias+`' AND status IN ('pending', 'unsure')`); n != 0 {
		t.Errorf("%d open ledger row(s) survive the claim — a verdict landing on one of them mints the "+
			"seat's own address as a contact", n)
	}
	// The row STAYS, settled: the Senders surface reads it, and a decision that
	// vanished from it would be one nobody could see or reverse.
	if n := countRows(t, e, `
		SELECT count(*) FROM capture_pending_counterparty
		 WHERE email = '`+ownerAlias+`' AND status = 'suppressed'`); n != 1 {
		t.Errorf("%d settled ledger row(s), want 1 — the answer must be visible, not absent", n)
	}
}

// A colleague's open question about the same address is theirs. The ledger is
// owner-scoped, and one seat claiming an address must not answer another seat's
// pending decision about it.
func TestAClaimSettlesNoColleaguesOpenQuestion(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e

	env.sync(t, email(ownerAlias, "Lars Private", captureOwner, "pend2@private.example", ""))
	// Re-own the pending row to a colleague, which is the state two connected
	// mailboxes reach when both hear from the same sender.
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(),
			`UPDATE capture_pending_counterparty SET owner_id = $1 WHERE email = $2`, e.Rep3, ownerAlias)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	declareIdentity(t, e, e.Rep1, capturemod.IdentityKindAddress, ownerAlias)

	if n := countRows(t, e, `
		SELECT count(*) FROM capture_pending_counterparty
		 WHERE email = '`+ownerAlias+`' AND status IN ('pending', 'unsure')`); n != 1 {
		t.Errorf("Rep1's claim settled Rep3's open question — one seat's claim about their own address " +
			"must not answer a colleague's pending decision")
	}
}

// The address a seat SIGNS IN with is one of their own addresses, and nobody
// should have to declare who they are to the product they are signed in to.
//
// It is a different address from the connected mailbox in the ordinary case: a
// contact signs in with their work address and connects a mailbox, and the two
// often agree — but when they do not, the login address was unknown here. It
// then stood in as a counterparty to itself, which is how a founder's own
// address became a contact in his own workspace.
func TestTheSeatsLoginAddressIsNeverACounterparty(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e

	// The seat's login address, which the harness sets and no fixture declares.
	var login string
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT email FROM app_user WHERE id = $1`, e.Rep1).Scan(&login)
	}); err != nil {
		t.Fatal(err)
	}
	if login == captureOwner {
		t.Fatalf("the fixture's login address is the connected mailbox (%s) — the case under test needs them to differ", login)
	}

	// Mail from the seat's own login address into the connected mailbox.
	env.sync(t, email(login, "Lars Himself", captureOwner, "login1@authz.test", ""))

	if n := countRows(t, e, `
		SELECT count(*) FROM contact p JOIN contact_email pe ON pe.contact_id = p.id
		WHERE pe.email = '`+login+`'`); n != 0 {
		t.Errorf("%d contact(s) for the seat's own login address, want 0", n)
	}
	if n := countRows(t, e, `
		SELECT count(*) FROM capture_pending_counterparty WHERE email = '`+login+`'`); n != 0 {
		t.Errorf("%d ledger question(s) about the seat's own login address, want 0 — "+
			"a seat is not a first-time sender to themselves", n)
	}
}

// The verdict is never asked about the owner's own address.
//
// The prompt carries no owner context — it is one sender, its subject and its
// body — so a model asked "what kind of sender is this" about the contact asking
// has no way to answer "that is you". The defence is that the question is never
// put: ladderSubjectTx replaces a counterparty the seat covers before any ledger
// row is written, so the address the verdict engine reads is somebody else by
// construction.
//
// Asserted here rather than left to the reader, because it is what makes the
// prompt's silence safe. If the ladder ever stopped correcting, this fails and
// the prompt would need the owner's identities in it.
func TestTheVerdictIsNeverAskedAboutTheOwnersOwnAddress(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	declareIdentity(t, e, e.Rep1, capturemod.IdentityKindAddress, ownerAlias)

	// Mail from the owner's own alias into their connected mailbox.
	env.sync(t, email(ownerAlias, "Lars Private", captureOwner, "askme1@private.example", ""))

	if n := countRows(t, e, `
		SELECT count(*) FROM capture_pending_counterparty WHERE email = '`+ownerAlias+`'`); n != 0 {
		t.Errorf("%d ledger questions about the seat's own alias, want 0 — "+
			"the verdict must never be asked what kind of sender the owner is", n)
	}
}
