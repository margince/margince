// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The vCard near-match review loop against a real database: the import
// refuses the near-match, the refusal becomes ONE durable proposal however
// often the same card is uploaded, approving it creates the contact through
// the real writer, and a decline is remembered against the card's identity.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The existing contact's address and the card's: SAME name, different
// address. An exact email match is merged outright; the near-match the
// import refuses to create is the name collision with no shared key.
const (
	existingContactEmail = "anna.weber@example.com"
	reviewedCardEmail    = "a.weber@webers.example"
)

// reviewedCard is the card that collides on the name with a contact the
// workspace already holds — the shape the import refuses to create.
func reviewedCard() contacts.VCardEntry {
	return contacts.VCardEntry{
		FullName: "Anna Weber",
		Company:  "Weber Consulting",
		Emails:   []contacts.VCardChannel{{Value: reviewedCardEmail, Kind: "work"}},
	}
}

// seedNearMatch writes the existing contact through the real writer and
// answers the import's review verdict for the given card, which must
// resemble them by name.
func seedNearMatch(ctx context.Context, t *testing.T, e *integration.Env, card contacts.VCardEntry) *ids.ContactID {
	t.Helper()
	if _, err := e.Contacts.CreateContact(ctx, contacts.CreateContactInput{
		FullName: "Anna Weber", Source: "manual",
		Emails: []contacts.ContactEmailInput{{Email: existingContactEmail, EmailType: "work", IsPrimary: true}},
	}); err != nil {
		t.Fatalf("seeding the existing contact: %v", err)
	}
	results, err := e.Contacts.ImportVCards(ctx, []contacts.VCardEntry{card})
	if err != nil {
		t.Fatalf("importing the near-match card: %v", err)
	}
	if len(results) != 1 || results[0].Outcome != contacts.VCardNeedsReview {
		t.Fatalf("import outcome = %+v, want the one needs_review refusal", results)
	}
	return results[0].ContactID
}

