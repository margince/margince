// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The accepted deep read: a human approval of a
// staged "deepread" proposal lands BOTH halves of the read in one
// transaction — the cold-start profile fields through the same
// fill-empty-plus-evidence machinery every other acceptance uses, and the
// category facts (company contact basics, offerings, market signals) into
// company_fact, the ratified home for the new closed vocabulary. One
// audit row, one company.updated event, and the human-precedence
// guard on both stores: a fact a human has since claimed is never
// overwritten by a machine re-accept.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const auditKeyFacts = "facts"

// CompanyFactFields is the closed category/field vocabulary,
// mirroring the company_fact_field_vocab CHECK so a bad staged payload reads
// as an actionable error, not a constraint 500. Confirmed profile fields stay
// in company_profile_field; this vocabulary holds repeatable facts.
const (
	factCategoryCompany  = "company"
	factCategoryOffering = "offering"
	factCategoryMarket   = "market"
	factCategorySignal   = "signal"
)

// The fact fields themselves. Named because they are a vocabulary shared
// across the seam — a read curates by them, a gate judges them — and a
// shared vocabulary spelled as loose strings drifts one typo at a time.
const (
	FactFoundedYear   = "founded_year"
	FactEmployeeRange = "employee_range"
	FactPhone         = "phone"
	FactContactEmail  = "contact_email"
	FactLocation      = "location"

	FactService    = "service"
	FactProduct    = "product"
	FactCapability = "capability"

	FactServedIndustry = "served_industry"
	FactCompanySize    = "company_size"
	FactGeography      = "geography"
	FactLanguage       = "language"

	FactCertification     = "certification"
	FactPartner           = "partner"
	FactNamedCustomer     = "named_customer"
	FactTechnology        = "technology"
	FactQuantifiedOutcome = "quantified_outcome"

	// What a company publicly RUNS, read from its DNS records, its
	// certificate history and its own homepage. Company-level by
	// construction: every one of these describes the legal entity, and the
	// classifiers that produce them pass no personal name through.
	//
	// FactTechnology above is deliberately shared with the site read rather
	// than duplicated here — "this company runs Shopware" is one claim about
	// the account whichever lane observed it.
	FactMailProvider    = "mail_provider"
	FactEmailSecurity   = "email_security"
	FactHostingProvider = "hosting_provider"
	FactOperatedService = "operated_service"
)

// CompanyFactFields names the fields each fact category admits. A field
// outside its category is refused rather than filed under the wrong head.
var CompanyFactFields = map[string][]string{
	factCategoryCompany:  {FactFoundedYear, FactEmployeeRange, FactPhone, FactContactEmail, FactLocation},
	factCategoryOffering: {FactService, FactProduct, FactCapability},
	factCategoryMarket:   {FactServedIndustry, FactCompanySize, FactGeography, FactLanguage},
	factCategorySignal: {
		FactCertification, FactPartner, FactNamedCustomer, FactTechnology, FactQuantifiedOutcome,
		FactMailProvider, FactEmailSecurity, FactHostingProvider, FactOperatedService,
	},
}

// TechnicalFactFields names the fields a technical lookup writes.
//
// It exists so the surfaces that must partition facts — the record page
// showing a technical profile beside the general evidence card, and the
// reconciliation that replaces one lane's rows — agree on which fields those
// are. Partitioning by SOURCE would look equivalent and be wrong: a human
// correcting a machine-read value rewrites the row's source to `human`, and
// the field it describes is technical either way.
var TechnicalFactFields = []string{
	FactMailProvider, FactEmailSecurity, FactHostingProvider, FactOperatedService, FactTechnology,
}

// CompanyFactMultiValue names the fields that may carry several rows
// per company, one per normalized value_key; every other field is
// single-value with value_key ”. Derived, not listed: every offering and
// signal field is multi-value, every company field single-value — except
// location, the one company fact a business states several of (every
// office/site), carved out here and in the DB cardinality CHECK alike.
var CompanyFactMultiValue = multiValueFactFields()

func multiValueFactFields() map[string]bool {
	multi := map[string]bool{"location": true}
	for _, category := range []string{factCategoryOffering, factCategoryMarket, factCategorySignal} {
		for _, field := range CompanyFactFields[category] {
			multi[field] = true
		}
	}
	return multi
}

// factValueSeparator splits a multi-value fact's value into its name and
// short description ("Name — short description") — the spelling the
// extraction prompts demand.
const factValueSeparator = " " + factValueDash + " "

// factValueDash is the separator's own character, named because the two
// malformed shapes are recognised by it alone: a value that begins on it has no
// name, and one that ends on it has no description.
const factValueDash = "—"

