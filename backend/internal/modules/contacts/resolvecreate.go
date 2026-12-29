// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The identity chokepoint: the ONE place a contact row and the ONE place an
// company row is minted. Four contact paths and four company paths
// used to each own their own INSERT, and they drifted — capture asked PO-F-2
// about a domain and never about a name, cold start never asked at all, lead
// promotion probed one column by hand. Two companies in a real workspace ended
// up doubled because of it.
//
// Both functions take the PO-F ladder's verdict as an ARGUMENT, and that is
// the point: a create that never consulted dedupe.go cannot be written,
// because there is no verdict to hand over. The verdict is not decoration
// either — an exact-key collision means the record already exists, and these
// functions refuse to mint a second one rather than trusting every caller to
// remember.
//
// What stays with the caller: the RBAC gate, the audit row and the outbox
// event (a promotion audits as `promote`, not `create`), the review-trail
// recording with its per-lane evidence, and the read-back. The write shape is
// unchanged — these run on the caller's transaction, so domain row, audit and
// outbox still commit together.
//
// `backend/gates/dedupespine_test.go` is what keeps this the only door.

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/relationshipmark"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// The two row visibilities a create path writes.
//
// A contact a HUMAN creates belongs to the workspace the moment they exist —
// somebody typed them in, and that is the decision. A contact CAPTURE mints from
// a message nothing has judged yet belongs to the mailbox owner until something
// does: a mailbox with a year of history names correspondents the workspace has
// no business reading, and one email is not a reason to publish a contact.
//
// platform/auth reads `owner` as capture privacy, so an owner-scoped row is
// invisible to colleagues, an admin included.
const (
	visibilityWorkspace = "workspace"
	visibilityOwner     = "owner"
)

// TypedCreateVisibility is what a typed create writes, whoever typed it. The
// create_record text states it, held by TestCreateRecordStatesTheContactVisibility.
const TypedCreateVisibility = visibilityWorkspace

// visibilityFor answers which of the two a create path writes.
func visibilityFor(ownerScoped bool) string {
	if ownerScoped {
		return visibilityOwner
	}
	return visibilityWorkspace
}

// narrowingFor answers the reason a create path records: only an owner-scoped
// row carries one, which the column's own CHECK also refuses to break.
func narrowingFor(ownerScoped bool, reason NarrowingReason) NarrowingReason {
	if !ownerScoped {
		return ""
	}
	return reason
}

// ownerFromUUID adapts the storage-level owner id the capture and triage paths
// carry to the typed one the specs take.
func ownerFromUUID(u *ids.UUID) *ids.UserID {
	if u == nil {
		return nil
	}
	id := ids.From[ids.UserKind](*u)
	return &id
}

// ContactSpec is every column a contact create writes, across all four paths.
// A field left zero writes the column's default — the specs are unions on
// purpose, so a caller's columns are visible at its call site rather than
// hidden behind a policy enum.
type ContactSpec struct {
	newContact       bool
	Employer         EmployerChoice
	EmployerAttached *EmployerAttached
	CaptureEmployer  *EnsureCounterpartyInput
	EmployerResult   *EnsureCounterpartyResult
	FullName         string
	Salutation       *commonapi.Salutation
	FirstName        *string
	LastName         *string
	Title            *string
	OwnerID          *ids.UserID
	// CreatedFromActivityID is the record a create was read out of, checked
	// readable by the caller before it is stored.
	CreatedFromActivityID *ids.UUID
	Address               *commonapi.Address
	Social                map[string]any
	Emails                []ContactEmailInput
	Phones                []ContactPhoneInput

	// Visibility is "" for the column default; capture mints 'owner' rows
	// until a human promotes them, the channel bot mints 'workspace' ones.
	Visibility string
	// Narrowing is why an owner-scoped row is its owner's; "" records none.
	Narrowing NarrowingReason
	// Acquisition says why this contact exists — what the contact did, or what
	// was done to obtain them. Distinct from Source, which says which surface
	// typed it in. The zero value records unknown_legacy rather than nothing.
	Acquisition Acquisition
	// RelationshipMark marks the contact at birth, and RelationshipMarkSetBy says
	// who decided it (`agent:<id>` or `human:<uuid>`). Both or neither.
	RelationshipMark      relationshipmark.Mark
	RelationshipMarkSetBy string
	// QuarantineReason is the sign of impersonation capture saw on the sender,
	// or "" for none. The row is still created, and wears the warning.
	QuarantineReason string
	// ConvertedFromLeadID is set only by promotion — the origin pointer that
	// makes a promoted contact traceable to the lead it graduated from.
	ConvertedFromLeadID *ids.UUID

	Source     string
	CapturedBy string
	// SourceSystem names the system an import took this contact from. Nil on
	// every path that creates a contact HERE, which is what tells attribution
	// the row has no external author to name.
	SourceSystem *string
	// SourceID is this contact's id in SourceSystem; unique with it.
	SourceID     *string
	Author       storekit.SourceAuthorInput
	CustomFields map[string]any
	// Active is the custom-field catalog for `contact`; nil on the capture
	// paths, which carry no request body to source extra columns from.
	Active []fieldcatalog.Column

	erasure storekit.ErasureAdmission
	// converting are the live leads this transaction converts into the new
	// contact, which may share their keys with it. Unexported: only promotion
	// and a typed create converting the leads it was refused over set it.
	converting []ids.LeadID
}

