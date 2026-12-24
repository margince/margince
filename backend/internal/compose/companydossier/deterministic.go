// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companydossier

// The dossier without a model (DOSS-PARAM-7, DOSS-AC-7).
//
// One sentence per populated profile field, each citing that field's own row.
// It never infers: no "they seem to be growing", no "a good fit for us",
// because a sentence nobody can check is worth less than the fact it
// paraphrases. This is the FLOOR, not a degraded mode to apologise for — a
// deployment with no model configured gets a plainer dossier assembled from the
// same facts, and the surface says which produced it.

import (
	"strings"
	"unicode"

	"github.com/margince/margince/backend/internal/compose/claims"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// Section is one part of the dossier: a heading's worth of claims about one
// question.
type Section struct {
	Kind      string            `json:"kind"`
	Sentences []claims.Sentence `json:"sentences"`
}

// The section kinds, DERIVED from the contract's enum rather than re-spelled,
// so a rename upstream fails to compile here instead of laundering a
// hand-typed string past the type.
var (
	sectionSummary         = string(companiesapi.CompanyDossierSectionKindSummary)
	sectionProductsService = string(companiesapi.CompanyDossierSectionKindProductsServices)
	sectionMarkets         = string(companiesapi.CompanyDossierSectionKindMarkets)
	sectionBuyingCenter    = string(companiesapi.CompanyDossierSectionKindBuyingCenter)
	sectionDifferentiation = string(companiesapi.CompanyDossierSectionKindDifferentiation)
	sectionFirmographics   = string(companiesapi.CompanyDossierSectionKindFirmographics)
)

// natureFact is the only nature the floor produces. The floor restates recorded
// values and draws no conclusions, so every sentence it writes is a fact by
// construction — labelling one an assessment would be a claim about a judgment
// nobody made.
var natureFact = string(commonapi.CompanyBriefSentenceNatureFact)

// fieldSections routes a profile field to the section a reader would look for
// it under. A field with no home here still reaches the summary, because
// dropping a recorded value because this table has not learned about it yet
// would hide a fact the product holds.
//
// The keys are the contract's OWN field type, not strings. A hand-typed key
// that names no real field routes nothing, silently, and the section it points
// at then looks merely unpopulated rather than unreachable — which is how a
// heading nobody could ever see survives review.
var fieldSections = map[companiesapi.CompanyProfileFieldField]string{
	companiesapi.CompanyProfileFieldFieldIcp:               sectionMarkets,
	companiesapi.CompanyProfileFieldFieldIndustry:          sectionMarkets,
	companiesapi.CompanyProfileFieldFieldCustomerPains:     sectionMarkets,
	companiesapi.CompanyProfileFieldFieldDesiredOutcomes:   sectionMarkets,
	companiesapi.CompanyProfileFieldFieldOfferSummary:      sectionProductsService,
	companiesapi.CompanyProfileFieldFieldBuyingCenter:      sectionBuyingCenter,
	companiesapi.CompanyProfileFieldFieldBuyingIntents:     sectionBuyingCenter,
	companiesapi.CompanyProfileFieldFieldSalesMotion:       sectionBuyingCenter,
	companiesapi.CompanyProfileFieldFieldCommonObjections:  sectionBuyingCenter,
	companiesapi.CompanyProfileFieldFieldUsp:               sectionDifferentiation,
	companiesapi.CompanyProfileFieldFieldValueProposition:  sectionDifferentiation,
	companiesapi.CompanyProfileFieldFieldLegalName:         sectionFirmographics,
	companiesapi.CompanyProfileFieldFieldRegisterVat:       sectionFirmographics,
	companiesapi.CompanyProfileFieldFieldRegisteredAddress: sectionFirmographics,
	companiesapi.CompanyProfileFieldFieldHistory:           sectionFirmographics,
}

// sectionOrder is the order a reader asks the questions, and therefore the
// order the sections render in. It is a list rather than a map iteration
// because a dossier whose sections reshuffled between reads would read as a
// different answer to the same question.
var sectionOrder = []string{
	sectionSummary, sectionProductsService, sectionMarkets,
	sectionBuyingCenter, sectionDifferentiation, sectionFirmographics,
}

// Deterministic writes the dossier without a model. Every sentence cites the
// row it came from, exactly as the model path's must, so a sentence is
// checkable whichever wrote it.
func Deterministic(in Input, lang string) []Section {
	bySection := map[string][]claims.Sentence{}
	for _, field := range in.ProfileFields {
		sentence, ok := fieldSentence(field, lang)
		if !ok {
			continue
		}
		kind, known := fieldSections[field.Field]
		if !known {
			kind = sectionSummary
		}
		bySection[kind] = append(bySection[kind], sentence)
	}
	if sentence, ok := columnIndustrySentence(in, lang); ok {
		bySection[sectionMarkets] = append(bySection[sectionMarkets], sentence)
	}
	for kind, sentences := range standingSentences(in, textlang.Lang(lang)) {
		bySection[kind] = append(sentences, bySection[kind]...)
	}
	return orderedSections(bySection)
}

// columnIndustrySentence states the company column's industry, which replaces
// the industry profile field in the input, so the floor still says it.
func columnIndustrySentence(in Input, lang string) (claims.Sentence, bool) {
	label, ok := labelFor(companiesapi.CompanyProfileFieldFieldIndustry, lang)
	if in.Industry == "" || in.CompanyID == "" || !ok {
		return claims.Sentence{}, false
	}
	return claims.Sentence{
		Text:     label + ": " + claims.TerminateSentence(contacts.IndustryWords(in.Industry, textlang.Lang(lang))),
		Nature:   natureFact,
		Evidence: []claims.Evidence{{EntityType: citeCompany, EntityID: in.CompanyID}},
	}, true
}

// fieldSentence renders one profile field as one cited sentence.
//
// A field with no row id is SKIPPED rather than cited against the company.
// The citation is the reader's way to check the claim, and pointing them at the
// company record instead tells them where to look but not at what — the
// grounding filter would drop such a sentence anyway, so producing one here
// would only make the floor and the filter disagree.
//
// A field with no mapped label is SKIPPED too, rather than falling back to its
// own column name with the underscores opened out — `display_name` has no
// label here for exactly that reason: the company's name is already the
// page's own heading, and "display name: Acme." restates it under a label
// nobody wrote for a reader, six lines below where it is already the
// biggest text on the page.
func fieldSentence(field companiesapi.CompanyProfileField, lang string) (claims.Sentence, bool) {
	value := strings.TrimSpace(field.Value)
	if value == "" || field.Id == nil {
		return claims.Sentence{}, false
	}
	value = statedValue(value)
	if value == "" {
		return claims.Sentence{}, false
	}
	label, ok := labelFor(field.Field, lang)
	if !ok {
		return claims.Sentence{}, false
	}
	return claims.Sentence{
		Text:   label + ": " + value,
		Nature: natureFact,
		Evidence: []claims.Evidence{{
			EntityType: citeProfileField,
			EntityID:   field.Id.String(),
		}},
	}, true
}

// fieldLabel turns a column name into something a reader reads, for the
// RECEIPT a reader opens deliberately having already clicked a citation —
// unlike a sentence's own label (fieldSentence, above, which skips a field
// with none rather than guess), a receipt already open needs SOME label for
// whatever field it names, so an unmapped one falls back to its own column
// name with the underscores opened out.
func fieldLabel(field companiesapi.CompanyProfileFieldField, lang string) string {
	if label, ok := labelFor(field, lang); ok {
		return label
	}
	return strings.ReplaceAll(string(field), "_", " ")
}

// orderedSections renders the populated sections in reading order. A section
// with nothing to say is ABSENT rather than empty: a heading over silence reads
// as a finding of nothing, which is a different claim.
func orderedSections(bySection map[string][]claims.Sentence) []Section {
	out := make([]Section, 0, len(sectionOrder))
	for _, kind := range sectionOrder {
		sentences := bySection[kind]
		if len(sentences) == 0 {
			continue
		}
		out = append(out, Section{Kind: kind, Sentences: sentences})
	}
	return out
}

// statedValue is a stored value ended as a sentence, or "" when it holds no
// letter or digit: "Label: ." is worse than no sentence.
func statedValue(value string) string {
	if !strings.ContainsFunc(value, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) {
		return ""
	}
	return claims.TerminateSentence(value)
}
