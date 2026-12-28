// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

// Addressing a reply from the HTTP surface, over a real migrated Postgres.
//
// Sending REQUIRES `to`, so an unresolved address is not a cosmetic gap: it is
// a reply the reader must address by hand against a thread that already names
// the contact. These cases drive the two handlers that answer it — the draft
// response and the recipient endpoint — because what they must agree on is WHO
// may be written to, and that is a different question from who a draft greets.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// ourDomain answers the colleague question the way the own-domain store does
// for a workspace that has registered one domain.
type ourDomain struct{ suffix string }

func (d ourDomain) Covers(context.Context) (func(string) bool, error) {
	return func(address string) bool {
		return len(address) > len(d.suffix) &&
			address[len(address)-len(d.suffix):] == d.suffix
	}, nil
}

// seedContactEmail gives a contact their one primary address, the way capture
// records one. Which of SEVERAL addresses wins is ReplyAddressFor's own
// question and is covered where that resolver lives; what these cases vary is
// WHOSE address is offered.
func (e *sendEnv) seedContactEmail(t *testing.T, contact ids.UUID, email string) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO contact_email (contact_id, email, is_primary, position, source, captured_by)
		VALUES ($1, $2, true, 0, 'manual', 'human:x')`,
		contact, email); err != nil {
		t.Fatalf("seeding the contact address: %v", err)
	}
}

// participate stamps one participant role on the anchor. A participant that
// carries a user_id is one of OUR OWN contacts, which is the difference between
// a reply and a message to ourselves.
func (e *sendEnv) participate(t *testing.T, anchor ids.ActivityID, contact ids.UUID, role string, seat *ids.UUID) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO activity_participant (activity_id, contact_id, role, user_id)
		VALUES ($1, $2, $3, $4)`, anchor, contact, role, seat); err != nil {
		t.Fatalf("stamping the %s participant: %v", role, err)
	}
}

// handlers is the module's HTTP surface with the colleague reader wired, which
// is how compose builds it. A nil reader is a different case with its own test.
func (e *sendEnv) handlers(colleagues ColleagueDomains) Handlers {
	h := Handlers{store: NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))}
	if colleagues != nil {
		h = h.WithColleagues(colleagues)
	}
	return h
}

// recipientOf drives GET /activities/{id}/reply-recipient and decodes it.
func recipientOf(ctx context.Context, t *testing.T, h Handlers, anchor ids.ActivityID) activitiesapi.ReplyRecipient {
	t.Helper()
	rec := httptest.NewRecorder()
	h.GetReplyRecipient(rec,
		httptest.NewRequest(http.MethodGet, "/v1/activities/x/reply-recipient", nil).WithContext(ctx),
		commonapi.Id(anchor.UUID))
	if rec.Code != http.StatusOK {
		t.Fatalf("reply-recipient answered %d, want 200", rec.Code)
	}
	var out activitiesapi.ReplyRecipient
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding the recipient: %v", err)
	}
	return out
}

// draftedTo drives POST /activities/{id}/draft-email and returns its `to`.
func draftedTo(ctx context.Context, t *testing.T, h Handlers, anchor ids.ActivityID) []string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.DraftEmail(rec,
		httptest.NewRequest(http.MethodPost, "/v1/activities/x/draft-email", nil).WithContext(ctx),
		commonapi.Id(anchor.UUID))
	if rec.Code != http.StatusOK {
		t.Fatalf("draft-email answered %d, want 200", rec.Code)
	}
	var draft activitiesapi.EmailDraft
	if err := json.Unmarshal(rec.Body.Bytes(), &draft); err != nil {
		t.Fatalf("decoding the draft: %v", err)
	}
	if draft.To == nil {
		return nil
	}
	out := make([]string, 0, len(*draft.To))
	for _, address := range *draft.To {
		out = append(out, string(address))
	}
	return out
}