// NormalizeFactValueKey reduces a multi-value fact's value to its dedupe
// identity: the name before the separator, lowercased with whitespace
// collapsed, so re-reads of the same offering under a reworded
// description converge on one row.
//
// It TRIMS first, and strips a separator the value ends on. Both are about the
// same failure: the separator is " — " with a space on each side, so a value
// ending in it loses the trailing space the moment anybody trims — and the cut
// then finds nothing, leaving the dash inside the key.
//
// That cost a whole deep read. The producer keyed the untrimmed value and
// stored the trimmed one, so the two disagreed on `"Capital One — "`, the write
// refused the fact, and one malformed value discarded twelve crawled pages and
// sixty facts. Normalizing here rather than at each caller is what makes the
// two agree by construction: a caller that trims before or after gets the same
// key either way.
//
// Stripping the trailing separator is also the better dedupe. A value ending in
// it names an offering with an empty description, and that is the SAME offering
// a well-formed re-read describes — so both converge on one row instead of
// standing as two.
func NormalizeFactValueKey(value string) string {
	// Collapsed FIRST, so the separator is in its canonical spelling before
	// anything looks for it. "Capital One  —  " and "Capital One — " are the
	// same value said untidily, and only after collapsing do they agree.
	collapsed := strings.Join(strings.Fields(value), " ")
	// A value that STARTS on the separator is a description with no name, and
	// its key is empty — which is what lets the producer drop it rather than
	// stage a fact nothing can dedupe. Checked before the cut, because
	// collapsing has taken the separator's leading space away.
	//
	// On the DASH, with no space required. A model that writes "—description"
	// has said the same thing as " — description", and asking for the space
	// would read the whole line as a name.
	if strings.HasPrefix(collapsed, factValueDash) {
		return ""
	}
	name, _, _ := strings.Cut(collapsed, factValueSeparator)
	// And a value that ENDS on it is a name with no description. The cut finds
	// nothing there for the same reason — collapsing took the trailing space —
	// so the dash is still on the name and comes off here, again without
	// requiring the space: "Capital One—" names the same customer as
	// "Capital One — ", and keying them apart is the dedupe miss this whole
	// function exists to avoid.
	name = strings.TrimSuffix(name, factValueDash)
	return strings.ToLower(strings.TrimSpace(name))
}

// DeepReadField is one staged profile field on the deepread proposal —
// the wire twin of ColdStartFieldInput, shared by the compose worker that
// stages it and the accept effect that decodes it.
type DeepReadField struct {
	Field           string  `json:"field"`
	Value           string  `json:"value"`
	EvidenceSnippet string  `json:"evidence_snippet"`
	SourceURL       string  `json:"source_url"`
	Confidence      float32 `json:"confidence"`
}

// DeepReadFact is one staged category fact.
type DeepReadFact struct {
	Category        string  `json:"category"`
	Field           string  `json:"field"`
	Value           string  `json:"value"`
	ValueKey        string  `json:"value_key"`
	EvidenceSnippet string  `json:"evidence_snippet"`
	SourceURL       string  `json:"source_url"`
	Confidence      float32 `json:"confidence"`
}

// DeepReadProposal is the staged "deepread" payload: both halves of the
// read plus the dossier that produced them. One spelling for the staging
// worker and the accept effect.
type DeepReadProposal struct {
	CompanyID  ids.CompanyID   `json:"company_id"`
	SourceURL  string          `json:"source_url"`
	SiteReadID ids.UUID        `json:"site_read_id"`
	Fields     []DeepReadField `json:"fields"`
	Facts      []DeepReadFact  `json:"facts"`
}

// UnmarshalDeepRead decodes a staged deepread proposal for the accept
// effect.
func UnmarshalDeepRead(raw json.RawMessage) (DeepReadProposal, error) {
	var proposal DeepReadProposal
	if err := json.Unmarshal(raw, &proposal); err != nil {
		return DeepReadProposal{}, fmt.Errorf("contacts: deepread proposal payload: %w", err)
	}
	return proposal, nil
}

// validDeepReadFact vets one staged fact against the closed vocabulary
// and the row's own CHECKs, so a malformed payload fails with a named
// reason before any write.