// createContact is the one INSERT INTO contact.
//
// It refuses an exact collision on a lane that names ONE human — a claimed
// address, an established channel binding — because that record already
// exists and the caller was supposed to land on it. The phone lane is
// deliberately not such a lane: a household line and a switchboard belong to
// several real contacts, so a shared number creates and the caller records the
// pair for review (creatededupe.go states the same policy per lane).
func createContact(ctx context.Context, tx pgx.Tx, s *Store, match ContactResolution, spec ContactSpec) (ids.ContactID, error) {
	if match.Decision == DecisionExactCollision && match.MatchedLane != lanePhone {
		return ids.ContactID{}, refusedContactCreate(ctx, tx, match, spec)
	}
	if err := checkSalutation(spec.Salutation); err != nil {
		return ids.ContactID{}, err
	}
	wsID, err := workspaceID(ctx, tx)
	if err != nil {
		return ids.ContactID{}, err
	}
	id := ids.New[ids.ContactKind]()
	addr := addressColumns(spec.Address)
	if err := storekit.RefuseUnknownSeat(ctx, tx, spec.Author); err != nil {
		return ids.ContactID{}, err
	}
	provenanceCols, provenanceHolders, base := storekit.ProvenanceInsertFragments(spec.SourceID, spec.Author, []any{
		id, spec.FullName, spec.FirstName, spec.LastName, spec.Title, spec.OwnerID,
		addr.Line1, addr.Line2, addr.City, addr.Region, addr.PostalCode, addr.Country,
		spec.Source, spec.CapturedBy, spec.Visibility, spec.QuarantineReason, spec.ConvertedFromLeadID,
		spec.SourceSystem, spec.Narrowing, string(spec.RelationshipMark), spec.RelationshipMarkSetBy,
		spec.CreatedFromActivityID, spec.Salutation,
	})
	cfCols, cfHolders, args, err := storekit.InsertFragmentsIn(ctx, tx, spec.Active, spec.CustomFields, base)
	if err != nil {
		return ids.ContactID{}, err
	}
	if err := storekit.ExecSourceInsert(ctx, tx, contactEntity,
		`INSERT INTO contact (id, full_name, first_name, last_name, title, owner_id, address_line1, address_line2, address_city, address_region, address_postal_code, address_country, source, captured_by, visibility, quarantined_at, quarantine_reason, converted_from_lead_id, source_system, narrowing_reason, relationship_mark, relationship_mark_set_by, created_from_activity_id, salutation`+provenanceCols+cfCols+`)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
		         coalesce(NULLIF($15, ''), 'workspace'),
		         CASE WHEN $16 <> '' THEN now() END, NULLIF($16, ''), $17, $18, NULLIF($19, ''), NULLIF($20, ''), NULLIF($21, ''), $22, $23`+provenanceHolders+cfHolders+`)`,
		args); err != nil {
		return ids.ContactID{}, fmt.Errorf("insert contact: %w", err)
	}
	if err := writeContactSocial(ctx, tx, wsID, id, spec.Social, spec.converting); err != nil {
		return ids.ContactID{}, err
	}
	emails := slices.Clone(spec.Emails)
	primaryFirstIfNone(emails,
		func(e ContactEmailInput) bool { return e.IsPrimary },
		func(e ContactEmailInput) int { return e.Position },
		func(e *ContactEmailInput) { e.IsPrimary = true })
	if err := insertContactEmails(ctx, tx, wsID, id, spec.Source, spec.CapturedBy, emails, spec.erasure, spec.converting); err != nil {
		return ids.ContactID{}, err
	}
	phones := slices.Clone(spec.Phones)
	primaryFirstIfNone(phones,
		func(p ContactPhoneInput) bool { return p.IsPrimary },
		func(p ContactPhoneInput) int { return p.Position },
		func(p *ContactPhoneInput) { p.IsPrimary = true })
	if err := insertContactPhones(ctx, tx, id, spec.Source, spec.CapturedBy, phones); err != nil {
		return ids.ContactID{}, err
	}
	// Why this contact exists, written beside the contact itself.
	//
	// Here rather than at each door, because every production creation path
	// comes through this function: a new door gets the record without knowing
	// it exists, and a door that says nothing still leaves a row saying nobody
	// knows. Leaving it to callers is how three of four doors would record it
	// and the fourth would be discovered by an auditor.
	if err := recordAcquisition(ctx, tx, id, spec.Acquisition, spec.CapturedBy); err != nil {
		return ids.ContactID{}, err
	}
	spec.newContact = true
	if err := s.resolveCreatedEmployer(ctx, tx, id, spec); err != nil {
		return ids.ContactID{}, err
	}
	return id, nil
}