func TestAReplyIsAddressedToTheSenderOfTheMessageItAnswers(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")

	// The copied contact is stamped FIRST, so insertion order favours the
	// wrong contact: only the role ranking can put the sender ahead of them.
	// Seeded the other way round, this passes with no ranking at all.
	copied := e.linkContact(t, anchor, "Anne Wiegert")
	e.seedContactEmail(t, copied, "anne@buyer.test")
	e.participate(t, anchor, copied, "cc", nil)

	sender := e.linkContact(t, anchor, "Dietmar Rietsch")
	e.seedContactEmail(t, sender, "dietmar@buyer.test")
	e.participate(t, anchor, sender, "from", nil)

	got := recipientOf(e.as(principal.RowScopeAll), t,
		e.handlers(ourDomain{suffix: "@demo.test"}), anchor)
	if got.Address != "dietmar@buyer.test" {
		t.Errorf("address = %q, want the sender's dietmar@buyer.test — a reply addressed to a copied contact answers the wrong contact", got.Address)
	}
	if got.FullName != "Dietmar Rietsch" {
		t.Errorf("full name = %q, want Dietmar Rietsch", got.FullName)
	}
}

func TestOurOwnSenderIsNeverTheAddressOnOurOutboundMail(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")

	// OUR rep wrote it, and their address is on file as a contact — the shape
	// that turns a `from`-first ranking into a message to ourselves.
	//
	// Their address is deliberately OFF our own domain, so the colleague
	// predicate cannot catch them and only the seat exclusion can. Given them
	// an @demo.test address instead, this passes with the seat filter deleted
	// and proves nothing about it.
	us := e.linkContact(t, anchor, "Sofia Meier")
	e.seedContactEmail(t, us, "sofia.private@gmail.test")
	e.participate(t, anchor, us, "from", &e.rep)

	buyer := e.linkContact(t, anchor, "Dietmar Rietsch")
	e.seedContactEmail(t, buyer, "dietmar@buyer.test")
	e.participate(t, anchor, buyer, "to", nil)

	got := recipientOf(e.as(principal.RowScopeAll), t,
		e.handlers(ourDomain{suffix: "@demo.test"}), anchor)
	if got.Address == "sofia.private@gmail.test" {
		t.Fatal("the reply is addressed to our own sender — this composes a message to ourselves")
	}
	if got.Address != "dietmar@buyer.test" {
		t.Errorf("address = %q, want the counterparty dietmar@buyer.test", got.Address)
	}
	// The greeting names the same counterparty the address goes to, so our own
	// sender is never greeted.
	if got.FullName != "Dietmar Rietsch" {
		t.Errorf("full name = %q, want the counterparty Dietmar Rietsch", got.FullName)
	}
}

func TestAColleagueWithoutASeatIsNotAddressable(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")

	// A co-worker on our own domain who has NO login, so no user_id marks
	// them as ours. Only the domain predicate can tell.
	coworker := e.linkContact(t, anchor, "Jonas Weber")
	e.seedContactEmail(t, coworker, "jonas@demo.test")
	e.participate(t, anchor, coworker, "from", nil)

	got := recipientOf(e.as(principal.RowScopeAll), t,
		e.handlers(ourDomain{suffix: "@demo.test"}), anchor)
	if got.Address != "" {
		t.Errorf("address = %q, want empty — a thread with only colleagues on it has nobody outside the company to answer", got.Address)
	}
}

func TestAnUnwiredColleagueReaderOffersNoAddressRatherThanAnUnfilteredOne(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")
	coworker := e.linkContact(t, anchor, "Jonas Weber")
	e.seedContactEmail(t, coworker, "jonas@demo.test")
	e.participate(t, anchor, coworker, "from", nil)

	// Nil reader: a deployment that has not wired the own-domain store cannot
	// tell a colleague from a counterparty, so it offers nobody rather than
	// offering everybody.
	got := recipientOf(e.as(principal.RowScopeAll), t, e.handlers(nil), anchor)
	if got.Address != "" {
		t.Errorf("address = %q, want empty — an unwired colleague reader must fail closed", got.Address)
	}
}