func validDeepReadFact(f DeepReadFact) error {
	fields, ok := CompanyFactFields[f.Category]
	if !ok {
		return fmt.Errorf("contacts: %q is not a company-fact category (company|offering|market|signal)", f.Category)
	}
	known := false
	for _, name := range fields {
		known = known || name == f.Field
	}
	if !known {
		return fmt.Errorf("contacts: %q is not a %s fact field", f.Field, f.Category)
	}
	if CompanyFactMultiValue[f.Field] {
		// The key must BE the canonical normalization of the value — a
		// hand-supplied or stale key could bypass the dedupe unique index or
		// collide with an unrelated fact, so it is recomputed and checked,
		// never trusted.
		if want := NormalizeFactValueKey(f.Value); f.ValueKey != want {
			return fmt.Errorf("contacts: multi-value fact %s value_key %q is not the normalization of its value (want %q)", f.Field, f.ValueKey, want)
		}
	} else if f.ValueKey != "" {
		return fmt.Errorf("contacts: single-value fact %s carries value_key %q, want ''", f.Field, f.ValueKey)
	}
	if strings.TrimSpace(f.Value) == "" || strings.TrimSpace(f.EvidenceSnippet) == "" {
		return fmt.Errorf("contacts: fact %s.%s carries an empty value or evidence snippet", f.Category, f.Field)
	}
	if f.Confidence <= 0 || f.Confidence > 1 {
		return fmt.Errorf("contacts: fact %s.%s confidence %v is outside (0,1]", f.Category, f.Field, f.Confidence)
	}
	return nil
}

// validatedDeepReadFields vets an accepted proposal and renders its
// profile-field half as the cold-start input the shared fill-empty machinery
// takes. A proposal with neither half is a staging defect, not an empty write:
// it would burn the approval and change nothing.
func validatedDeepReadFields(in DeepReadProposal) ([]ColdStartFieldInput, error) {
	if len(in.Fields) == 0 && len(in.Facts) == 0 {
		return nil, errors.New("contacts: an accepted deepread proposal carries no fields and no facts")
	}
	for _, f := range in.Facts {
		if err := validDeepReadFact(f); err != nil {
			return nil, err
		}
	}
	fields := make([]ColdStartFieldInput, 0, len(in.Fields))
	for _, f := range in.Fields {
		fields = append(fields, ColdStartFieldInput(f))
	}
	return fields, nil
}

// ApplyDeepRead executes an ACCEPTED deepread proposal: the profile-field
// half through the shared fill-empty-plus-evidence machinery (source
// "deepread"), the category facts upserted into company_fact — both
// under the human-precedence guard — in ONE transaction with one audit
// row and one company.updated event carrying both deltas.
func (s *Store) ApplyDeepRead(ctx context.Context, in DeepReadProposal) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		return s.ApplyDeepReadTx(ctx, tx, in)
	})
}