// refusedContactCreate answers the refusal in the CONTRACT's language, not the
// chokepoint's.
//
// The manual create probes for a claimed address before the ladder runs, so
// reaching here means the address was claimed in between — a race, whose
// answer is still the 409 the create contract promises with the incumbent's
// id (data-model §3.2), never an opaque failure just because a different guard
// caught it. Every other lane has no such contract and stays a conflict.
//
// The id is echoed only when the caller could have read that record. The
// resolver matches across the whole workspace, because a duplicate the caller
// cannot see is still a duplicate. A caller who cannot see the record gets the
// held refusal (heldcontact.go), which names no record.
func refusedContactCreate(ctx context.Context, tx pgx.Tx, match ContactResolution, spec ContactSpec) error {
	if match.MatchedLane == LaneEmail && len(spec.Emails) > 0 {
		return claimedEmailRefusal(ctx, tx, spec.Emails[0].Email, match.ContactID)
	}
	// Other lanes name no record: the message says which key collided, never
	// whose row it was.
	return fmt.Errorf(
		"an exact %q collision already claims this identity: %w",
		match.MatchedLane, apperrors.ErrConflict)
}

// CompanySpec is every column a company create writes, across all four
// paths.
type CompanySpec struct {
	DisplayName     string
	LegalName       *string
	Description     *string
	Industry        *string
	SizeBand        *string
	OwnerID         *ids.UserID
	ParentCompanyID *ids.CompanyID
	Address         *commonapi.Address
	Domains         []CompanyDomainInput
	// LinkedInURL is already in its canonical spelling.
	LinkedInURL *string
	// Phone and Email are already parsed (parseCompanyReach).
	Phone *string
	Email *string

	// NameSource is the ADR-0072/A118 authority ladder entry for the name
	// being written ("" writes the column default, 'human'). A row named from
	// its mail domain is provisional and a richer source may overwrite it; a
	// human's name is never clobbered.
	NameSource string
	// Visibility is "" for the column default; capture mints 'owner' rows.
	Visibility string
	// IsAnchor marks the workspace's own company; there is exactly one, and
	// uq_company_anchor is what decides a race between two first saves.
	IsAnchor bool

	Source     string
	CapturedBy string
	// SourceSystem names the system an import took this company from. Nil on
	// every path that creates a company HERE — including the anchor and the
	// domain-triage ensure — so attribution knows there is no external author.
	SourceSystem *string
	// SourceID is this company's id in SourceSystem; unique with it.
	SourceID     *string
	Author       storekit.SourceAuthorInput
	CustomFields map[string]any
	Active       []fieldcatalog.Column
}

