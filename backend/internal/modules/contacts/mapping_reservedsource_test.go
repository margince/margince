// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The importer's provenance namespace is a security boundary, and these
// mappers are where it is enforced. Two distinct things depend on it:
// the lead store keys its idempotent replay on (source_system,
// source_id), so a client able to spell the reserved prefix could
// pre-plant a row under an incumbent record id and have a later import
// hand it back as already existing; and the flip's crash repair reads
// `source` back to recognize records it created but had not yet mapped,
// which is only safe while nothing else can write that prefix.

import (
	"errors"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func TestLeadCreateInputRefusesTheImporterNamespace(t *testing.T) {
	reserved := "mirror:legacy_crm"
	_, err := LeadCreationInput(leadsapi.CreateLeadRequest{
		Source:       new("manual"),
		SourceSystem: &reserved, SourceId: new("501"),
	})
	var refused *provenance.ReservedError
	if !errors.As(err, &refused) {
		t.Fatalf("err = %v, want provenance.ReservedError — a client must not write the importer's namespace", err)
	}
	if refused.Value != reserved {
		t.Errorf("refusal names %q, want the offending value", refused.Value)
	}
}

func TestLeadCreateInputAcceptsAnOrdinarySourceSystem(t *testing.T) {
	ordinary := "legacy_crm"
	in, err := LeadCreationInput(leadsapi.CreateLeadRequest{
		Source:       new("manual"),
		SourceSystem: &ordinary, SourceId: new("501"),
	})
	if err != nil {
		t.Fatalf("an ordinary source system must stay writable: %v", err)
	}
	if in.SourceSystem == nil || *in.SourceSystem != ordinary {
		t.Errorf("SourceSystem = %v, want it carried through", in.SourceSystem)
	}
}

// EVERY create wire that accepts provenance refuses the namespace. The
// flip stamps `source` inside it on contacts, companies and deals —
// classes with no (source_system, source_id) replay key — so a gap in
// any one of these lets a planted row be adopted as the importer's own.
func TestEveryProvenanceWireRefusesTheImporterNamespace(t *testing.T) {
	const reserved = "mirror:legacy_crm:contact:p-1"
	var refused *provenance.ReservedError

	if _, err := ContactCreationInput(contactsapi.CreateContactRequest{
		LinkedinUrl: new("https://www.linkedin.com/in/fixture-contact"),
		FullName:    "Planted", Source: reserved,
	}); !errors.As(err, &refused) {
		t.Errorf("contact: err = %v, want the namespace refused", err)
	}
	if _, err := CompanyCreationInput(companiesapi.CreateCompanyRequest{
		DisplayName: "Planted", Source: reserved,
	}); !errors.As(err, &refused) {
		t.Errorf("company: err = %v, want the namespace refused", err)
	}
	if _, err := LeadCreationInput(leadsapi.CreateLeadRequest{
		FullName: new("Planted"), Source: new(reserved),
	}); !errors.As(err, &refused) {
		t.Errorf("lead source: err = %v, want the namespace refused", err)
	}

	// The refusal names the field it arrived on, because the two are
	// different wire fields and the caller has to know which to change.
	if refused != nil && refused.Field != "source" {
		t.Errorf("refusal names field %q, want source", refused.Field)
	}

	// A channel on the list stays writable: the guard is a prefix rule, not a
	// ban on the field.
	if _, err := ContactCreationInput(contactsapi.CreateContactRequest{
		LinkedinUrl: new("https://www.linkedin.com/in/fixture-contact"),
		FullName:    "Real", Source: "api",
	}); err != nil {
		t.Errorf("an ordinary source must stay writable: %v", err)
	}
}

// contact and company gained a source_system wire of their own, and it is
// guarded like every other provenance field. Separate from the test above on
// purpose: that one reuses ONE `refused` var across its probes and asserts the
// field is "source", so a source_system probe added there would flip that
// assertion and pass for the wrong reason.
func TestTheRecordWiresRefuseTheImporterNamespaceOnSourceSystem(t *testing.T) {
	reserved := "mirror:legacy_crm"

	var contactRefused *provenance.ReservedError
	if _, err := ContactCreationInput(contactsapi.CreateContactRequest{
		LinkedinUrl: new("https://www.linkedin.com/in/fixture-contact"),
		FullName:    "Planted", Source: "legacy_crm", SourceSystem: &reserved,
	}); !errors.As(err, &contactRefused) {
		t.Fatalf("contact: err = %v, want the namespace refused", err)
	} else if contactRefused.Field != "source_system" {
		t.Errorf("contact: refusal names %q, want source_system — the field the caller has to change", contactRefused.Field)
	}

	var companyRefused *provenance.ReservedError
	if _, err := CompanyCreationInput(companiesapi.CreateCompanyRequest{
		DisplayName: "Planted", Source: "legacy_crm", SourceSystem: &reserved,
	}); !errors.As(err, &companyRefused) {
		t.Fatalf("company: err = %v, want the namespace refused", err)
	} else if companyRefused.Field != "source_system" {
		t.Errorf("company: refusal names %q, want source_system", companyRefused.Field)
	}

	// The positive control. Without it this test would still pass if the
	// mapper refused every source_system, which would break every ordinary
	// import rather than only the forged one.
	ordinary := "legacy_crm"
	contactIn, err := ContactCreationInput(contactsapi.CreateContactRequest{
		LinkedinUrl: new("https://www.linkedin.com/in/fixture-contact"),
		FullName:    "Real", Source: "api", SourceSystem: &ordinary,
	})
	if err != nil {
		t.Fatalf("contact: an ordinary source system must stay writable: %v", err)
	}
	if contactIn.SourceSystem == nil || *contactIn.SourceSystem != ordinary {
		t.Errorf("contact: SourceSystem = %v, want it carried to the store", contactIn.SourceSystem)
	}
	companyIn, err := CompanyCreationInput(companiesapi.CreateCompanyRequest{
		DisplayName: "Real", Source: "api", SourceSystem: &ordinary,
	})
	if err != nil {
		t.Fatalf("company: an ordinary source system must stay writable: %v", err)
	}
	if companyIn.SourceSystem == nil || *companyIn.SourceSystem != ordinary {
		t.Errorf("company: SourceSystem = %v, want it carried to the store", companyIn.SourceSystem)
	}
}

// The lead importer door admits its own namespace and nothing else — the same
// boundary the activity door holds, asserted the same way, because the lead
// store keys the same replay on (source_system, source_id).
func TestTheLeadImporterDoorAdmitsItsNamespaceAndNothingElse(t *testing.T) {
	namespaced := "mirror:hubspot"
	in, err := leadCreateInputFromImporter(leadsapi.CreateLeadRequest{
		Source:   new("manual"),
		FullName: new("Imported"), SourceSystem: &namespaced, SourceId: new("501"),
	})
	if err != nil {
		t.Fatalf("the importer must be able to stamp its own namespace: %v", err)
	}
	if in.SourceSystem == nil || *in.SourceSystem != namespaced {
		t.Fatalf("SourceSystem = %v, want it carried through — it is half the replay key", in.SourceSystem)
	}

	// The automation engine's identities are a different writer's.
	for _, engine := range []string{
		provenance.EmailRequestSource,
		provenance.NoActivityReminderSource,
		provenance.CheckInCadenceSource,
	} {
		planted := engine
		_, err := leadCreateInputFromImporter(leadsapi.CreateLeadRequest{
			Source:   new("manual"),
			FullName: new("Planted"), SourceSystem: &planted, SourceId: new("planted"),
		})
		if _, ok := errors.AsType[*provenance.ReservedError](err); !ok {
			t.Errorf("%q: err = %v, want it refused — the importer is not the automation engine", engine, err)
		}
	}

	// `source` is guarded independently of the admission.
	var sourceRefused *provenance.ReservedError
	if _, err := leadCreateInputFromImporter(leadsapi.CreateLeadRequest{
		FullName: new("Planted"), Source: new("mirror:hubspot"),
	}); !errors.As(err, &sourceRefused) {
		t.Errorf("source: err = %v, want the namespace refused on source", err)
	} else if sourceRefused.Field != "source" {
		t.Errorf("refusal names %q, want source", sourceRefused.Field)
	}

	// And the CLIENT door is unchanged: the same body through LeadCreationInput
	// is still refused, or the admission would have leaked to every caller.
	var clientRefused *provenance.ReservedError
	if _, err := LeadCreationInput(leadsapi.CreateLeadRequest{
		Source:   new("manual"),
		FullName: new("Planted"), SourceSystem: &namespaced, SourceId: new("501"),
	}); !errors.As(err, &clientRefused) {
		t.Errorf("the client door admitted the importer namespace: %v", err)
	}
}

// The contact and company importer doors hold the same boundary as the lead
// door: the namespace passes, an engine identity does not, and the client door
// is unchanged.
func TestTheRecordImporterDoorsAdmitTheirNamespaceAndNothingElse(t *testing.T) {
	namespaced := "mirror:hubspot"
	contactIn, err := contactCreateInputFromImporter(contactsapi.CreateContactRequest{LinkedinUrl: new("https://www.linkedin.com/in/fixture-contact"), Source: "manual", FullName: "Imported", SourceSystem: &namespaced})
	if err != nil || contactIn.SourceSystem == nil || *contactIn.SourceSystem != namespaced {
		t.Errorf("contact importer door = %v / %v, want the namespace carried", contactIn.SourceSystem, err)
	}
	companyIn, err := companyCreateInputFromImporter(companiesapi.CreateCompanyRequest{Source: "manual", DisplayName: "Imported", SourceSystem: &namespaced})
	if err != nil || companyIn.SourceSystem == nil || *companyIn.SourceSystem != namespaced {
		t.Errorf("company importer door = %v / %v, want the namespace carried", companyIn.SourceSystem, err)
	}

	planted := provenance.EmailRequestSource
	if _, err := contactCreateInputFromImporter(contactsapi.CreateContactRequest{LinkedinUrl: new("https://www.linkedin.com/in/fixture-contact"), Source: "manual", FullName: "Planted", SourceSystem: &planted}); err == nil {
		t.Error("the contact importer door admitted an engine identity")
	}
	if _, err := companyCreateInputFromImporter(companiesapi.CreateCompanyRequest{Source: "manual", DisplayName: "Planted", SourceSystem: &planted}); err == nil {
		t.Error("the company importer door admitted an engine identity")
	}

	if _, err := ContactCreationInput(contactsapi.CreateContactRequest{LinkedinUrl: new("https://www.linkedin.com/in/fixture-contact"), Source: "manual", FullName: "Planted", SourceSystem: &namespaced}); err == nil {
		t.Error("the contact client door admitted the importer namespace")
	}
	if _, err := CompanyCreationInput(companiesapi.CreateCompanyRequest{Source: "manual", DisplayName: "Planted", SourceSystem: &namespaced}); err == nil {
		t.Error("the company client door admitted the importer namespace")
	}
}

// The retired contact field reaches the store so every transport receives the
// same contact-held refusal instead of diverging at its mapper.
func TestALeadFromAContactReachesTheStoreRefusal(t *testing.T) {
	namespaced := "mirror:hubspot"
	contact := openapi_types.UUID(ids.NewV7())
	in, err := leadCreateInputFromImporter(leadsapi.CreateLeadRequest{
		Source:    new("manual"),
		ContactId: &contact, SourceSystem: &namespaced, SourceId: new("501"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if in.RequestedContactID == nil || in.RequestedContactID.UUID != ids.UUID(contact) {
		t.Fatal("the deprecated contact id did not reach the store refusal")
	}
}

// A contact, company or lead arrives by one of the fixed channels. A mailbox stamp
// on the wire is 422 invalid_source, naming the field the caller must change.
func TestThePartyWiresHoldSourceToTheChannels(t *testing.T) {
	var refused *provenance.RecordSourceError
	if _, err := ContactCreationInput(contactsapi.CreateContactRequest{
		LinkedinUrl: new("https://www.linkedin.com/in/fixture-contact"),
		FullName:    "Stamped", Source: "gmail:msg-1",
	}); !errors.As(err, &refused) {
		t.Errorf("contact: err = %v, want the source refused", err)
	}
	if _, err := CompanyCreationInput(companiesapi.CreateCompanyRequest{
		DisplayName: "Stamped", Source: "gmail:msg-1",
	}); !errors.As(err, &refused) {
		t.Errorf("company: err = %v, want the source refused", err)
	}
	if _, err := LeadCreationInput(leadsapi.CreateLeadRequest{
		FullName: new("Stamped"), Source: new("crawl"),
	}); !errors.As(err, &refused) {
		t.Errorf("lead: err = %v, want the source refused", err)
	}
	if _, code, _ := refused.FieldFault(); code != "invalid_source" {
		t.Errorf("the refusal answers %q, want invalid_source", code)
	}
}