// ApplyDeepReadTx applies an accepted proposal through a caller-owned
// transaction. Compose pairs it with approval redemption so consuming the
// authority object and changing the company are one commit.
func (s *Store) ApplyDeepReadTx(ctx context.Context, tx pgx.Tx, in DeepReadProposal) error {
	if err := auth.Require(ctx, "company", principal.ActionUpdate); err != nil {
		return err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return err
	}
	fields, err := validatedDeepReadFields(in)
	if err != nil {
		return err
	}

	wsID, err := workspaceID(ctx, tx)
	if err != nil {
		return err
	}
	// The target is a KNOWN row; row-scope is re-checked here so a
	// leaked company id buys nothing (existence-hiding 404).
	//
	// LIVE, and this path can reach here with no human in the loop at all
	// (deep-read auto-apply), so the archive window is not even bounded by
	// somebody deciding to approve.
	if err := auth.EnsureWritableLive(ctx, tx, "company", in.CompanyID.UUID); err != nil {
		return err
	}
	// Taken here when — and only when — this apply carries a name, on the same
	// condition applyEvidenceFieldsWithOverwrite uses further down. Two rules
	// meet at this line. The name lock is workspace-wide and held to COMMIT, so
	// taking it for a batch of industry or address facts would serialize every
	// company write in the installation behind an apply that cannot rename
	// anything. And when it IS taken it must come before the row lock the image
	// read below takes, or this path holds the row and waits for the name while
	// a human rename holds the name and waits for the row. An apply carrying no
	// name takes neither lock in that pair, so no order exists to invert.
	if carriesCompanyName(fields) {
		if err := lockCompanyNameWrites(ctx, tx); err != nil {
			return err
		}
	}
	// The columns as they stand before the apply — see applyColdStartTx: the
	// write reports only that it changed something, so the before image has to
	// be read, or field history has no diff to project.
	before, err := readColdStartColumnImages(ctx, tx, in.CompanyID)
	if err != nil {
		return err
	}
	if err := moveLegacyEvidence(ctx, tx, entityCompany, in.CompanyID.UUID); err != nil {
		return err
	}
	rowsBefore, err := readProfileFieldImages(ctx, tx, in.CompanyID)
	if err != nil {
		return err
	}
	appliedFields, err := applyEvidenceFields(ctx, tx, wsID, in.CompanyID, by, fields)
	if err != nil {
		return err
	}
	appliedFacts, err := upsertCompanyFacts(ctx, tx, in, by)
	if err != nil {
		return err
	}
	// An accepted employee_range fact is also the size chip's answer when its
	// phrasing maps cleanly onto the size_band enum — promoted here, inside
	// the same accept, so the column change lands in this audit's images.
	if err := fillSizeBandFromFacts(ctx, tx, in, by, appliedFacts); err != nil {
		return err
	}
	for _, fact := range []string{FactPhone, FactContactEmail} {
		if err := fillCompanyColumnFromFact(ctx, tx, in, by, appliedFacts, fact); err != nil {
			return err
		}
	}
	after, err := readColdStartColumnImages(ctx, tx, in.CompanyID)
	if err != nil {
		return err
	}
	rowsAfter, err := readProfileFieldImages(ctx, tx, in.CompanyID)
	if err != nil {
		return err
	}
	before, after = changedColdStartColumns(before, after)
	// The facts and the profile-field evidence are NOT column images — they
	// live in their own sidecar tables — so they ride the evidence column with
	// the rest of the operation's metadata. Only what changed on the
	// company row itself belongs in before/after.
	auditID, err := storekit.AuditWithEvidence(ctx, tx, "update", "company", in.CompanyID.UUID, before, after, withProfileFieldReceipts(map[string]any{
		auditKeySource: companySourceSiteRead, auditKeySourceURL: in.SourceURL,
		auditKeyFields: appliedFields, auditKeyFacts: appliedFacts,
	}, profileFieldReceipts(rowsBefore, rowsAfter, after)))
	if err != nil {
		return fmt.Errorf("audit deepread apply: %w", err)
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, in.CompanyID.UUID, eventsapi.PublicEventCompanyUpdated{
		ChangedFields: map[string]any{
			eventKeyDelta:  map[string]any{auditKeyFields: appliedFields, auditKeyFacts: appliedFacts},
			auditKeySource: companySourceSiteRead, auditKeySourceURL: in.SourceURL,
		},
	}); err != nil {
		return fmt.Errorf("emit company.updated: %w", err)
	}
	return s.locateLandedAddress(ctx, tx, in.CompanyID, after)
}

// upsertCompanyFacts lands the category facts, refreshing an
// agent-captured row and never touching one a human has since claimed —
// the same precedence rule company_profile_field applies. It returns
// the facts actually written (a human-held row upserts zero rows and is
// honestly absent from the delta).
func upsertCompanyFacts(ctx context.Context, tx pgx.Tx, in DeepReadProposal, by string) ([]map[string]any, error) {
	// The dossier link is provenance, not a requirement: a proposal staged
	// without one (or whose dossier was since erased) still lands its facts.
	var siteReadID *ids.UUID
	if !in.SiteReadID.IsZero() {
		siteReadID = &in.SiteReadID
	}
	applied := make([]map[string]any, 0, len(in.Facts))
	for _, f := range in.Facts {
		// The category follows from the field, so it is checked here rather
		// than stored beside it.
		if err := factInVocabulary(f.Category, f.Field); err != nil {
			return nil, err
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO field_provenance (object_type, object_id, field_name, value, value_key, evidence_snippet,
			       evidence_ref, confidence, source, captured_by, site_read_id)
			VALUES ('company', $1, $2, $3, $4, $5, $6, $7, 'site_read', $8, $9)
			ON CONFLICT (object_type, object_id, field_name, value_key) WHERE value IS NOT NULL
			DO UPDATE SET value = EXCLUDED.value, evidence_snippet = EXCLUDED.evidence_snippet,
			              evidence_ref = EXCLUDED.evidence_ref, confidence = EXCLUDED.confidence,
			              source = EXCLUDED.source, captured_by = EXCLUDED.captured_by,
			              site_read_id = EXCLUDED.site_read_id, captured_at = now()
			WHERE `+companyEvidenceReplaceableSQL(tableEvidence),
			in.CompanyID, f.Field, f.Value, f.ValueKey,
			f.EvidenceSnippet, f.SourceURL, f.Confidence, by, siteReadID)
		if err != nil {
			return nil, fmt.Errorf("upsert company fact %s.%s: %w", f.Category, f.Field, err)
		}
		if tag.RowsAffected() == 1 {
			applied = append(applied, map[string]any{"category": f.Category, "field": f.Field, "value": f.Value})
		}
	}
	return applied, nil
}