// refusedCompanyCreate is refusedContactCreate's twin, with the same disclosure
// rule: the manual path refuses a claimed domain before the ladder, so
// arriving here is a race that still owes the caller the domain 409 — but the
// incumbent's id only when they could have read that record.
func refusedCompanyCreate(ctx context.Context, tx pgx.Tx, match CompanyMatch, spec CompanySpec) error {
	if len(spec.Domains) == 0 {
		return fmt.Errorf(
			"an exact domain collision already claims this identity: %w",
			apperrors.ErrConflict)
	}
	dup := &DuplicateDomainError{Domain: spec.Domains[0].Domain}
	visible, err := auth.VisibleTo(ctx, tx, entityCompany, match.CompanyID.UUID)
	if err != nil {
		return err
	}
	if visible {
		dup.ExistingID = match.CompanyID
	}
	return dup
}

// createCompany is the one INSERT INTO company.
//
// It refuses an exact collision outright: PO-F-2's exact tier is the domain,
// and a domain already mapped to a live company names that same company
// (this is the capture employer-inference path — a hit lands the contact on the
// existing company rather than minting a rival).
func createCompany(ctx context.Context, tx pgx.Tx, match CompanyMatch, spec CompanySpec) (ids.CompanyID, error) {
	if match.Decision == DecisionExactCollision {
		return ids.CompanyID{}, refusedCompanyCreate(ctx, tx, match, spec)
	}
	id := ids.New[ids.CompanyKind]()
	addr := addressColumns(spec.Address)
	industry, description := CompanyIndustryColumns(spec.Industry, spec.Description)
	if err := storekit.RefuseUnknownSeat(ctx, tx, spec.Author); err != nil {
		return ids.CompanyID{}, err
	}
	provenanceCols, provenanceHolders, base := storekit.ProvenanceInsertFragments(spec.SourceID, spec.Author, []any{
		id, spec.DisplayName, spec.LegalName, description, industry, spec.SizeBand, spec.OwnerID, spec.ParentCompanyID,
		addr.Line1, addr.Line2, addr.City, addr.Region, addr.PostalCode, addr.Country,
		spec.Source, spec.CapturedBy, spec.NameSource, spec.Visibility, spec.IsAnchor,
		spec.SourceSystem, spec.LinkedInURL, spec.Phone, spec.Email,
	})
	cfCols, cfHolders, args, err := storekit.InsertFragmentsIn(ctx, tx, spec.Active, spec.CustomFields, base)
	if err != nil {
		return ids.CompanyID{}, err
	}
	if err := storekit.ExecSourceInsert(ctx, tx, companyEntity,
		`INSERT INTO company (id, display_name, legal_name, description, industry, size_band, owner_id, parent_company_id, address_line1, address_line2, address_city, address_region, address_postal_code, address_country, source, captured_by, name_source, visibility, is_anchor, source_system, linkedin_url, phone, email`+provenanceCols+cfCols+`)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16,
		         coalesce(NULLIF($17, ''), 'human'),
		         coalesce(NULLIF($18, ''), 'workspace'), $19, $20, $21, $22, $23`+provenanceHolders+cfHolders+`)`,
		args); err != nil {
		if constraint, ok := storekit.UniqueViolation(err); ok && constraint == companyLinkedInKey {
			return ids.CompanyID{}, &DuplicateCompanyLinkedInError{URL: optional.OrEmpty(spec.LinkedInURL)}
		}
		return ids.CompanyID{}, fmt.Errorf("insert company: %w", err)
	}
	// A new company has no primary yet, so the election has nothing to
	// preserve and fills the caller's silence. Here rather than in the HTTP
	// mapping because every producer of a company converges on this call — the
	// API, the tool surface, CSV import, cold start, domain triage and the
	// overlay flip — and a rule spelled at one of those doors binds only that
	// door.
	if err := insertCompanyDomains(ctx, tx, id, spec.Source, spec.CapturedBy, electPrimary(spec.Domains, "")); err != nil {
		return ids.CompanyID{}, err
	}
	return id, nil
}

// CompanyIndustryColumns decides the industry and description a new company
// row stores. That is the code the text names, or for text that names none the
// description with the source note added. A note alone never claims the
// description, because the stamp follows the caller's own input.
func CompanyIndustryColumns(raw, description *string) (industry, desc *string) {
	write := resolveIndustryWrite(raw)
	if write.note == "" {
		return write.code, description
	}
	if next, changed := withIndustrySource(description, *raw); changed {
		return nil, &next
	}
	return nil, description
}