func TestTheDraftCarriesTheAddressTheRecipientEndpointNames(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")

	us := e.linkContact(t, anchor, "Sofia Meier")
	e.seedContactEmail(t, us, "sofia.private@gmail.test")
	e.participate(t, anchor, us, "from", &e.rep)
	buyer := e.linkContact(t, anchor, "Dietmar Rietsch")
	e.seedContactEmail(t, buyer, "dietmar@buyer.test")
	e.participate(t, anchor, buyer, "to", nil)

	h := e.handlers(ourDomain{suffix: "@demo.test"})
	ctx := e.as(principal.RowScopeAll)

	// The composer shows one address on open and the draft fills another in
	// tens of seconds later; a reader watching the first be replaced by the
	// second cannot tell which one sends. The anchor is our OWN outbound, so
	// a surface that skipped the counterparty rule would answer our own rep
	// here rather than agreeing with the other by accident.
	shown := recipientOf(ctx, t, h, anchor).Address
	drafted := draftedTo(ctx, t, h, anchor)

	if len(drafted) != 1 {
		t.Fatalf("the draft carried %d recipients, want exactly one", len(drafted))
	}
	if drafted[0] != shown {
		t.Errorf("shown %q but drafted %q — one thread must have one recipient", shown, drafted[0])
	}
	if shown != "dietmar@buyer.test" {
		t.Errorf("both named %q, want the counterparty dietmar@buyer.test", shown)
	}
}

func TestAnArchivedAddressIsNotOfferedAsTheRecipient(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")

	sender := e.linkContact(t, anchor, "Dietmar Rietsch")
	e.seedContactEmail(t, sender, "gone@buyer.test")
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE contact_email SET archived_at = now() WHERE contact_id = $1`, sender); err != nil {
		t.Fatalf("archiving the address: %v", err)
	}
	e.participate(t, anchor, sender, "from", nil)

	got := recipientOf(e.as(principal.RowScopeAll), t,
		e.handlers(ourDomain{suffix: "@demo.test"}), anchor)

	// Empty is the answer here, not the archived address: the reader fills one
	// in. Offering a retired mailbox sends the reply nowhere and reads as
	// though the system knew where it was going.
	if got.Address != "" {
		t.Errorf("address = %q, want empty — an archived address is not somewhere to write", got.Address)
	}
	if got.FullName != "Dietmar Rietsch" {
		t.Errorf("full name = %q, want the name to survive an unusable address", got.FullName)
	}
}

func TestAnErasedContactYieldsNeitherNameNorAddress(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")

	// A readable contact keeps the CONVERSATION reachable, so this exercises
	// the contact filter rather than the activity gate refusing outright.
	readable := e.linkContact(t, anchor, "Anne Wiegert")
	e.seedContactEmail(t, readable, "anne@buyer.test")
	e.participate(t, anchor, readable, "cc", nil)

	erased := e.linkContact(t, anchor, "Dietmar Rietsch")
	e.seedContactEmail(t, erased, "dietmar@buyer.test")
	e.participate(t, anchor, erased, "from", nil)
	// Art. 17 erasure archives the contact in place, leaving the activity and
	// its participant row behind. The reply must not go on naming or writing
	// to them.
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE contact SET archived_at = now() WHERE id = $1`, erased); err != nil {
		t.Fatalf("archiving the contact: %v", err)
	}

	got := recipientOf(e.as(principal.RowScopeAll), t,
		e.handlers(ourDomain{suffix: "@demo.test"}), anchor)
	if got.Address == "dietmar@buyer.test" || got.FullName == "Dietmar Rietsch" {
		t.Fatalf("got name %q address %q — an erased contact is still being answered",
			got.FullName, got.Address)
	}
	if got.Address != "anne@buyer.test" {
		t.Errorf("address = %q, want the readable anne@buyer.test", got.Address)
	}
}

