// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companydossier

// What the dossier is written FROM, and the set of records it may cite.
//
// Both halves are here because they are the same claim seen twice: a sentence
// may cite a record exactly when the assembler put that record in front of the
// writer, and the grounding filter checks the second against the first. Keeping
// them apart is how a filter ends up trusting a set nobody built.

import (
	"context"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/compose/claims"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// Facts is the read seam over the company's factual sidecars. It is an
// interface so the writer can be proven without a database, and it is narrow on
// purpose: the dossier may see the sidecars and nothing else (DOSS-AC-4).
//
// Both reads run AS THE CALLER, through the same store methods
// GET /companies/{id}/profile-fields and .../facts serve, inside the same
// object and row-scope gates. So an assembly can only be written from records
// this reader could already fetch for themselves, and synthesis discloses
// nothing new.
//
// What that does NOT yet give is DOSS-AC-N-1's field masking. This platform has
// no per-reader field mask on a company's values — the only masks in the tree
// are over field HISTORY, and that map is empty — so there is no mask here to
// launder and none to honour. Row scope is enforced; field scope does not exist
// yet. See margince/margince#4.
type Facts interface {
	ListCompanyProfileFields(ctx context.Context, id ids.CompanyID) ([]companiesapi.CompanyProfileField, error)
	ListCompanyFacts(ctx context.Context, id ids.CompanyID) ([]companiesapi.CompanyFact, error)
	// GetCompany is read for the company's name and its industry column.
	// The rail has to say which company. The column is the industry the
	// record shows, so the assessment counts it as known.
	GetCompany(ctx context.Context, id ids.CompanyID, archived storekit.ArchivedFilter) (companiesapi.Company, error)
	// ListCompanies is read for the company's contact and open deal counts,
	// which the single read does not carry, under the same grants as the list.
	ListCompanies(ctx context.Context, in contacts.ListCompaniesInput) ([]companiesapi.Company, storekit.Page, error)
}

// Input is the assembled factual picture of one company.
//
// CompanyID is withheld from the JSON the model sees. It is the one id
// every assembly holds, so it cannot ground anything — and a writer handed an
// id it is forbidden to cite would spend sentences on it that the filter then
// drops whole, taking their other, valid citations with them.
type Input struct {
	CompanyID string `json:"-"`
	// Name is withheld from the model for the id's reason — it grounds
	// nothing — and from the fingerprint because a rename is not a change in
	// what the company IS. It exists so the rail can say whose dossier this is.
	Name string `json:"-"`
	// Industry is the company column's stored value, an industry code. It is
	// omitted when empty so a company without one keeps the fingerprint it
	// had. The model is shown the code worded in the prompt language
	// (encodeInput), which the language component of the fingerprint covers.
	Industry string `json:"industry,omitempty"`
	// SizeBand is the company column's employee band, kept as Industry is:
	// omitted when empty so a company without one keeps its fingerprint.
	SizeBand string `json:"size_band,omitempty"`
	// AssessAgainst is the legal entity whose offering this company is judged
	// against, empty for the main one. The offering read and the model request
	// both take it from here, so the cache key and the prompt use one value. It
	// stays out of the JSON because the offering fingerprint carries its effect.
	AssessAgainst string `json:"-"`
	ProfileFields []companiesapi.CompanyProfileField
	Facts         []companiesapi.CompanyFact
	// Standing is read for the overview alone (readStanding).
	Standing Standing `json:"-"`
}

// The citable record kinds, DERIVED from the contract's own enum rather than
// re-spelled. A literal copy would let a contract rename leave the filter
// matching a type the wire no longer carries — a citation that silently stops
// grounding.
var (
	citeCompany      = string(commonapi.CompanyBriefEvidenceEntityTypeCompany)
	citeProfileField = string(commonapi.CompanyBriefEvidenceEntityTypeProfileField)
	citeFact         = string(commonapi.CompanyBriefEvidenceEntityTypeFact)
)

// BuildInput reads the sidecars under the caller's own scope.
func BuildInput(ctx context.Context, facts Facts, id ids.CompanyID) (Input, error) {
	fields, err := facts.ListCompanyProfileFields(ctx, id)
	if err != nil {
		return Input{}, err
	}
	extracted, err := facts.ListCompanyFacts(ctx, id)
	if err != nil {
		return Input{}, err
	}
	// IncludeArchived, because the sidecars above answered for this company
	// whether or not it is archived, and the name read must not be the one
	// read that refuses: a dossier a reader could open yesterday would go
	// missing the day the company was archived.
	company, err := facts.GetCompany(ctx, id, storekit.IncludeArchived)
	if err != nil {
		return Input{}, err
	}
	industry, band := companyIndustry(company), companySizeBand(company)
	return Input{
		CompanyID:     id.String(),
		Name:          company.DisplayName,
		Industry:      industry,
		SizeBand:      band,
		AssessAgainst: assessAgainstOf(company),
		ProfileFields: fieldsBesideColumn(fields, industry),
		Facts:         factsBesideColumn(extracted, band),
	}, nil
}

// fieldsBesideColumn drops the industry profile field when the company column
// holds one. The column is what the record shows and what the fit counts, so a
// second industry could only be cited against it.
func fieldsBesideColumn(fields []companiesapi.CompanyProfileField, industry string) []companiesapi.CompanyProfileField {
	if industry == "" {
		return fields
	}
	return slices.DeleteFunc(fields, func(field companiesapi.CompanyProfileField) bool {
		return field.Field == companiesapi.CompanyProfileFieldFieldIndustry
	})
}

// factsBesideColumn is fieldsBesideColumn for size: the size band column
// replaces every employee range fact.
func factsBesideColumn(facts []companiesapi.CompanyFact, band string) []companiesapi.CompanyFact {
	if band == "" {
		return facts
	}
	return slices.DeleteFunc(facts, func(fact companiesapi.CompanyFact) bool {
		return fact.Field == companiesapi.CompanyFactFieldEmployeeRange
	})
}

// KnownRecords is what this dossier was assembled from, keyed by TYPE AND ID.
//
// Keying on the id alone would accept a real fact id cited as a profile field:
// the id passes, and the chip then routes the reader to the wrong place — or to
// a record of a kind they were never shown. The pair is the reference, so the
// pair is what is checked.
//
// A profile field with no row id contributes NOTHING to this set. That is not a
// gap to paper over: a sentence citing a field the assembler cannot name is a
// sentence the reader cannot open, and the filter is supposed to drop it.
//
// The COMPANY is in the set only when its industry or size band column holds a
// value, and its source is those two columns alone. A sentence about the
// column is then citable, and the company cannot ground a figure it does not
// hold.
// The VALUE is what that row said, as the model was shown it, so a sentence can
// be held to the rows it points at rather than only to their existence.
func KnownRecords(in Input) map[claims.Evidence]string {
	known := map[claims.Evidence]string{}
	if columns := companyColumnsOf(in, ""); columns != nil && in.CompanyID != "" {
		known[claims.Evidence{EntityType: citeCompany, EntityID: in.CompanyID}] = claims.Source(columns)
	}
	for _, field := range in.ProfileFields {
		if field.Id == nil {
			continue
		}
		known[claims.Evidence{EntityType: citeProfileField, EntityID: field.Id.String()}] = claims.Source(field)
	}
	for _, fact := range in.Facts {
		if fact.Id == nil {
			continue
		}
		known[claims.Evidence{EntityType: citeFact, EntityID: fact.Id.String()}] = claims.Source(fact)
	}
	return known
}

// companyColumns is the company record as the prompts show it: its id, so a
// sentence can cite it, and the two columns the assessment reads.
type companyColumns struct {
	ID       string `json:"id"`
	Industry string `json:"industry,omitempty"`
	SizeBand string `json:"size_band,omitempty"`
}

// companyColumnsOf is nil when neither column holds a value, so a company with
// nothing to say is neither shown nor citable. The industry is worded in lang.
func companyColumnsOf(in Input, lang string) *companyColumns {
	if in.Industry == "" && in.SizeBand == "" {
		return nil
	}
	return &companyColumns{
		ID:       in.CompanyID,
		Industry: contacts.IndustryWords(in.Industry, textlang.Lang(lang)),
		SizeBand: in.SizeBand,
	}
}

// companyIndustry is the trimmed industry column, or "" when the company has none.
func companyIndustry(company companiesapi.Company) string {
	if company.Industry == nil {
		return ""
	}
	return strings.TrimSpace(string(*company.Industry))
}

func companySizeBand(company companiesapi.Company) string {
	if company.SizeBand == nil {
		return ""
	}
	return string(*company.SizeBand)
}

func assessAgainstOf(company companiesapi.Company) string {
	if company.AssessAgainstEntityId == nil {
		return ""
	}
	return company.AssessAgainstEntityId.String()
}