func TestAVCardNearMatchBecomesOneDurableProposal(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	candidate := seedNearMatch(ctx, t, e, reviewedCard())
	if candidate == nil {
		t.Fatal("the import named no visible candidate for an admin importer")
	}

	stage := VCardCreateStager(e.Pool)
	if err := stage(ctx, reviewedCard(), candidate); err != nil {
		t.Fatalf("staging the review: %v", err)
	}
	// The same card again — a re-uploaded file — joins the pending question
	// rather than asking it twice.
	if err := stage(ctx, reviewedCard(), candidate); err != nil {
		t.Fatalf("re-staging the review: %v", err)
	}

	svc := NewApprovalsServiceWithEffects(e.Pool)
	status := "pending"
	kind := vcardCreateKind
	rows, _, err := svc.ListWire(ctx, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil {
		t.Fatalf("listing the staged reviews: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("pending vcard_create proposals = %d, want the one joined question", len(rows))
	}
	// The uploaded card is one member's own address book: a colleague with
	// every create grant still reads nothing. Self-only is what keeps a
	// third party's contact data from becoming workspace-readable by upload.
	colleague := e.As(e.Rep1, nil, integration.AdminPerms)
	overShoulder, _, err := svc.ListWire(colleague, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil {
		t.Fatalf("listing as a colleague: %v", err)
	}
	if len(overShoulder) != 0 {
		t.Errorf("a colleague read %d of the importer's card proposals, want none", len(overShoulder))
	}

	if _, err := svc.Decide(ctx, ids.From[ids.ApprovalKind](ids.UUID(rows[0].Id)), true, nil); err != nil {
		t.Fatalf("approving the create: %v", err)
	}
	var created int
	if err := e.Pool.QueryRow(ctx,
		`SELECT count(*) FROM contact p JOIN contact_email pe ON pe.contact_id = p.id
		  WHERE lower(pe.email) = $1`, reviewedCardEmail).Scan(&created); err != nil {
		t.Fatalf("counting contacts holding the card's address: %v", err)
	}
	if created != 1 {
		t.Errorf("contacts holding the card's own address %s = %d, want exactly the approved create", reviewedCardEmail, created)
	}
	// The other half of the release: the employer edge, through to the
	// company the card named.
	var employed int
	if err := e.Pool.QueryRow(ctx, `
		SELECT count(*) FROM relationship r
		  JOIN company o ON o.id = r.company_id
		  JOIN contact_email pe ON pe.contact_id = r.contact_id
		 WHERE r.kind = 'employment' AND lower(pe.email) = $1
		   AND o.display_name = 'Weber Consulting'`, reviewedCardEmail).Scan(&employed); err != nil {
		t.Fatalf("counting the employment edge: %v", err)
	}
	if employed != 1 {
		t.Errorf("employment edges to Weber Consulting = %d, want the card's one", employed)
	}
}

// companyLessReviewedCard is a near-match with no COMPANY line at all — an email
// still gives it real addressing, but the identity asserts company too
// (as the empty string), and the staged payload must carry that same key or
// the engine's containment check refuses the mismatch.
func companyLessReviewedCard() contacts.VCardEntry {
	return contacts.VCardEntry{
		FullName: "Anna Weber",
		Emails:   []contacts.VCardChannel{{Value: reviewedCardEmail, Kind: "work"}},
	}
}

func TestACardNamingNoCompanyCanStillBeStaged(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	candidate := seedNearMatch(ctx, t, e, companyLessReviewedCard())

	stage := VCardCreateStager(e.Pool)
	if err := stage(ctx, companyLessReviewedCard(), candidate); err != nil {
		t.Fatalf("staging a card naming no company: %v", err)
	}

	// A staging error nil does not, by itself, prove a decidable row exists —
	// StageUnlessDeclined can also settle onto a prior decline with no new
	// row. The reader this bug affected needs the review IN THEIR QUEUE.
	svc := NewApprovalsServiceWithEffects(e.Pool)
	status, kind := "pending", vcardCreateKind
	rows, _, err := svc.ListWire(ctx, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil {
		t.Fatalf("listing the staged review: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("pending vcard_create proposals = %d, want the one company-less review", len(rows))
	}

	// The release half is the one company-less cards exercise differently: no
	// company to attach means no employment edge, which is a distinct code
	// path from the company-present create the sibling test already covers.
	if _, err := svc.Decide(ctx, ids.From[ids.ApprovalKind](ids.UUID(rows[0].Id)), true, nil); err != nil {
		t.Fatalf("approving the company-less create: %v", err)
	}
	var created, employed int
	if err := e.Pool.QueryRow(ctx,
		`SELECT count(*) FROM contact p JOIN contact_email pe ON pe.contact_id = p.id
		  WHERE lower(pe.email) = $1`, reviewedCardEmail).Scan(&created); err != nil {
		t.Fatalf("counting contacts holding the card's address: %v", err)
	}
	if created != 1 {
		t.Errorf("contacts holding %s = %d, want exactly the approved create", reviewedCardEmail, created)
	}
	if err := e.Pool.QueryRow(ctx, `
		SELECT count(*) FROM relationship r
		  JOIN contact_email pe ON pe.contact_id = r.contact_id
		 WHERE r.kind = 'employment' AND lower(pe.email) = $1`, reviewedCardEmail).Scan(&employed); err != nil {
		t.Fatalf("counting employment edges: %v", err)
	}
	if employed != 0 {
		t.Errorf("employment edges for a card naming no company = %d, want none", employed)
	}
}

// vacuousReviewedCard names a contact and nothing else — no email, no
// company. Without a subject folded into the identity, this would
// collapse to the bare name alone — exactly what two DIFFERENT workspace
// members could independently produce for two DIFFERENT contacts who share
// that name.
func vacuousReviewedCard() contacts.VCardEntry {
	return contacts.VCardEntry{FullName: "Priya Raghunathan"}
}

// A card's identity is scoped to the SUBJECT who staged it (vcard_create is
// self-only: nobody but the importer may read or decide their own upload),
// and the engine's identity-keyed supersession carries no subject filter of
// its own — it trusts the caller's identity to already be collision-proof.
// A name-only card is the sharpest version of that trust failing: nothing
// but staged_by distinguishes "Priya Raghunathan, no email, no company" in
// one member's address book from another member's. Two members staging
// that same bare name must not see one of their reviews withdrawn out from
// under them.
//
// The two cards also carry different candidates, so their PAYLOADS differ
// (and so join on neither the same diff hash nor the same row) independent
// of staged_by — isolating the identity-keyed supersession path this test
// is actually about from the engine's separate diff-hash join step, which
// this kind's staged_by field also happens to disambiguate but which no
// self-only kind's join is scoped by on its own.
func TestAVacuousCardDoesNotSupersedeAnotherSubjectsPendingReview(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	adminCtx := e.Admin()
	repCtx := e.As(e.Rep1, nil, integration.AdminPerms)

	adminCandidate, err := e.Contacts.CreateContact(adminCtx, contacts.CreateContactInput{FullName: "A Different Priya", Source: "manual"})
	if err != nil {
		t.Fatalf("seeding the admin's candidate: %v", err)
	}
	adminCandidateID := ids.From[ids.ContactKind](ids.UUID(adminCandidate.Id))

	stage := VCardCreateStager(e.Pool)
	if err := stage(adminCtx, vacuousReviewedCard(), &adminCandidateID); err != nil {
		t.Fatalf("admin staging the vacuous card: %v", err)
	}
	if err := stage(repCtx, vacuousReviewedCard(), nil); err != nil {
		t.Fatalf("rep staging the same vacuous card: %v", err)
	}

	svc := NewApprovalsServiceWithEffects(e.Pool)
	status, kind := "pending", vcardCreateKind
	adminRows, _, err := svc.ListWire(adminCtx, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil {
		t.Fatalf("listing the admin's reviews: %v", err)
	}
	if len(adminRows) != 1 {
		t.Errorf("admin's pending vcard_create reviews = %d, want the one they staged — a colleague's later upload must not withdraw it", len(adminRows))
	}
	repRows, _, err := svc.ListWire(repCtx, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil {
		t.Fatalf("listing the rep's reviews: %v", err)
	}
	if len(repRows) != 1 {
		t.Errorf("rep's pending vcard_create reviews = %d, want the one they staged", len(repRows))
	}
}

// The two tests above give each member a different candidate so their
// PAYLOADS differ regardless of staged_by, isolating the identity-keyed
// supersession path. This one closes the gap that leaves: the SAME
// candidate (both nil — neither importer sees a near-match) means the only
// thing that can still make two members' payloads diverge is staged_by
// itself, which is exactly what the engine's separate diff-hash JOIN step
// would otherwise ignore.
func TestATwoMembersCardsWithNoCandidateDoNotJoinIntoOneReview(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	adminCtx := e.Admin()
	repCtx := e.As(e.Rep1, nil, integration.AdminPerms)

	stage := VCardCreateStager(e.Pool)
	if err := stage(adminCtx, coworkerNamedCard(), nil); err != nil {
		t.Fatalf("admin staging their card: %v", err)
	}
	if err := stage(repCtx, coworkerNamedCard(), nil); err != nil {
		t.Fatalf("rep staging the identical card: %v", err)
	}

	svc := NewApprovalsServiceWithEffects(e.Pool)
	status, kind := "pending", vcardCreateKind
	adminRows, _, err := svc.ListWire(adminCtx, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil {
		t.Fatalf("listing the admin's reviews: %v", err)
	}
	if len(adminRows) != 1 {
		t.Errorf("admin's pending vcard_create reviews = %d, want the one they staged — the rep's identical upload must not join it", len(adminRows))
	}
	repRows, _, err := svc.ListWire(repCtx, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil {
		t.Fatalf("listing the rep's reviews: %v", err)
	}
	if len(repRows) != 1 {
		t.Errorf("rep's pending vcard_create reviews = %d, want their own review, not the admin's joined row (which self-only hides from them)", len(repRows))
	}
}

// coworkerNamedCard names a contact AND a company — real addressing, not the
// bare-name shape above — because the fix under test is not "vacuous cards
// get special treatment", it is "every card's identity is subject-scoped".
// A name and an employer are both facts a coworker could read off a business
// card or a signature block, so a value-derived identity built from card
// fields alone is guessable no matter how many of them are populated.
func coworkerNamedCard() contacts.VCardEntry {
	return contacts.VCardEntry{FullName: "Jan Kowalski", Company: "Acme GmbH"}
}

// The harder case behind the one above: two DIFFERENT contacts who both work
// at the same company and share a name are not a hypothetical the fix
// happens to miss — they are exactly what an attacker with contact:create
// need only observe (or guess) to reproduce another member's card byte for
// byte, if company alone still discriminated the identity.
func TestATwoFieldCardDoesNotSupersedeAnotherSubjectsPendingReview(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	adminCtx := e.Admin()
	repCtx := e.As(e.Rep1, nil, integration.AdminPerms)

	adminCandidate, err := e.Contacts.CreateContact(adminCtx, contacts.CreateContactInput{FullName: "A Different Jan Kowalski", Source: "manual"})
	if err != nil {
		t.Fatalf("seeding the admin's candidate: %v", err)
	}
	adminCandidateID := ids.From[ids.ContactKind](ids.UUID(adminCandidate.Id))

	stage := VCardCreateStager(e.Pool)
	if err := stage(adminCtx, coworkerNamedCard(), &adminCandidateID); err != nil {
		t.Fatalf("admin staging their card: %v", err)
	}
	if err := stage(repCtx, coworkerNamedCard(), nil); err != nil {
		t.Fatalf("rep staging the same name-and-company card: %v", err)
	}

	svc := NewApprovalsServiceWithEffects(e.Pool)
	status, kind := "pending", vcardCreateKind
	adminRows, _, err := svc.ListWire(adminCtx, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil {
		t.Fatalf("listing the admin's reviews: %v", err)
	}
	if len(adminRows) != 1 {
		t.Errorf("admin's pending vcard_create reviews = %d, want the one they staged — a coworker sharing this card's name and company must not withdraw it", len(adminRows))
	}
	repRows, _, err := svc.ListWire(repCtx, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil {
		t.Fatalf("listing the rep's reviews: %v", err)
	}
	if len(repRows) != 1 {
		t.Errorf("rep's pending vcard_create reviews = %d, want the one they staged", len(repRows))
	}
}

func TestADeclinedVCardReviewIsNotReAsked(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	candidate := seedNearMatch(ctx, t, e, reviewedCard())

	stage := VCardCreateStager(e.Pool)
	if err := stage(ctx, reviewedCard(), candidate); err != nil {
		t.Fatalf("staging the review: %v", err)
	}
	svc := NewApprovalsServiceWithEffects(e.Pool)
	status, kind := "pending", vcardCreateKind
	rows, _, err := svc.ListWire(ctx, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil || len(rows) != 1 {
		t.Fatalf("staged reviews = %d (err %v), want 1", len(rows), err)
	}
	if _, err := svc.Decide(ctx, ids.From[ids.ApprovalKind](ids.UUID(rows[0].Id)), false, nil); err != nil {
		t.Fatalf("declining the create: %v", err)
	}

	// The same card in tomorrow's upload: the decline is remembered against
	// the card's identity, and the question is not asked again.
	if err := stage(ctx, reviewedCard(), candidate); err != nil {
		t.Fatalf("re-staging after the decline: %v", err)
	}
	rows, _, err = svc.ListWire(ctx, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil {
		t.Fatalf("re-listing: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("a declined card was re-proposed: %d pending rows", len(rows))
	}
}

// The modify-then-approve arm can rewrite the payload, and the generic edit
// gate only pins entity references — so the kind's own precheck must refuse
// an edit that dropped the card, while the proposal is still pending and
// re-decidable. Without it the approval would commit and create a contact
// with no name.
func TestAnEditThatDropsTheCardIsRefusedWhileStillPending(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	candidate := seedNearMatch(ctx, t, e, reviewedCard())
	stage := VCardCreateStager(e.Pool)
	if err := stage(ctx, reviewedCard(), candidate); err != nil {
		t.Fatalf("staging the review: %v", err)
	}
	svc := NewApprovalsServiceWithEffects(e.Pool)
	status, kind := "pending", vcardCreateKind
	rows, _, err := svc.ListWire(ctx, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil || len(rows) != 1 {
		t.Fatalf("staged reviews = %d (err %v), want 1", len(rows), err)
	}
	id := ids.From[ids.ApprovalKind](ids.UUID(rows[0].Id))

	gutted := []byte(`{"full_name":"anna weber","emails":"` + reviewedCardEmail + `"}`)
	if _, err := svc.DecideEdited(ctx, id, gutted); err == nil {
		t.Fatal("an edit with no card was approved")
	}
	after, _, err := svc.ListWire(ctx, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil {
		t.Fatalf("re-listing: %v", err)
	}
	if len(after) != 1 {
		t.Errorf("the refused edit left %d pending rows, want the proposal still decidable", len(after))
	}
	var nameless int
	if err := e.Pool.QueryRow(ctx,
		`SELECT count(*) FROM contact WHERE trim(full_name) = ''`).Scan(&nameless); err != nil {
		t.Fatal(err)
	}
	if nameless != 0 {
		t.Errorf("a contact with no name exists: %d", nameless)
	}
}

func TestAcceptingAVCardReviewForSomebodyWhoBecameALeadCreatesNothing(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	candidate := seedNearMatch(ctx, t, e, reviewedCard())
	if err := VCardCreateStager(e.Pool)(ctx, reviewedCard(), candidate); err != nil {
		t.Fatalf("staging the review: %v", err)
	}
	// The lead arrives while the review waits on its decider.
	lead, _, err := e.Contacts.CreateLead(ctx, contacts.CreateLeadInput{FullName: new("Anna Weber"), Email: new(reviewedCardEmail), Source: "manual"})
	if err != nil {
		t.Fatalf("creating the lead: %v", err)
	}
	svc := NewApprovalsServiceWithEffects(e.Pool)
	status, kind := "pending", vcardCreateKind
	rows, _, err := svc.ListWire(ctx, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
	if err != nil || len(rows) != 1 {
		t.Fatalf("pending reviews: %d, %v", len(rows), err)
	}
	_, err = svc.Decide(ctx, ids.From[ids.ApprovalKind](ids.UUID(rows[0].Id)), true, nil)
	held, ok := errors.AsType[*contacts.LeadHoldsIdentityError](err)
	if !ok || len(held.LeadIDs) != 1 || held.LeadIDs[0].UUID != ids.UUID(lead.Id) {
		t.Fatalf("accepting a card for a live lead: %v", err)
	}
	var created int
	if err := e.Pool.QueryRow(ctx, `SELECT count(*) FROM contact_email WHERE lower(email) = $1`, reviewedCardEmail).Scan(&created); err != nil {
		t.Fatal(err)
	}
	if created != 0 {
		t.Errorf("a refused accept left %d contacts holding the lead's address", created)
	}
}

// What read_approval tells an agent about a waiting vCard card: the contact it
// resembles, when the caller may read that contact, and nothing otherwise.

// stagedCardFor stages the review card as reader's own upload and answers the
// pending approval's id.
func stagedCardFor(reader context.Context, t *testing.T, e *integration.Env, candidate *ids.ContactID) ids.UUID {
	t.Helper()
	if err := VCardCreateStager(e.Pool)(reader, reviewedCard(), candidate); err != nil {
		t.Fatalf("staging the review: %v", err)
	}
	var id ids.UUID
	if err := e.Pool.QueryRow(e.Admin(), `SELECT id FROM approval WHERE kind = $1 AND status = 'pending'`, vcardCreateKind).Scan(&id); err != nil {
		t.Fatalf("finding the one pending card: %v", err)
	}
	return id
}

// importerSeat is the seat an agent acting for the member reads with. The card
// is addressed to the member it is on behalf of.
func importerSeat(t *testing.T, e *integration.Env) context.Context {
	t.Helper()
	seat, _, err := withGhostOwnerAsSubject(e.As(e.Rep1, nil, integration.AdminPerms))
	if err != nil {
		t.Fatal(err)
	}
	return seat
}

func seedResembledContact(t *testing.T, e *integration.Env) ids.ContactID {
	t.Helper()
	created, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{
		FullName: "Anna Weber", Source: "manual",
		Emails: []contacts.ContactEmailInput{{Email: existingContactEmail, EmailType: "work", IsPrimary: true}},
	})
	if err != nil {
		t.Fatalf("seeding the existing contact: %v", err)
	}
	return ids.From[ids.ContactKind](ids.UUID(created.Id))
}

// candidateAgent is an agent acting for the importing member, with the given
// permissions: the reader the candidate rules are written for.
func candidateAgent(t *testing.T, e *integration.Env, perms principal.Permissions) context.Context {
	t.Helper()
	return e.AgentFor(t, e.Rep1, nil, perms)
}

func vcardInbox(e *integration.Env) approvalInbox {
	return approvalInbox{svc: NewApprovalsServiceWithEffects(e.Pool), contacts: newContactsStore(e.DB())}
}

// A card names the contact it resembles only to a caller who may read that
// contact. Otherwise the card reads as one with no candidate: no
// alternative, and no id left in the staged change.
func TestReadApprovalShowsAVCardCandidateOnlyToACallerWhoMayReadIt(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		hide  string
		shown bool
	}{
		{name: "readable", shown: true},
		{
			name: "restricted",
			hide: `INSERT INTO communication_suppression (contact_id, kind, source, captured_by, decided_by_level)
				VALUES ($1, 'processing_restriction', 'test', 'human:test', 'subject')`,
		},
		{
			name: "a colleague's capture-private contact",
			hide: `UPDATE contact SET visibility = 'owner', owner_id = $2 WHERE id = $1`,
		},
		{name: "archived or merged away", hide: `UPDATE contact SET archived_at = now() WHERE id = $1`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := integration.Setup(t)
			member := importerSeat(t, e)
			existing := seedResembledContact(t, e)
			id := stagedCardFor(member, t, e, &existing)
			if tc.hide != "" {
				args := []any{existing.UUID}
				if strings.Contains(tc.hide, "$2") {
					args = append(args, e.Rep2)
				}
				e.WsExec(t, tc.hide, args...)
			}
			reader := candidateAgent(t, e, integration.AdminPerms)
			read, err := vcardInbox(e).ReadApproval(reader, id)
			if err != nil {
				t.Fatal(err)
			}
			named := strings.Contains(string(read.ProposedChange), existing.String())
			if tc.shown {
				want := agents.MergeAlternative{ContactID: existing.UUID, ContactName: "Anna Weber"}
				if read.MergeCandidate == nil || *read.MergeCandidate != want || !named {
					t.Fatalf("candidate = %+v, id kept = %v, want %+v and the id kept", read.MergeCandidate, named, want)
				}
				return
			}
			if read.MergeCandidate != nil || named {
				t.Errorf("%s: candidate = %+v, id in the staged change = %v, want neither", tc.name, read.MergeCandidate, named)
			}
		})
	}
}

func TestReadApprovalOffersNoMergeForACardWithNoCandidate(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	member := importerSeat(t, e)
	id := stagedCardFor(member, t, e, nil)

	read, err := vcardInbox(e).ReadApproval(member, id)
	if err != nil {
		t.Fatal(err)
	}
	if read.MergeCandidate != nil {
		t.Errorf("merge candidate = %+v, want none for a card resembling no contact", read.MergeCandidate)
	}
}

func TestReadApprovalFailsWhenTheCandidateCannotBeLookedUp(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	member := importerSeat(t, e)
	existing := seedResembledContact(t, e)
	id := stagedCardFor(member, t, e, &existing)
	dead, err := testdb.OwnPool(member, e.Pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	dead.Close()
	inbox := vcardInbox(e)
	inbox.contacts = newContactsStore(InstallationDB(dead))

	if read, err := inbox.ReadApproval(member, id); err == nil {
		t.Fatalf("read answered %+v, want the lookup failure rather than a card with no merge option", read)
	}
}

// Approving through the tool still creates the separate contact, and the
// decision's answer carries no candidate the caller may not read.
func TestApprovingAVCardCardThroughTheToolCreatesASeparateContact(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	member := importerSeat(t, e)
	existing := seedResembledContact(t, e)
	id := stagedCardFor(member, t, e, &existing)
	e.WsExec(t, `INSERT INTO communication_suppression (contact_id, kind, source, captured_by, decided_by_level)
		VALUES ($1, 'processing_restriction', 'test', 'human:test', 'subject')`, existing.UUID)

	decided, err := vcardInbox(e).DecideApproval(candidateAgent(t, e, integration.AdminPerms), id, true, "")
	if err != nil {
		t.Fatalf("approving through the tool: %v", err)
	}
	if strings.Contains(string(decided.ProposedChange), existing.String()) {
		t.Errorf("the decision's answer names a restricted candidate: %s", decided.ProposedChange)
	}
	var withCardAddress, total int
	if err := e.Pool.QueryRow(e.Admin(), `SELECT count(*) FROM contact_email WHERE lower(email) = $1`, reviewedCardEmail).Scan(&withCardAddress); err != nil {
		t.Fatal(err)
	}
	if err := e.Pool.QueryRow(e.Admin(), `SELECT count(*) FROM contact WHERE full_name = 'Anna Weber'`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if withCardAddress != 1 || total != 2 {
		t.Errorf("after approving: contacts holding the card's address = %d, Anna Weber contacts = %d, want 1 and 2 (a separate contact)", withCardAddress, total)
	}
}