func TestAPrivatelyCapturedContactStaysWithheldOnAReachableConversation(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")

	// A readable contact makes the CONVERSATION reachable, so the activity
	// gate admits and the contact gate is what has to hold. Without them the
	// activity is unreachable outright and this would pass on the outer
	// refusal, never exercising capture privacy at all.
	readable := e.linkContact(t, anchor, "Anne Wiegert")
	e.seedContactEmail(t, readable, "anne@buyer.test")
	e.participate(t, anchor, readable, "cc", nil)

	private := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO contact (id, full_name, owner_id, visibility, source, captured_by)
		 VALUES ($1, 'Dietmar Rietsch', $2, 'owner', 'manual', 'human:x')`,
		private, e.other); err != nil {
		t.Fatalf("seeding the owner-private contact: %v", err)
	}
	e.seedContactEmail(t, private, "dietmar@buyer.test")
	// The private contact is the SENDER, so the role ranking wants them: only
	// the capture-privacy arm can keep their address off this reply.
	e.participate(t, anchor, private, "from", nil)

	// RowScopeAll: the widest seat there is, so admitting here would mean the
	// address is reachable by everyone rather than by its owner.
	got := recipientOf(e.as(principal.RowScopeAll), t,
		e.handlers(ourDomain{suffix: "@demo.test"}), anchor)
	if got.Address == "dietmar@buyer.test" || got.FullName == "Dietmar Rietsch" {
		t.Fatalf("got name %q address %q — the privately captured sender leaked through the drafting door",
			got.FullName, got.Address)
	}
	// It degrades to the contact it MAY name rather than to nothing: the reply
	// is still addressable, just not to the withheld one.
	if got.Address != "anne@buyer.test" {
		t.Errorf("address = %q, want the readable anne@buyer.test", got.Address)
	}
}

func TestAddressingRefusesACallerWithoutTheContactReadGrant(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")
	sender := e.linkContact(t, anchor, "Dietmar Rietsch")
	e.seedContactEmail(t, sender, "dietmar@buyer.test")
	e.participate(t, anchor, sender, "from", nil)

	// A seat that may read the conversation and not the contacts on it. Neither
	// the name nor the address may reach them through the drafting door that
	// the contacts surface closes.
	ctx := principal.WithCorrelationID(
		context.Background(), ids.NewV7())
	ctx = principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects:  map[string]principal.ObjectGrant{"activity": {Read: true}},
			RowScope: principal.RowScopeAll,
		},
	})

	rec := httptest.NewRecorder()
	e.handlers(ourDomain{suffix: "@demo.test"}).GetReplyRecipient(rec,
		httptest.NewRequest(http.MethodGet, "/v1/activities/x/reply-recipient", nil).WithContext(ctx),
		commonapi.Id(anchor.UUID))
	if rec.Code == http.StatusOK {
		t.Errorf("reply-recipient answered 200 to a caller with no contact read grant: %s", rec.Body.String())
	}
	// The no-model draft degrades to no name and no register, never a refusal.
	if _, err := e.owner.Exec(context.Background(), `UPDATE contact SET greeting_register = 'formal' WHERE id = $1`, sender); err != nil {
		t.Fatal(err)
	}
	activity, err := e.store(nil).GetActivityContent(ctx, anchor, storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	if _, body, _ := e.store(nil).FloorDraft(ctx, anchor.UUID, activity, textlang.English, nil); !strings.HasPrefix(body, "Hello,") {
		t.Errorf("a caller with no contact read grant got a draft that names or addresses the contact: %q", body)
	}
}

func TestAWithheldContactIsStillAnsweredAtTheAddressTheyWroteFrom(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")

	// Privately captured by somebody else, so the contact row is unreadable —
	// and the message they wrote carries the address they wrote FROM, which is
	// on the activity this caller already reached rather than on the contact.
	private := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO contact (id, full_name, owner_id, visibility, source, captured_by)
		 VALUES ($1, 'Dietmar Rietsch', $2, 'owner', 'manual', 'human:x')`,
		private, e.other); err != nil {
		t.Fatalf("seeding the owner-private contact: %v", err)
	}
	e.seedContactEmail(t, private, "dietmar@buyer.test")
	readable := e.linkContact(t, anchor, "Anne Wiegert")
	e.seedContactEmail(t, readable, "anne@buyer.test")
	e.participate(t, anchor, readable, "cc", nil)
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO activity_participant (activity_id, contact_id, role, address)
		VALUES ($1, $2, 'from', 'dietmar@buyer.test')`, anchor, private); err != nil {
		t.Fatalf("stamping the corresponding address: %v", err)
	}

	got := recipientOf(e.as(principal.RowScopeAll), t,
		e.handlers(ourDomain{suffix: "@demo.test"}), anchor)

	// The address is answered even though the contact is not readable, and that
	// is the honest outcome rather than a leak: it is on the message this
	// caller can already open, and withholding it would refuse a reply to
	// correspondence they are looking at.
	if got.Address != "dietmar@buyer.test" {
		t.Errorf("address = %q, want the address on the message itself", got.Address)
	}
	// The name cannot come from the withheld contact, and the copied contact
	// does not stand in for them: the greeting names nobody.
	if got.FullName != "" {
		t.Errorf("full name = %q, want none: the withheld sender cannot be named and a copied contact is not the addressee", got.FullName)
	}
}

func TestTheSurnameAFormalGreetingNeedsIsResolvedWithTheFirstName(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")

	sender := e.linkContact(t, anchor, "Dietmar Rietsch")
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE contact SET first_name = 'Dietmar', last_name = 'Rietsch' WHERE id = $1`,
		sender); err != nil {
		t.Fatalf("seeding the split name: %v", err)
	}
	e.seedContactEmail(t, sender, "dietmar@buyer.test")
	e.participate(t, anchor, sender, "from", nil)

	got, err := e.store(nil).ReplyRecipientFor(e.as(principal.RowScopeAll), anchor, nil)
	if err != nil {
		t.Fatalf("ReplyRecipientFor: %v", err)
	}
	// Both, from one read. A formal German greeting takes the surname and the
	// familiar one takes the given name; resolving only the first leaves a
	// model writing formal German to invent the half it was not given.
	if got.FirstName != "Dietmar" || got.LastName != "Rietsch" {
		t.Errorf("got first %q last %q, want Dietmar / Rietsch", got.FirstName, got.LastName)
	}
}

