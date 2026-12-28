// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companydossier

// The receipt held to its one rule: it never invents. A field this provenance
// kind owes and cannot fill is NAMED, because an unrecorded canonical URL and a
// recorded empty one read identically otherwise — and only one of them leaves
// the reader with nowhere to go.

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func siteReadField() companiesapi.CompanyProfileField {
	return companiesapi.CompanyProfileField{
		Id:              rowID(),
		Field:           companiesapi.CompanyProfileFieldFieldOfferSummary,
		Value:           "Load-shifting software",
		Source:          companiesapi.CompanyProfileFieldSourceSiteRead,
		CapturedBy:      new("site_read:crawler"),
		EvidenceSnippet: new("We build load-shifting software for industry."),
		SourceUrl:       new("https://voltaq.example/about"),
		Confidence:      new(float32(0.9)),
		UpdatedAt:       assessedAt,
		Version:         new(int64(4)),
	}
}

func receiptFor(t *testing.T, field companiesapi.CompanyProfileField) companiesapi.ClaimEvidence {
	t.Helper()
	in := Input{CompanyID: "o-1", ProfileFields: []companiesapi.CompanyProfileField{field}}
	got, err := profileFieldEvidence(in, *field.Id, "en")
	if err != nil {
		t.Fatalf("evidence: %v", err)
	}
	return got
}

// A site read owes the reader somewhere to go and something to compare against.
func TestASiteReadReceiptCarriesTheURLAndTheSpanItWasReadFrom(t *testing.T) {
	got := receiptFor(t, siteReadField())

	if got.SourceKind != companiesapi.ClaimEvidenceSourceKindSiteRead {
		t.Errorf("source kind = %q, want site_read", got.SourceKind)
	}
	if got.Identity == nil || (*got.Identity)["source_url"] != "https://voltaq.example/about" {
		t.Errorf("identity = %v, want the canonical URL the value was read from", got.Identity)
	}
	// The span the value was read from, which is the half of this test's name
	// the URL does not cover: a URL alone sends the reader to a page and leaves
	// them to find the sentence themselves.
	if got.Excerpt == nil || *got.Excerpt != "We build load-shifting software for industry." {
		t.Errorf("excerpt = %v, want the quoted span the value was read from", got.Excerpt)
	}
	if got.Gaps != nil {
		t.Errorf("gaps = %v, want none — this row carries everything its kind owes", *got.Gaps)
	}
	if got.ClaimVersion == nil || *got.ClaimVersion != 4 {
		t.Errorf("claim version = %v, want the stored row's version 4", got.ClaimVersion)
	}
	if got.Confidence == nil {
		t.Error("a machine-read value carries the model's confidence and it is missing")
	}
}

// The gap list is the point of the whole receipt. A claim the reader was told
// is checkable, with no URL to check it against, must say so.
func TestAReceiptNamesTheFieldsItsKindOwesAndCannotFill(t *testing.T) {
	bare := siteReadField()
	bare.SourceUrl = nil
	bare.EvidenceSnippet = new("   ")

	got := receiptFor(t, bare)

	if got.Gaps == nil {
		t.Fatal("no gaps: the receipt rendered a missing URL and a blank excerpt as though present")
	}
	named := map[string]bool{}
	for _, gap := range *got.Gaps {
		named[gap] = true
	}
	if !named["source_url"] || !named["excerpt"] {
		t.Errorf("gaps = %v, want both source_url and excerpt named", *got.Gaps)
	}
	if got.Identity != nil {
		if _, present := (*got.Identity)["source_url"]; present {
			t.Error("a missing URL was rendered into identity as an empty value")
		}
	}
	// Named as a gap AND withheld from the body. A receipt that did both by
	// halves would tell the reader the excerpt is missing and draw quote marks
	// around nothing beside it, and they would believe whichever they saw.
	if got.Excerpt != nil {
		t.Errorf("excerpt = %q, want none — a blank quotation is not a quotation", *got.Excerpt)
	}
}

// DOSS-AC-16: a contact's assertion and an imported row carry no model
// confidence, and printing one would fabricate a number nobody computed.
func TestOnlyAMachineReadValueCarriesAModelConfidence(t *testing.T) {
	for name, tc := range map[string]struct {
		source   companiesapi.CompanyProfileFieldSource
		wantKind companiesapi.ClaimEvidenceSourceKind
	}{
		"a contact's own answer": {
			companiesapi.CompanyProfileFieldSourceHuman, companiesapi.ClaimEvidenceSourceKindHuman,
		},
		"a connector record": {
			companiesapi.CompanyProfileFieldSourceConnector, companiesapi.ClaimEvidenceSourceKindConnector,
		},
		"an imported row": {
			companiesapi.CompanyProfileFieldSourceMigration, companiesapi.ClaimEvidenceSourceKindMigration,
		},
	} {
		t.Run(name, func(t *testing.T) {
			field := siteReadField()
			field.Source = tc.source
			// The row still HOLDS a confidence — the point is that the receipt
			// must not report it for a kind that cannot have one.
			got := receiptFor(t, field)

			if got.SourceKind != tc.wantKind {
				t.Errorf("source kind = %q, want %q", got.SourceKind, tc.wantKind)
			}
			if got.Confidence != nil {
				t.Errorf("confidence = %v, want absent — %s carries no model confidence",
					*got.Confidence, name)
			}
		})
	}
}

