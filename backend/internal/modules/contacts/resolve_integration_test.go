// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

// Batch identity resolution over a real migrated Postgres. The translation
// rules are unit-tested against the ladder's own result types (resolve_test.go);
// what only a database can show is that the ladder is actually being ASKED the
// right question — that an address the caller sent reaches the exact tier, that
// a company is found by a domain nobody typed as one, and that the two
// halves of a mixed batch line up with the candidates that produced them.

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestResolveFindsAContactByAClaimedAddress(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	contact, _ := e.seedEmployedContact(ctx, t, "Anna Weber", "anna@acme.example", "Acme GmbH", "acme.example")

	out, err := e.store.Resolve(ctx, []ResolveCandidate{
		{Kind: ResolveContact, Name: "A. Weber", Emails: []string{"ANNA@acme.example"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if len(out) != 1 || len(out[0].Refs) != 1 {
		t.Fatalf("got %+v, want one answer naming one contact", out)
	}
	if out[0].Refs[0].ID != contact.UUID {
		t.Errorf("resolved to %s, want the seeded contact %s", out[0].Refs[0].ID, contact.UUID)
	}
	if out[0].Refs[0].MatchedOn != LaneEmail || !out[0].Refs[0].Exact {
		t.Errorf("ref = %+v, want an exact hit on the address lane", out[0].Refs[0])
	}
}

// A contact create refuses an address a live lead holds. The check an agent
// runs before that create names the lead rather than answering "free".
func TestResolveNamesTheLiveLeadThatHoldsAContactsAddress(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	lead, _, err := e.store.CreateLead(ctx, CreateLeadInput{
		FullName: new("Lena Hafen"), Email: new("lena@hafenkontor.example"), Source: "manual",
	})
	if err != nil {
		t.Fatalf("CreateLead: %v", err)
	}

	out, err := e.store.Resolve(ctx, []ResolveCandidate{
		{Kind: ResolveContact, Name: "Lena Hafen", Emails: []string{"LENA@hafenkontor.example"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if len(out) != 1 || len(out[0].Refs) != 1 {
		t.Fatalf("got %+v, want one answer naming the lead", out)
	}
	ref := out[0].Refs[0]
	if ref.Kind != ResolveLead || ref.ID.String() != lead.Id.String() || !ref.Exact || ref.MatchedOn != LaneEmail {
		t.Errorf("ref = %+v, want an exact address hit on lead %s", ref, lead.Id)
	}
}

// A lead holding the address does not stop the name match. A caller who cannot
// read the lead still gets the contact the name names, so the answer tells them
// nothing about the lead.
func TestALeadHoldingTheAddressLeavesTheNameMatchStanding(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	contact, _ := e.seedEmployedContact(ctx, t, "Jane Doe", "jane@acme.example", "Acme GmbH", "acme.example")
	lead, _, err := e.store.CreateLead(ctx, CreateLeadInput{
		FullName: new("J. Doe"), Email: new("guess@acme.example"), Source: "manual",
	})
	if err != nil {
		t.Fatalf("CreateLead: %v", err)
	}

	out, err := e.store.Resolve(ctx, []ResolveCandidate{
		{Kind: ResolveContact, Name: "Jane Doe", Emails: []string{"guess@acme.example"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	kinds := map[string]ResolveKind{}
	for _, ref := range out[0].Refs {
		kinds[ref.ID.String()] = ref.Kind
	}
	if kinds[contact.UUID.String()] != ResolveContact || kinds[lead.Id.String()] != ResolveLead {
		t.Errorf("refs = %+v, want the name-matched contact %s and the lead %s", out[0].Refs, contact.UUID, lead.Id)
	}
}

// TWO ADDRESSES NAMING TWO CONTACTS IS A CONTRADICTION, and the read reports both.
//
// The ladder ROUTES this — its email lane takes the lowest contact id across
// every address, because a message has to land somewhere. A read has nothing to
// land, so routing would answer one id, chosen by uuid order, with certainty:
// the tool above publishes that as "act on this", and the caller writes to
// whichever of two contacts sorted first.
func TestTwoAddressesNamingTwoContactsAreBothReported(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	anna, _ := e.seedEmployedContact(ctx, t, "Anna Weber", "anna@acme.example", "Acme GmbH", "acme.example")
	bernd, _ := e.seedEmployedContact(ctx, t, "Bernd Kruse", "bernd@logistik.example", "Logistik AG", "logistik.example")

	out, err := e.store.Resolve(ctx, []ResolveCandidate{
		{Kind: ResolveContact, Emails: []string{"anna@acme.example", "bernd@logistik.example"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if len(out[0].Refs) != 2 {
		t.Fatalf("got %+v, want both contacts the two addresses name", out[0].Refs)
	}
	named := map[ids.UUID]bool{out[0].Refs[0].ID: true, out[0].Refs[1].ID: true}
	if !named[anna.UUID] || !named[bernd.UUID] {
		t.Errorf("refs = %+v, want %s and %s", out[0].Refs, anna.UUID, bernd.UUID)
	}
}

// A PHONE HIT IS NOT ACTIONABLE, and the read says so by not marking it exact.
// It is the module's own policy: resolvecreate.go refuses a create on an exact
// collision unless the lane was the phone one, because households, reception
// desks and switchboards share numbers.
func TestAPhoneHitIsReportedWithoutClaimingCertainty(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	created, err := e.store.CreateContact(ctx, CreateContactInput{
		FullName: "Anna Weber", Source: "manual",
		Phones: []ContactPhoneInput{{Phone: "+4915112345678", PhoneType: "work", IsPrimary: true}},
	})
	if err != nil {
		t.Fatalf("seeding the contact: %v", err)
	}
	contact := ids.From[ids.ContactKind](ids.UUID(created.Id))

	out, err := e.store.Resolve(ctx, []ResolveCandidate{
		{Kind: ResolveContact, Phones: []string{"+4915112345678"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if len(out[0].Refs) != 1 || out[0].Refs[0].ID != contact.UUID {
		t.Fatalf("refs = %+v, want the contact the number names", out[0].Refs)
	}
	if out[0].Refs[0].Exact {
		t.Error("a phone hit was marked as a key hit, which publishes a shared number as an identity")
	}
}

// The domain nobody typed. A caller holding a business card has an address, and
// the company tier is keyed on domain — so the derivation is what makes the
// difference between an exact hit and a name guess.
func TestResolveFindsACompanyByTheDomainInsideAnAddress(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	_, company := e.seedEmployedContact(ctx, t, "Anna Weber", "anna@acme.example", "Acme GmbH", "acme.example")

	out, err := e.store.Resolve(ctx, []ResolveCandidate{
		{Kind: ResolveCompany, Name: "Something Else Entirely", Emails: []string{"info@acme.example"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if len(out) != 1 || len(out[0].Refs) != 1 || !out[0].Refs[0].Exact {
		t.Fatalf("got %+v, want the domain to have resolved exactly", out)
	}
	if out[0].Refs[0].ID != company.UUID {
		t.Errorf("resolved to %s, want the seeded company %s", out[0].Refs[0].ID, company.UUID)
	}
}

// A consumer-mail address contributes NO domain. Without this, every private
// address would collide onto whichever company first claimed that provider.
func TestResolveIgnoresAConsumerMailDomainOnACompany(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	_, holdings := e.seedEmployedContact(ctx, t, "Anna Weber", "anna@gmail.com", "Gmail Holdings", "gmail-holdings.test")
	e.addLegacyDomain(ctx, t, holdings, "gmail.com")

	out, err := e.store.Resolve(ctx, []ResolveCandidate{
		{Kind: ResolveCompany, Name: "Kärcher", Emails: []string{"someone@gmail.com"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	for _, ref := range out[0].Refs {
		if ref.MatchedOn == axisDomain {
			t.Errorf("a consumer-mail domain reached the exact tier and matched %s", ref.ID)
		}
	}
}

// A mixed batch answers in order, one answer per candidate — the alignment every
// caller depends on to know which answer belongs to which payload.
func TestResolveAnswersAMixedBatchInOrder(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	contact, company := e.seedEmployedContact(ctx, t, "Anna Weber", "anna@acme.example", "Acme GmbH", "acme.example")

	out, err := e.store.Resolve(ctx, []ResolveCandidate{
		{Kind: ResolveCompany, Domains: []string{"acme.example"}},
		{Kind: ResolveContact, Emails: []string{"nobody@nowhere.example"}},
		{Kind: ResolveContact, Emails: []string{"anna@acme.example"}},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if len(out) != 3 {
		t.Fatalf("got %d answers for 3 candidates", len(out))
	}
	if len(out[0].Refs) != 1 || out[0].Refs[0].ID != company.UUID {
		t.Errorf("answer 0 = %+v, want the company", out[0])
	}
	if len(out[1].Refs) != 0 {
		t.Errorf("answer 1 = %+v, want no match for an address nobody holds", out[1])
	}
	if len(out[2].Refs) != 1 || out[2].Refs[0].ID != contact.UUID {
		t.Errorf("answer 2 = %+v, want the contact", out[2])
	}
}

// A caller who may not read companies is refused BEFORE the contact half
// runs — otherwise the refusal would arrive after the batch had already told
// them which addresses exist.
func TestResolveRefusesTheWholeBatchOnAMissingGrant(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	e.seedEmployedContact(ctx, t, "Anna Weber", "anna@acme.example", "Acme GmbH", "acme.example")

	contactsOnly := principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects:  map[string]principal.ObjectGrant{entityContact: {Read: true}},
			RowScope: principal.RowScopeAll,
		},
	})

	out, err := e.store.Resolve(contactsOnly, []ResolveCandidate{
		{Kind: ResolveContact, Emails: []string{"anna@acme.example"}},
		{Kind: ResolveCompany, Domains: []string{"acme.example"}},
	})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("err = %v, want a permission denial", err)
	}
	if out != nil {
		t.Errorf("the contact half was answered anyway: %+v", out)
	}
}