func TestAContactWithNoSurnameOnRecordOffersNone(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")

	// One-word name: a name, not a mistake. Empty is the answer that keeps the
	// greeting familiar rather than producing a formal one with nothing after
	// the honorific.
	sender := e.linkContact(t, anchor, "Cher")
	e.seedContactEmail(t, sender, "cher@buyer.test")
	e.participate(t, anchor, sender, "from", nil)

	got, err := e.store(nil).ReplyRecipientFor(e.as(principal.RowScopeAll), anchor, nil)
	if err != nil {
		t.Fatalf("ReplyRecipientFor: %v", err)
	}
	if got.LastName != "" {
		t.Errorf("last name = %q, want empty for a one-word name", got.LastName)
	}
	if got.FullName != "Cher" {
		t.Errorf("full name = %q, want Cher", got.FullName)
	}
}

// The observed defect: a reply drafted on a shared mailbox opened with
// "steireif," — the first token of the display name "steireif Partnernet",
// used as a contact's given name in a message a rep was about to send.
//
// The record is faithful; the mailbox is not a contact. `partner` is
// deliberately outside the role vocabulary, so the resolver has to read the
// name against its own domain rather than the local part.
func TestASharedMailboxIsGreetedByNoName(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")

	sender := e.linkContact(t, anchor, "steireif Partnernet")
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE contact SET first_name = 'steireif', last_name = 'Partnernet' WHERE id = $1`,
		sender); err != nil {
		t.Fatalf("seeding the split name: %v", err)
	}
	e.seedContactEmail(t, sender, "partner@steireif.net")
	e.participate(t, anchor, sender, "from", nil)

	got, err := e.store(nil).ReplyRecipientFor(e.as(principal.RowScopeAll), anchor, nil)
	if err != nil {
		t.Fatalf("ReplyRecipientFor: %v", err)
	}
	// Every field, not just the first name: the drafter falls back to the full
	// name when the first is empty, so a half-cleared recipient greets
	// "steireif Partnernet," — worse than either.
	if got != (ReplyRecipient{}) {
		t.Errorf("a shared mailbox resolved to %+v, want no name at all — the "+
			"floor opens without one, which is the honest form", got)
	}
}

// The rule abstains rather than guessing, so the case it must NOT reach is a
// real contact at the company whose domain this is.
func TestAContactAtTheSameDomainIsStillGreetedByName(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")

	sender := e.linkContact(t, anchor, "Anna Steireif")
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE contact SET first_name = 'Anna', last_name = 'Steireif' WHERE id = $1`,
		sender); err != nil {
		t.Fatalf("seeding the split name: %v", err)
	}
	e.seedContactEmail(t, sender, "anna@steireif.net")
	e.participate(t, anchor, sender, "from", nil)

	got, err := e.store(nil).ReplyRecipientFor(e.as(principal.RowScopeAll), anchor, nil)
	if err != nil {
		t.Fatalf("ReplyRecipientFor: %v", err)
	}
	if got.FirstName != "Anna" {
		t.Errorf("first name = %q, want Anna — the domain appears in this name, "+
			"but not as the word a greeting would take", got.FirstName)
	}
}