// Read and confirmed are different claims, and a receipt that collapsed them
// would let a machine re-read pass for a contact's approval.
func TestAReceiptKeepsWhenItWasReadApartFromWhenAContactConfirmedIt(t *testing.T) {
	confirmed := assessedAt.Add(-time.Hour)
	field := siteReadField()
	field.RetrievedAt = new(assessedAt.Add(-48 * time.Hour))
	field.VerifiedAt = new(confirmed)

	got := receiptFor(t, field)

	if got.RetrievedAt == nil || got.LastVerifiedAt == nil {
		t.Fatal("the receipt dropped one of the two timestamps")
	}
	if got.RetrievedAt.Equal(*got.LastVerifiedAt) {
		t.Error("read and confirmed were reported as the same moment")
	}
}

// A human-entered value nobody has since confirmed owes that gap, because
// "typed once" and "checked recently" are different assurances.
func TestAHumanValueNobodyConfirmedNamesThatGap(t *testing.T) {
	field := siteReadField()
	field.Source = companiesapi.CompanyProfileFieldSourceHuman
	field.CapturedBy = new("human:ada")
	field.VerifiedAt = nil

	got := receiptFor(t, field)

	if got.Identity == nil || (*got.Identity)["actor"] != "human:ada" {
		t.Errorf("identity = %v, want the contact who said so", got.Identity)
	}
	if got.Gaps == nil {
		t.Fatal("no gaps: an unconfirmed human value claimed to be confirmed")
	}
	found := false
	for _, gap := range *got.Gaps {
		if gap == "verified_at" {
			found = true
		}
	}
	if !found {
		t.Errorf("gaps = %v, want verified_at named", *got.Gaps)
	}
}

// A record outside the caller's own input is absent, whether it does not exist
// or they may not see it. Both answer alike: the existence of a record they
// cannot open is itself a disclosure (DOSS-AC-11).
func TestARecordTheReaderCannotSeeIsIndistinguishableFromOneThatDoesNotExist(t *testing.T) {
	in := Input{CompanyID: "o-1", ProfileFields: []companiesapi.CompanyProfileField{siteReadField()}}
	// A well-formed id this caller was never handed.
	stranger := openapi_types.UUID(ids.NewV7())

	// Specifically NOT-FOUND rather than a permission denial: a 403 would
	// confirm the record exists to a reader who may not see it.
	if _, err := profileFieldEvidence(in, stranger, "en"); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound — existence is what row scoping protects", err)
	}
}

// A fact is the other half of what these surfaces cite, and every case above
// goes through the profile-field path.
func TestAFactReceiptCarriesItsOwnProvenance(t *testing.T) {
	id := rowID()
	in := Input{CompanyID: "o-1", Facts: []companiesapi.CompanyFact{{
		Id:              id,
		Field:           companiesapi.CompanyFactFieldTechnology,
		Value:           "SAP S/4HANA",
		Source:          companiesapi.CompanyFactSourceSiteRead,
		CapturedBy:      new("site_read:crawler"),
		EvidenceSnippet: new("We run SAP S/4HANA across the group."),
		SourceUrl:       new("https://voltaq.example/tech"),
		Confidence:      new(float32(0.8)),
		UpdatedAt:       assessedAt,
		Version:         new(int64(7)),
	}}}

	got, err := factEvidence(in, *id)
	if err != nil {
		t.Fatalf("evidence: %v", err)
	}
	if got.ClaimVersion == nil || *got.ClaimVersion != 7 {
		t.Errorf("claim version = %v, want the stored fact's version 7", got.ClaimVersion)
	}
	if got.EntityType != companiesapi.ClaimEvidenceEntityTypeFact {
		t.Errorf("entity type = %q, want fact", got.EntityType)
	}
	if got.Label == nil || *got.Label == "" {
		t.Error("the receipt does not say which field this value is")
	}
	if got.Identity == nil || (*got.Identity)["source_url"] != "https://voltaq.example/tech" {
		t.Errorf("identity = %v, want the URL this fact was read from", got.Identity)
	}
}

