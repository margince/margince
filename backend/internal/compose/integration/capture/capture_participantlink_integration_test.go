// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// A captured message is filed under the contacts who were ON it, not only the
// one the ladder judged.
//
// Mail reaches its records through the counterparty: one address, one ensure,
// one link. A contact merely cc'd was stamped as a participant and filed
// nowhere, so the message never reached their timeline — and, because consent
// reads an INBOUND activity linked to the contact as the Art 6(1)(f) qualifying
// event, the send gate refused mail to a contact whose own replies were sitting
// in the workspace unlinked.
//
// The audience half is what these tests are really guarding. A link says where
// a message is FILED; the audience says who may READ it, and filing a contact's
// own mail under them must not move the second. The birth ladder decides the
// audience before any of this runs, so what is proven here is that the filing
// leaves that decision alone.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// contactsFiledUnder answers the contacts one captured activity is filed under.
func contactsFiledUnder(t *testing.T, e *testworkspace.TwoTeams, sourceID string) []ids.UUID {
	t.Helper()
	var out []ids.UUID
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			SELECT l.contact_id FROM activity_link l
			  JOIN activity a ON a.id = l.activity_id
			 WHERE a.source_id = $1 AND l.contact_id IS NOT NULL
			 ORDER BY l.contact_id`, sourceID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id ids.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			out = append(out, id)
		}
		return rows.Err()
	}); err != nil {
		t.Fatalf("reading what the message was filed under: %v", err)
	}
	return out
}

// filedUnder reports whether the filing names this contact.
func filedUnder(filed []ids.UUID, want ids.UUID) bool {
	return slices.Contains(filed, want)
}

// A contact on the Cc line is filed under, the way the To party always was.
//
// This is the defect in its original shape: an inbound message whose Cc is an
// existing contact reached that contact's record not at all, so nothing that
// walks activity_link — their timeline, and the consent gate's qualifying
// event — could see a message they were plainly on.
func TestACcdContactIsFiledUnderTheirOwnRecord(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync

	// Through the real contacts store: the resolution under test reads
	// contact_email, and a row a test invents is not the row production writes.
	store := contacts.NewStore(e.DB())
	cc, err := store.EnsureContactByEmail(contactCreator(e), "Cc Contact", "cc@partner.example", "manual", storekit.RefuseErased)
	if err != nil {
		t.Fatalf("seeding the cc'd contact: %v", err)
	}

	sync(t, emailCC("sender@partner.example", "Sender", captureOwner, "cc@partner.example", "cc1@partner.example"))

	filed := contactsFiledUnder(t, e, "cc1@partner.example")
	if !filedUnder(filed, cc) {
		t.Fatalf("message filed under %v, want the cc'd contact %s among them — "+
			"a contact copied on a message reaches it through no link at all, "+
			"so their timeline misses it and the consent gate finds no qualifying event",
			filed, cc)
	}
}

// The sender's copy carries the Bcc line, and a link is shown to every reader of
// the message. So a blind-copied contact is filed under nothing, while a copied
// one is.
func TestABlindCopiedContactIsNotFiledUnder(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync
	store := contacts.NewStore(e.DB())
	cc, err := store.EnsureContactByEmail(contactCreator(e), "Cc Contact", "cc@partner.example", "manual", storekit.RefuseErased)
	if err != nil {
		t.Fatalf("seeding the cc'd contact: %v", err)
	}
	blind, err := store.EnsureContactByEmail(contactCreator(e), "Blind Contact", "blind@partner.example", "manual", storekit.RefuseErased)
	if err != nil {
		t.Fatalf("seeding the blind-copied contact: %v", err)
	}

	sync(t, []byte(strings.Join([]string{
		"From: " + captureOwner, "To: buyer@partner.example", "Cc: cc@partner.example", "Bcc: blind@partner.example",
		"Subject: offer", "Date: Wed, 04 Jun 2026 08:00:00 +0000", "Message-ID: <bcc1@myco.example>",
		"Content-Type: text/plain", "", "hello", "",
	}, "\r\n")))

	filed := contactsFiledUnder(t, e, "bcc1@myco.example")
	if !filedUnder(filed, cc) {
		t.Fatalf("filed under %v, want the cc'd contact %s", filed, cc)
	}
	if filedUnder(filed, blind) {
		t.Fatalf("filed under %v, which names the blind-copied contact %s to every reader", filed, blind)
	}
}

// A SUPPRESSED sender is filed under nobody, whoever is copied on it.
//
// The ladder judged this sender infrastructure. Filing the message anyway would
// put a bulk sender's mail on a contact's timeline and hand it the Art 6(1)(f)
// qualifying event that judgement just refused.
func TestASuppressedMessageIsFiledUnderNobodyItCopies(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync

	store := contacts.NewStore(e.DB())
	if _, err := store.EnsureContactByEmail(contactCreator(e), "Cc Contact", "cc@partner.example", "manual", storekit.RefuseErased); err != nil {
		t.Fatalf("seeding the cc'd contact: %v", err)
	}

	// DocuSign is exact infrastructure, so the ladder suppresses it.
	sync(t, emailCC("dse@eu.docusign.net", "DocuSign EU", captureOwner, "cc@partner.example", "sup1@docusign.net"))

	if filed := contactsFiledUnder(t, e, "sup1@docusign.net"); len(filed) != 0 {
		t.Fatalf("a suppressed message is filed under %v, want nobody — the ladder judged this sender, "+
			"and filing it puts a bulk sender's mail on a contact's timeline and hands it a qualifying event "+
			"the judgement just refused", filed)
	}
}

// A second mailbox joining a suppressed message files it under nobody either,
// even where a record holds the suppressed sender's address. That holds once
// the trace sweep has removed the ladder's trace of the first capture too.
func TestASecondMailboxJoiningASuppressedMessageFilesItUnderNobody(t *testing.T) {
	t.Parallel()
	for _, swept := range []bool{false, true} {
		t.Run(map[bool]string{false: "trace kept", true: "trace swept"}[swept], func(t *testing.T) {
			env := newCaptureEnv(t)
			e, sync := env.e, env.sync
			syncSecond := secondMailbox(t, e, e.Rep3)
			store := contacts.NewStore(e.DB())
			if _, err := store.EnsureContactByEmail(contactCreator(e), "Gitex Events", "hello@event.gitex.com", "manual", storekit.RefuseErased); err != nil {
				t.Fatalf("seeding a contact at the sender's address: %v", err)
			}
			// A conference blast on a prefix subdomain with List-Unsubscribe, which the ladder suppresses.
			mail := []byte(strings.Join([]string{
				"From: GITEX <hello@event.gitex.com>", "To: " + captureOwner, "Cc: " + secondSeatAddress,
				"Subject: newsletter", "Date: Wed, 04 Jun 2026 08:00:00 +0000", "Message-ID: <gx2@event.gitex.com>",
				"List-Unsubscribe: <https://example.com/unsub>", "Content-Type: text/plain", "", "hello", "",
			}, "\r\n"))
			sync(t, mail)
			if n := countRows(t, e, `SELECT count(*) FROM capture_trace WHERE source_id = 'gx2@event.gitex.com' AND stage = 'tier_ladder' AND outcome = 'suppressed'`); n == 0 {
				t.Fatal("the first mailbox's ladder did not suppress the blast, so this test proves nothing")
			}
			if swept {
				if _, err := capturemod.NewTraceStore(e.DB()).SweepOlderThan(e.Admin(), 0); err != nil {
					t.Fatalf("sweeping the trace: %v", err)
				}
			}
			syncSecond(t, mail)
			if filed := contactsFiledUnder(t, e, "gx2@event.gitex.com"); len(filed) != 0 {
				t.Fatalf("a suppressed message is filed under %v once a second mailbox joined it, want nobody", filed)
			}
		})
	}
}

// An introduction whose copied outsider the ladder suppressed stays unfiled
// after the trace sweep, though the stored counterparty is the colleague.
func TestAJoinedIntroductionWithASuppressedOutsiderStaysUnfiledAfterTheSweep(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync
	syncSecond := secondMailbox(t, e, e.Rep3)
	store := contacts.NewStore(e.DB())
	if _, err := store.EnsureContactByEmail(contactCreator(e), "Cc Contact", "cc@partner.example", "manual", storekit.RefuseErased); err != nil {
		t.Fatalf("seeding the copied contact: %v", err)
	}
	mail := []byte(strings.Join([]string{
		"From: Colleague <" + secondSeatAddress + ">", "To: " + captureOwner, "Cc: dse@eu.docusign.net, cc@partner.example",
		"Subject: intro", "Date: Wed, 04 Jun 2026 08:00:00 +0000", "Message-ID: <intro-sup@myco.example>",
		"Content-Type: text/plain", "", "hello", "",
	}, "\r\n"))
	sync(t, mail)
	if n := countRows(t, e, `SELECT count(*) FROM capture_trace WHERE source_id = 'intro-sup@myco.example' AND stage = 'tier_ladder' AND outcome = 'suppressed'`); n == 0 {
		t.Fatal("the first mailbox's ladder did not suppress the introduction, so this test proves nothing")
	}
	if _, err := capturemod.NewTraceStore(e.DB()).SweepOlderThan(e.Admin(), 0); err != nil {
		t.Fatalf("sweeping the trace: %v", err)
	}
	syncSecond(t, mail)
	if n := countRows(t, e, `SELECT count(*) FROM capture_import ci JOIN activity a ON a.id = ci.activity_id
		WHERE a.source_id = 'intro-sup@myco.example' AND ci.user_id = '`+e.Rep3.String()+`'`); n != 1 {
		t.Fatalf("the second mailbox recorded %d imports of the introduction, want 1, so this test proves nothing", n)
	}
	if filed := contactsFiledUnder(t, e, "intro-sup@myco.example"); len(filed) != 0 {
		t.Fatalf("a suppressed introduction is filed under %v once a second mailbox joined it, want nobody", filed)
	}
}

// A mail that only copies an address the ladder once suppressed is not itself
// suppressed. A join still files it under the joining seat's own contact.
func TestAJoinedMailCopyingASuppressedAddressIsStillFiled(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync
	syncSecond := secondMailbox(t, e, e.Rep3)
	sync(t, email("dse@eu.docusign.net", "DocuSign EU", captureOwner, "ds-earlier@docusign.net", ""))
	store := contacts.NewStore(e.DB())
	private, err := store.EnsureContactByEmail(contactCreator(e), "Private Contact", "private@partner.example", "manual", storekit.RefuseErased)
	if err != nil {
		t.Fatalf("seeding the second seat's contact: %v", err)
	}
	ownerExec(t, e, `UPDATE contact SET owner_id = $2, visibility = 'owner' WHERE id = $1`, private, e.Rep3)
	mail := emailCC("sender@partner.example", "Sender", captureOwner,
		secondSeatAddress+", dse@eu.docusign.net, private@partner.example", "copies-sup@partner.example")
	sync(t, mail)
	syncSecond(t, mail)
	if filed := contactsFiledUnder(t, e, "copies-sup@partner.example"); !slices.Contains(filed, private) {
		t.Fatalf("the mail is filed under %v, want the second seat's private contact among them", filed)
	}
}

// A sender the ladder once suppressed is spared once the workspace writes to
// it. A join then files its later mail as the first capture would.
func TestAJoinFilesMailFromASuppressedSenderTheWorkspaceLaterWroteTo(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync
	syncSecond := secondMailbox(t, e, e.Rep3)
	blast := func(msgID string) []byte {
		return []byte(strings.Join([]string{
			"From: GITEX <hello@event.gitex.com>", "To: " + captureOwner, "Cc: " + secondSeatAddress,
			"Subject: newsletter", "Date: Wed, 04 Jun 2026 08:00:00 +0000", "Message-ID: <" + msgID + ">",
			"List-Unsubscribe: <https://example.com/unsub>", "Content-Type: text/plain", "", "hello", "",
		}, "\r\n"))
	}
	sync(t, blast("gx-first@event.gitex.com"))
	if n := countRows(t, e, `SELECT count(*) FROM capture_pending_counterparty WHERE email = 'hello@event.gitex.com' AND status = 'suppressed'`); n == 0 {
		t.Fatal("the first blast left no suppressed ledger row, so this test proves nothing")
	}
	env.syncSent(t, map[string]bool{"reply-gitex@myco.example": true},
		email(captureOwner, "", "hello@event.gitex.com", "reply-gitex@myco.example", ""))
	store := contacts.NewStore(e.DB())
	private, err := store.EnsureContactByEmail(contactCreator(e), "Gitex Events", "hello@event.gitex.com", "manual", storekit.RefuseErased)
	if err != nil {
		t.Fatalf("seeding the second seat's contact: %v", err)
	}
	ownerExec(t, e, `UPDATE contact SET owner_id = $2, visibility = 'owner' WHERE id = $1`, private, e.Rep3)
	later := blast("gx-later@event.gitex.com")
	sync(t, later)
	syncSecond(t, later)
	if filed := contactsFiledUnder(t, e, "gx-later@event.gitex.com"); !slices.Contains(filed, private) {
		t.Fatalf("the spared mail is filed under %v, want the second seat's private contact among them", filed)
	}
}

// A join files under a lead that holds an address on the mail, once, however
// many mailboxes deliver it.
func TestAJoinFilesALeadOnce(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync
	syncSecond := secondMailbox(t, e, e.Rep3)
	address := "lena@prospect.example"
	lead, _, err := contacts.NewStore(e.DB()).CreateLead(e.AsFullUser(), contacts.CreateLeadInput{FullName: new("Lena Prospect"), Email: &address, Source: "manual"})
	if err != nil {
		t.Fatalf("creating the lead: %v", err)
	}
	mail := emailCC(address, "Lena", captureOwner, secondSeatAddress, "lead-join@prospect.example")
	sync(t, mail)
	syncSecond(t, mail)
	if n := countRows(t, e, `SELECT count(*) FROM activity_link l JOIN activity a ON a.id = l.activity_id
		WHERE a.source_id = 'lead-join@prospect.example' AND l.lead_id = '`+lead.Id.String()+`'`); n != 1 {
		t.Fatalf("the mail is filed %d times under the lead, want once", n)
	}
}

// A mailbox the mail was never delivered to gains no import and files nothing
// when it presents the same message.
func TestAMailboxThatWasNotARecipientFilesNothingOnAJoin(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync
	syncSecond := secondMailbox(t, e, e.Rep3)
	store := contacts.NewStore(e.DB())
	private, err := store.EnsureContactByEmail(contactCreator(e), "Private Contact", "private@partner.example", "manual", storekit.RefuseErased)
	if err != nil {
		t.Fatalf("seeding the second seat's contact: %v", err)
	}
	ownerExec(t, e, `UPDATE contact SET owner_id = $2, visibility = 'owner' WHERE id = $1`, private, e.Rep3)
	mail := emailCC("sender@partner.example", "Sender", captureOwner, "private@partner.example", "not-delivered@partner.example")
	sync(t, mail)
	syncSecond(t, mail)
	if filed := contactsFiledUnder(t, e, "not-delivered@partner.example"); slices.Contains(filed, private) {
		t.Fatalf("a mailbox that never received the mail filed it under its seat's contact: %v", filed)
	}
}

// A join files nothing on a thread the joining seat judged its private life.
// The same seat's next business mail still reaches its private contact.
func TestAJoinFilesNothingOnAThreadTheSeatHoldsPrivate(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync
	syncSecond := secondMailbox(t, e, e.Rep3)
	store := contacts.NewStore(e.DB())
	private, err := store.EnsureContactByEmail(contactCreator(e), "Private Contact", "friend@partner.example", "manual", storekit.RefuseErased)
	if err != nil {
		t.Fatalf("seeding the second seat's contact: %v", err)
	}
	ownerExec(t, e, `UPDATE contact SET owner_id = $2, visibility = 'owner' WHERE id = $1`, private, e.Rep3)
	seedPersonalThread(t, e, e.Rep3, "held-join@partner.example", []string{"sender@partner.example", "friend@partner.example"})
	cc := secondSeatAddress + ", friend@partner.example"
	for _, msgID := range []string{"held-join@partner.example", "open-join@partner.example"} {
		mail := emailCC("sender@partner.example", "Sender", captureOwner, cc, msgID)
		sync(t, mail)
		syncSecond(t, mail)
	}
	if filed := contactsFiledUnder(t, e, "open-join@partner.example"); !slices.Contains(filed, private) {
		t.Fatalf("a business join never reached the seat's private contact, so the held case proves nothing: %v", filed)
	}
	if filed := contactsFiledUnder(t, e, "held-join@partner.example"); slices.Contains(filed, private) {
		t.Fatalf("a join filed a thread the seat holds private under its contact: %v", filed)
	}
}

// A join leaves the links the project and deal attribution after it may still
// need, as a new capture does. A mail copying more contacts than the ceiling
// holds is filed up to that reservation, and the join adds nothing past it.
func TestAJoinLeavesTheLinksTheLaterWritersNeed(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync
	syncSecond := secondMailbox(t, e, e.Rep3)
	store := contacts.NewStore(e.DB())
	copied := []string{secondSeatAddress}
	for i := range 25 {
		address := fmt.Sprintf("c%02d@partner.example", i)
		if _, err := store.EnsureContactByEmail(contactCreator(e), fmt.Sprintf("Copied %02d", i), address, "manual", storekit.RefuseErased); err != nil {
			t.Fatalf("seeding %s: %v", address, err)
		}
		copied = append(copied, address)
	}
	mail := emailCC("sender@partner.example", "Sender", captureOwner, strings.Join(copied, ", "), "crowd@partner.example")
	sync(t, mail)
	before := len(contactsFiledUnder(t, e, "crowd@partner.example"))
	if before != 22 {
		t.Fatalf("the first capture filed %d contact links, want 22, so the join never meets the reservation", before)
	}
	syncSecond(t, mail)
	if after := len(contactsFiledUnder(t, e, "crowd@partner.example")); after != before {
		t.Fatalf("the join took the activity from %d to %d contact links; it must leave the three later writers their room", before, after)
	}
}

// The filing does not widen who may READ the message.
//
// This is the invariant the whole change turns on. A message the sender marked
// confidential is born held to its participants, and a cc'd contact gaining a
// link says nothing about that marking — the link records where the message is
// FILED, and the audience records who may read it.
//
// The sender's marker is used rather than a suppression because the two are
// independent: a suppressed message is filed under nobody, so it writes no
// links and would pass this no matter how the audience were wired. Here the
// links ARE written, so the assertion is about a message that was actually
// filed.
func TestFilingAConfidentialMessageDoesNotWidenWhoMayReadIt(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e, sync := env.e, env.sync

	store := contacts.NewStore(e.DB())
	cc, err := store.EnsureContactByEmail(contactCreator(e), "Cc Contact", "cc@partner.example", "manual", storekit.RefuseErased)
	if err != nil {
		t.Fatalf("seeding the cc'd contact: %v", err)
	}

	sync(t, markedEmailCC("sender@partner.example", captureOwner, "cc@partner.example",
		"conf1@partner.example", "[Vertraulich] Aufhebungsvertrag"))

	// The filing happened: without it this test would prove nothing about the
	// audience, because a message with no links keeps its birth audience anyway.
	filed := contactsFiledUnder(t, e, "conf1@partner.example")
	if !filedUnder(filed, cc) {
		t.Fatalf("message filed under %v, want the cc'd contact %s among them — "+
			"the audience assertion below only means something once the links exist", filed, cc)
	}
	audience, reason := audienceOf(t, e, activityIDOf(t, e, "conf1@partner.example"))
	if audience != "participants" || reason != "explicitly_confidential" {
		t.Errorf("a message its sender marked confidential is audience=%q reason=%q after being filed, "+
			"want participants/explicitly_confidential — filing says where a message lives, never who may "+
			"read it, and widening here publishes a thread the sender asked us not to share",
			audience, reason)
	}
}

// markedEmailCC is the confidential shape with a third party copied — the
// NDA thread this whole change came from: colleagues writing, an outside
// contact on Cc, and a marker in the subject.
func markedEmailCC(from, to, cc, msgID, subject string) []byte {
	return []byte(strings.Join([]string{
		"From: " + from,
		"To: " + to,
		"Cc: " + cc,
		"Subject: " + subject,
		"Date: Wed, 04 Jun 2026 08:00:00 +0000",
		"Message-ID: <" + msgID + ">",
		"Content-Type: text/plain",
		"",
		"hello",
		"",
	}, "\r\n"))
}