// seedNamedContact writes a contact the way the contacts surface leaves one, with no
// conversation attached: a note is filed on them afterwards.
func (e *sendEnv) seedNamedContact(t *testing.T, name string) ids.UUID {
	t.Helper()
	contact := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO contact (id, full_name, owner_id, source, captured_by)
		 VALUES ($1, $2, $3, 'manual', 'human:x')`, contact, name, e.rep); err != nil {
		t.Fatalf("seeding the contact: %v", err)
	}
	return contact
}

// noteFiledOn logs a note through the store's own writer, linked to the given
// records. A note carries no participants, which is the shape under test.
func (e *sendEnv) noteFiledOn(ctx context.Context, t *testing.T, links ...ActivityLinkInput) ids.ActivityID {
	t.Helper()
	subject, body := "Call notes", "Asked for the revised quote."
	in, err := LogActivityInputFrom(activitiesapi.CreateActivityRequest{
		Kind: "note", Subject: &subject, Body: &body, Source: "manual",
	})
	if err != nil {
		t.Fatalf("LogActivityInputFrom: %v", err)
	}
	in.Links = links
	note, _, err := e.store(nil).LogActivity(ctx, in)
	if err != nil {
		t.Fatalf("logging the note: %v", err)
	}
	return ids.From[ids.ActivityKind](ids.UUID(note.Id))
}

func TestReplyingToANoteIsAddressedToTheContactItIsFiledOn(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	buyer := e.seedNamedContact(t, "Dietmar Rietsch")
	e.seedContactEmail(t, buyer, "dietmar@buyer.test")
	note := e.noteFiledOn(ctx, t, ActivityLinkInput{EntityType: "contact", EntityID: buyer})

	got := recipientOf(ctx, t, e.handlers(ourDomain{suffix: "@demo.test"}), note)
	if got.Address != "dietmar@buyer.test" {
		t.Errorf("address = %q, want dietmar@buyer.test — the note sits on him and the composer left To empty", got.Address)
	}
	if got.FullName != "Dietmar Rietsch" {
		t.Errorf("full name = %q, want Dietmar Rietsch", got.FullName)
	}
}

func TestReplyingToANoteFiledOnlyOnACompanyOffersNoAddress(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	company := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO company (id, display_name, source, captured_by)
		 VALUES ($1, 'Buyer GmbH', 'manual', 'human:x')`, company); err != nil {
		t.Fatalf("seeding the company: %v", err)
	}
	note := e.noteFiledOn(ctx, t, ActivityLinkInput{EntityType: "company", EntityID: company})

	got := recipientOf(ctx, t, e.handlers(ourDomain{suffix: "@demo.test"}), note)
	if got.Address != "" {
		t.Errorf("address = %q, want empty — a company is nobody to write to", got.Address)
	}
}

func TestAnAutomationDraftingFromANoteStillHasNoReplyAddress(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	buyer := e.seedNamedContact(t, "Dietmar Rietsch")
	e.seedContactEmail(t, buyer, "dietmar@buyer.test")
	note := e.noteFiledOn(ctx, t, ActivityLinkInput{EntityType: "contact", EntityID: buyer})

	// ReplyAddressFor is the call the automation adapter makes. It stages a
	// draft nobody reads before it is queued, so a note stays unanswerable.
	covers, err := ourDomain{suffix: "@demo.test"}.Covers(ctx)
	if err != nil {
		t.Fatalf("reading the colleague predicate: %v", err)
	}
	_, err = e.store(nil).ReplyAddressFor(ctx, note, covers)
	if _, ok := errors.AsType[*NoReplyAddressError](err); !ok {
		t.Fatalf("ReplyAddressFor on a note → %v, want NoReplyAddressError", err)
	}
}