// The dispatch itself: a kind with no receipt to write, and one this contract
// does not know, both answer alike rather than returning an empty body.
func TestAKindWithNoReceiptAnswersNotFound(t *testing.T) {
	facts := stubFacts{in: Input{CompanyID: "o-1"}}
	for _, kind := range []string{citeCompany, "activity", "deal", ""} {
		t.Run(kind, func(t *testing.T) {
			_, err := EvidenceFor(context.Background(), facts,
				ids.From[ids.CompanyKind](ids.NewV7()), kind, openapi_types.UUID(ids.NewV7()), "en")
			if !errors.Is(err, apperrors.ErrNotFound) {
				t.Errorf("err = %v, want ErrNotFound for %q", err, kind)
			}
		})
	}
}

// stubFacts serves one prepared input, so the dispatch can be proven without a
// database — the row-scoped reads it wraps are proven in the integration lane.
type stubFacts struct{ in Input }

func (s stubFacts) ListCompanyProfileFields(
	context.Context, ids.CompanyID,
) ([]companiesapi.CompanyProfileField, error) {
	return s.in.ProfileFields, nil
}

func (s stubFacts) ListCompanyFacts(
	context.Context, ids.CompanyID,
) ([]companiesapi.CompanyFact, error) {
	return s.in.Facts, nil
}

func (s stubFacts) GetCompany(
	context.Context, ids.CompanyID, storekit.ArchivedFilter,
) (companiesapi.Company, error) {
	company := companiesapi.Company{DisplayName: s.in.Name}
	if s.in.Industry != "" {
		industry := companiesapi.CompanyIndustry(s.in.Industry)
		company.Industry = &industry
	}
	if s.in.SizeBand != "" {
		band := companiesapi.CompanySizeBand(s.in.SizeBand)
		company.SizeBand = &band
	}
	return company, nil
}

// ListCompanies answers the one company row the standing is read from.
func (s stubFacts) ListCompanies(
	context.Context, contacts.ListCompaniesInput,
) ([]companiesapi.Company, storekit.Page, error) {
	row := companiesapi.Company{
		Description: &s.in.Standing.Description, ContactCount: s.in.Standing.Contacts,
		OpenDealCount: s.in.Standing.OpenDeals,
	}
	if s.in.Standing.Lifecycle != "" {
		lifecycle := companiesapi.CompanyStatus(s.in.Standing.Lifecycle)
		row.Status = &lifecycle
	}
	return []companiesapi.Company{row}, storekit.Page{}, nil
}

// A receipt must not both NAME a field as missing and render it blank. The
// reader believes whichever they see first, and the two say opposite things.
func TestAnAbsentCapturerIsNamedAsAGapAndNotAlsoRenderedBlank(t *testing.T) {
	// Every kind that names the capturer under some key, because the fix was
	// applied at four call sites and a test for one of them lets the other
	// three regress silently.
	for source, key := range map[companiesapi.CompanyProfileFieldSource]string{
		companiesapi.CompanyProfileFieldSourceHuman:     "actor",
		companiesapi.CompanyProfileFieldSourceConnector: "connector",
		companiesapi.CompanyProfileFieldSourceMigration: "import",
	} {
		t.Run(string(source), func(t *testing.T) {
			field := siteReadField()
			field.Source = source
			field.CapturedBy = nil

			got := receiptFor(t, field)

			if got.Identity != nil {
				if _, present := (*got.Identity)[key]; present {
					t.Errorf("an unrecorded capturer was rendered as an empty %q", key)
				}
			}
			if got.Gaps == nil || !namesGap(*got.Gaps, "produced_by") {
				t.Errorf("gaps = %v, want produced_by named", got.Gaps)
			}
		})
	}
}

func namesGap(gaps []string, want string) bool {
	return slices.Contains(gaps, want)
}

// The human arm in full: the capturer is absent, so the receipt says so once
// and does not also render it.
func TestAnAbsentHumanCapturerIsNeitherAttributedNorSilent(t *testing.T) {
	field := siteReadField()
	field.Source = companiesapi.CompanyProfileFieldSourceHuman
	field.CapturedBy = nil

	got := receiptFor(t, field)

	if got.ProducedBy != "" {
		t.Errorf("produced by = %q, want empty — nothing recorded who", got.ProducedBy)
	}
	if got.Identity != nil {
		if _, present := (*got.Identity)["actor"]; present {
			t.Error("an unrecorded capturer was rendered as an empty actor")
		}
	}
	if got.Gaps == nil {
		t.Fatal("no gaps: the missing capturer was not named")
	}
	named := false
	for _, gap := range *got.Gaps {
		if gap == "produced_by" {
			named = true
		}
	}
	if !named {
		t.Errorf("gaps = %v, want produced_by named", *got.Gaps)
	}
}