func TestANoteOffersNoAddressOfAContactTheCallerCannotRead(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	readable := e.seedNamedContact(t, "Anne Wiegert")
	note := e.noteFiledOn(ctx, t, ActivityLinkInput{EntityType: "contact", EntityID: readable})

	// Captured privately by somebody else and filed on the note EARLIER than
	// the readable contact, so the ranking prefers them and only the row
	// scope keeps their address out of the To field.
	private := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO contact (id, full_name, owner_id, visibility, source, captured_by)
		 VALUES ($1, 'Dietmar Rietsch', $2, 'owner', 'manual', 'human:x')`,
		private, e.other); err != nil {
		t.Fatalf("seeding the owner-private contact: %v", err)
	}
	e.seedContactEmail(t, private, "dietmar@buyer.test")
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO activity_link (activity_id, entity_type, contact_id, created_at)
		 VALUES ($1, 'contact', $2, now() - interval '1 hour')`, note, private); err != nil {
		t.Fatalf("filing the note on the private contact: %v", err)
	}

	got := recipientOf(ctx, t, e.handlers(ourDomain{suffix: "@demo.test"}), note)
	if got.Address == "dietmar@buyer.test" || got.FullName == "Dietmar Rietsch" {
		t.Fatalf("got name %q address %q — the privately captured contact leaked through a note",
			got.FullName, got.Address)
	}
	if got.Address != "" {
		t.Errorf("address = %q, want empty — the readable contact has no address on file", got.Address)
	}
}

func TestANoteFiledOnAColleaguesAddressOffersNone(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	// The rep's own login address, off the registered domain, so only the
	// seat check can tell this contact is one of us.
	colleague := e.seedNamedContact(t, "Sofia Meier")
	e.seedContactEmail(t, colleague, "rep-"+e.rep.String()+"@send.test")
	note := e.noteFiledOn(ctx, t, ActivityLinkInput{EntityType: "contact", EntityID: colleague})

	got := recipientOf(ctx, t, e.handlers(ourDomain{suffix: "@demo.test"}), note)
	if got.Address != "" {
		t.Errorf("address = %q, want empty — the note sits on a colleague's seat address", got.Address)
	}
}

func TestAnEmailWithNoParticipantsIsNotAddressedToItsLinkedContact(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	anchor := e.seedAnchor(t, "", "")
	about := e.linkContact(t, anchor, "Dietmar Rietsch")
	e.seedContactEmail(t, about, "dietmar@buyer.test")

	// A link on a message says who it is about, not who it was with; only a
	// note's link is read as the addressee.
	got := recipientOf(ctx, t, e.handlers(ourDomain{suffix: "@demo.test"}), anchor)
	if got.Address != "" {
		t.Errorf("address = %q, want empty — only a note falls back to its linked contact", got.Address)
	}
}

func TestANoteFiledOnTwoContactsLeavesTheChoiceToTheRep(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	buyer := e.seedNamedContact(t, "Dietmar Rietsch")
	e.seedContactEmail(t, buyer, "dietmar@buyer.test")
	champion := e.seedNamedContact(t, "Anne Wiegert")
	e.seedContactEmail(t, champion, "anne@buyer.test")
	note := e.noteFiledOn(ctx, t,
		ActivityLinkInput{EntityType: "contact", EntityID: buyer},
		ActivityLinkInput{EntityType: "contact", EntityID: champion})

	got := recipientOf(ctx, t, e.handlers(ourDomain{suffix: "@demo.test"}), note)
	if got.Address != "" {
		t.Errorf("address = %q, want empty — two contacts on one note is not one addressee", got.Address)
	}
}

func TestANoteFiledOnASharedMailboxOffersNoAddress(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	// One readable contact, so only the shared-mailbox verdict keeps the
	// role address out of the To field.
	mailbox := e.seedNamedContact(t, "Buyer Sales")
	e.seedContactEmail(t, mailbox, "info@buyer.test")
	note := e.noteFiledOn(ctx, t, ActivityLinkInput{EntityType: "contact", EntityID: mailbox})

	got := recipientOf(ctx, t, e.handlers(ourDomain{suffix: "@demo.test"}), note)
	if got.Address != "" {
		t.Errorf("address = %q, want empty — a shared mailbox is nobody a rep replies to by default", got.Address)
	}
}

func TestATaskFiledOnlyOnAContactTheCallerCannotReadOffersNoAddress(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	private := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO contact (id, full_name, owner_id, visibility, source, captured_by)
		 VALUES ($1, 'Dietmar Rietsch', $2, 'owner', 'manual', 'human:x')`, private, e.other); err != nil {
		t.Fatalf("seeding the owner-private contact: %v", err)
	}
	e.seedContactEmail(t, private, "dietmar@buyer.test")
	// Filed on a company too, so the task stays in reach while its contact is not.
	company := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO company (id, display_name, source, captured_by) VALUES ($1, 'Buyer GmbH', 'manual', 'human:x')`, company); err != nil {
		t.Fatalf("seeding the company: %v", err)
	}
	task := ids.New[ids.ActivityKind]()
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'task', 'Send the revised quote', now(), 'manual', 'human:x')`, task); err != nil {
		t.Fatalf("seeding the task: %v", err)
	}
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO activity_link (activity_id, entity_type, contact_id, company_id)
		VALUES ($1, 'contact', $2, NULL), ($1, 'company', NULL, $3)`, task, private, company); err != nil {
		t.Fatalf("filing the task: %v", err)
	}

	if got := recipientOf(ctx, t, e.handlers(ourDomain{suffix: "@demo.test"}), task); got.Address != "" {
		t.Errorf("address = %q, want empty — the only linked contact is private to somebody else", got.Address)
	}
}

func TestSenderContactsNamesTheFromParticipantNotTheCopiedOne(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")
	copied := e.linkContact(t, anchor, "Anne Wiegert")
	e.participate(t, anchor, copied, "cc", nil)
	sender := e.linkContact(t, anchor, "Dietmar Rietsch")
	e.seedContactEmail(t, sender, "dietmar@buyer.test")
	e.participate(t, anchor, sender, "from", nil)
	bare := e.seedAnchor(t, "", "")

	ctx := e.as(principal.RowScopeAll)
	got, err := e.store(nil).SenderContacts(ctx, []ids.UUID{anchor.UUID, bare.UUID})
	if err != nil {
		t.Fatalf("SenderContacts: %v", err)
	}
	if got[anchor.UUID] != sender {
		t.Errorf("sender = %v, want the from participant %v", got[anchor.UUID], sender)
	}
	if _, ok := got[bare.UUID]; ok {
		t.Errorf("a message with no from participant has a sender entry: %v", got[bare.UUID])
	}
	to, err := e.store(nil).ReplyAddresseeFor(ctx, anchor, nil)
	if err != nil {
		t.Fatalf("ReplyAddresseeFor: %v", err)
	}
	if to.ContactID != sender.String() {
		t.Errorf("delivered-to contact = %q, want %v", to.ContactID, sender)
	}
}

func TestSenderContactsAnswersNothingForAnActivityTheCallerCannotRead(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")
	sender := e.linkContact(t, anchor, "Dietmar Rietsch")
	e.participate(t, anchor, sender, "from", nil)
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE activity SET audience = 'participants' WHERE id = $1`, anchor); err != nil {
		t.Fatalf("limiting the audience: %v", err)
	}

	got, err := e.store(nil).SenderContacts(e.as(principal.RowScopeAll), []ids.UUID{anchor.UUID})
	if err != nil {
		t.Fatalf("SenderContacts: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("senders = %v, want none for an activity whose content the caller cannot read", got)
	}
}

func TestAReadableCopiedContactIsNotTheAddresseeWhenTheSenderIsPrivate(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")
	readable := e.linkContact(t, anchor, "Anne Wiegert")
	e.seedContactEmail(t, readable, "anne@buyer.test")
	e.participate(t, anchor, readable, "cc", nil)
	private := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO contact (id, full_name, owner_id, visibility, source, captured_by)
		 VALUES ($1, 'Dietmar Rietsch', $2, 'owner', 'manual', 'human:x')`,
		private, e.other); err != nil {
		t.Fatalf("seeding the owner-private contact: %v", err)
	}
	e.participate(t, anchor, private, "from", nil)

	got, err := e.store(nil).ReplyAddresseeFor(e.as(principal.RowScopeAll), anchor, nil)
	if err != nil {
		t.Fatalf("ReplyAddresseeFor: %v", err)
	}
	if got.Address != "anne@buyer.test" || got.ContactID != "" {
		t.Errorf("delivered to %q with contact id %q, want the readable address and no addressee id", got.Address, got.ContactID)
	}
}
