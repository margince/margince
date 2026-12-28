// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The contacts slice of the SoR-mode SystemOfRecordProvider (interfaces.md
// §3): contact, company and lead verbs over the module store — the
// same entry points the HTTP handlers use, with the same RBAC, row
// scope, audit and event shape. The composition root assembles the
// module providers into the one datasource seam the MCP surface binds.

import (
	"context"
	"errors"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	relationshipsapi "github.com/margince/margince/backend/internal/contracts/relationships"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/extprivacy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/companytypes"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// Provider answers the datasource verbs for contact|company|lead|
// relationship|partner.
type Provider struct {
	store       *Store
	listMembers storekit.ListMemberFilterResolver
}

// WithListMembers lets a list narrow to one list's members, through the
// resolver the HTTP door uses. Compose injects it while lists are on.
func (p *Provider) WithListMembers(resolve storekit.ListMemberFilterResolver) *Provider {
	p.listMembers = resolve
	return p
}

// NewProvider builds this module's system-of-record provider over a
// workspace-bound handle.
func NewProvider(db *database.DB) *Provider {
	return &Provider{store: NewStore(db)}
}

// WithFieldCatalog wires the workspace custom-field catalog into the
// provider's store (see Store.WithFieldCatalog), so the MCP surface's
// record verbs carry cf_* values exactly like the HTTP handlers.
func (p *Provider) WithFieldCatalog(catalog storekit.FieldCatalog) *Provider {
	p.store = p.store.WithFieldCatalog(catalog)
	return p
}

// WithCompanyTypes wires the composition's extension company types into the
// provider's store, so the MCP surface accepts the types the HTTP one does.
func (p *Provider) WithCompanyTypes(declared companytypes.Registry) *Provider {
	p.store = p.store.WithCompanyTypes(declared)
	return p
}

// WithStopCarrier wires the consent-side stop carry into the provider's
// store (see Store.WithStopCarrier). The MCP surface merges and promotes
// records exactly as the HTTP handlers do, so it needs the same seam: without
// it every merge of a subject holding a live stop refuses, which is precisely
// the record the carry exists to protect.
func (p *Provider) WithStopCarrier(carrier StopCarrier) *Provider {
	p.store = p.store.WithStopCarrier(carrier)
	return p
}

// WithSatelliteCarriers mirrors the HTTP wiring for the same reason
// WithStopCarrier does.
func (p *Provider) WithSatelliteCarriers(consent ConsentSatelliteCarrier, intros IntroCarrier) *Provider {
	p.store = p.store.WithSatelliteCarriers(consent, intros)
	return p
}

// WithExtensions mirrors the HTTP wiring: a provider merge refuses a record
// that extension rows depend on.
func (p *Provider) WithExtensions(r extprivacy.Registry) *Provider {
	p.store = p.store.WithExtensions(r)
	return p
}

// WithGrantCarrier mirrors the HTTP wiring for the same reason.
func (p *Provider) WithGrantCarrier(carrier GrantCarrier) *Provider {
	p.store = p.store.WithGrantCarrier(carrier)
	return p
}

func ref(t datasource.EntityType, id openapi_types.UUID) datasource.EntityRef {
	return datasource.EntityRef{Type: t, ID: ids.UUID(id)}
}

// edgeRef is ref for a relationship: the row carries the kernel id directly
// rather than the contract's, because an edge has no contract shape the store
// returns — it returns its own row.
func edgeRef(id ids.UUID) datasource.EntityRef {
	return datasource.EntityRef{Type: datasource.EntityRelationship, ID: id}
}

func (p *Provider) Read(ctx context.Context, r datasource.EntityRef) (datasource.Record, error) {
	switch r.Type {
	case datasource.EntityContact:
		v, err := p.store.GetContact(ctx, ids.From[ids.ContactKind](r.ID), storekit.LiveOnly)
		if err != nil {
			return datasource.Record{}, err
		}
		return datasource.NewRecord(r, v, v.Version)
	case datasource.EntityCompany:
		v, err := p.store.GetCompany(ctx, ids.From[ids.CompanyKind](r.ID), storekit.LiveOnly)
		if err != nil {
			return datasource.Record{}, err
		}
		return datasource.NewRecord(r, v, v.Version)
	case datasource.EntityLead:
		v, err := p.store.GetLead(ctx, ids.From[ids.LeadKind](r.ID), storekit.LiveOnly)
		if err != nil {
			return datasource.Record{}, err
		}
		return datasource.NewRecord(r, v, v.Version)
	case datasource.EntityRelationship:
		row, err := p.store.GetRelationship(ctx, r.ID)
		if err != nil {
			return datasource.Record{}, err
		}
		return datasource.NewRecord(r, wireRelationship(row), &row.Version)
	case datasource.EntityPartner:
		// The ref carries the COMPANY's id: a partner row is the 1:1
		// extension of one company and has no id of its own to be addressed
		// by. GetPartner gates on both the partner and company objects
		// and checks the company is visible, so a caller who cannot open
		// the company cannot read its partner terms either.
		partner, err := p.store.GetPartner(ctx, ids.From[ids.CompanyKind](r.ID))
		if err != nil {
			return datasource.Record{}, err
		}
		return datasource.NewRecord(r, partner, (*int64)(partner.Version))
	default:
		return datasource.Record{}, &datasource.UnsupportedEntityError{Type: string(r.Type)}
	}
}

// SearchEntity lists one of this module's entity types under the shared search
// contract. A filter the type cannot bind is an error, never a dropped clause.
func (p *Provider) SearchEntity(ctx context.Context, t datasource.EntityType, text *string, limit int, cursor *string,
	offset *int, filters map[string]string,
) ([]datasource.Record, string, bool, error) {
	switch t {
	case datasource.EntityContact:
		in := ListContactsInput{Query: text, Limit: &limit, Cursor: cursor, Offset: offset}
		if err := contactListFilters.ApplyCustom(&in, filters, func(in *ListContactsInput, custom map[string]string) { in.CustomFilters = custom }); err != nil {
			return nil, "", false, err
		}
		membership, err := storekit.ResolveListMembership(ctx, in.MemberOf, p.listMembers, contactEntity)
		if err != nil {
			return nil, "", false, err
		}
		in.Membership = membership
		rows, page, err := p.store.ListContacts(ctx, in)
		return pageOf(datasource.EntityContact, rows, page, err, func(v commonapi.Contact) (openapi_types.UUID, *int64) {
			return v.Id, v.Version
		})
	case datasource.EntityCompany:
		in := ListCompaniesInput{Query: text, Limit: &limit, Cursor: cursor, Offset: offset}
		if err := companyListFilters.ApplyCustom(&in, filters, func(in *ListCompaniesInput, custom map[string]string) { in.CustomFilters = custom }); err != nil {
			return nil, "", false, err
		}
		membership, err := storekit.ResolveListMembership(ctx, in.MemberOf, p.listMembers, companyEntity)
		if err != nil {
			return nil, "", false, err
		}
		in.Membership = membership
		rows, page, err := p.store.ListCompanies(ctx, in)
		return pageOf(datasource.EntityCompany, rows, page, err,
			func(v companiesapi.Company) (openapi_types.UUID, *int64) { return v.Id, v.Version })
	case datasource.EntityLead:
		in := ListLeadsInput{Query: text, Limit: &limit, Cursor: cursor, Offset: offset}
		if err := leadListFilters.ApplyCustom(&in, filters, func(in *ListLeadsInput, custom map[string]string) { in.CustomFilters = custom }); err != nil {
			return nil, "", false, err
		}
		membership, err := storekit.ResolveListMembership(ctx, in.MemberOf, p.listMembers, leadEntity)
		if err != nil {
			return nil, "", false, err
		}
		in.Membership = membership
		rows, page, err := p.store.ListLeads(ctx, in)
		return pageOf(datasource.EntityLead, rows, page, err, func(v commonapi.Lead) (openapi_types.UUID, *int64) {
			return v.Id, v.Version
		})
	case datasource.EntityPartner:
		// ListPartners narrows by role and certification only — it has no text
		// index — so a text query is refused rather than silently dropped,
		// which would answer an unfiltered page and read as "no matches".
		if text != nil && *text != "" {
			return nil, "", false, errors.New("contacts: partner has no text index; narrow by partner_role or cert_status, or search company instead")
		}
		in := ListPartnersInput{Limit: &limit}
		if cursor != nil {
			in.Cursor = *cursor
		}
		if err := partnerListFilters.Apply(&in, filters); err != nil {
			return nil, "", false, err
		}
		rows, page, err := p.store.ListPartners(ctx, in)
		if err != nil {
			return nil, "", false, err
		}
		return pageOf(datasource.EntityPartner, rows, page, nil,
			func(v commonapi.Partner) (openapi_types.UUID, *int64) {
				return v.CompanyId, (*int64)(v.Version)
			})
	default:
		return nil, "", false, &datasource.UnsupportedEntityError{Type: string(t)}
	}
}

// pageOf turns one store page into seam records. The three list calls differ
// only in the row type and where its id and version sit, so the shared half is
// written once: a per-type copy is how one of them comes to page differently
// from its siblings without anyone noticing.
func pageOf[R any](t datasource.EntityType, rows []R, page storekit.Page, err error,
	identify func(R) (openapi_types.UUID, *int64),
) ([]datasource.Record, string, bool, error) {
	if err != nil {
		return nil, "", false, err
	}
	records := make([]datasource.Record, 0, len(rows))
	for _, row := range rows {
		id, version := identify(row)
		rec, err := datasource.NewRecord(ref(t, id), row, version)
		if err != nil {
			return nil, "", false, err
		}
		records = append(records, rec)
	}
	return records, page.NextCursor, page.HasMore, nil
}

func (p *Provider) Create(ctx context.Context, in datasource.CreateInput) (datasource.EntityRef, error) {
	raw, err := datasource.RawFields(in.Fields)
	if err != nil {
		return datasource.EntityRef{}, err
	}
	switch in.EntityType {
	case datasource.EntityContact:
		var req contactsapi.CreateContactRequest
		if err := datasource.StrictDecode(raw, &req); err != nil {
			return datasource.EntityRef{}, err
		}
		req.Source = in.Source
		mapped, err := ContactCreationInput(req)
		if err != nil {
			return datasource.EntityRef{}, err
		}
		v, err := p.store.CreateContact(ctx, mapped)
		return ref(datasource.EntityContact, v.Id), err
	case datasource.EntityCompany:
		var req companiesapi.CreateCompanyRequest
		if err := datasource.StrictDecode(raw, &req); err != nil {
			return datasource.EntityRef{}, err
		}
		req.Source = in.Source
		mapped, err := CompanyCreationInput(req)
		if err != nil {
			return datasource.EntityRef{}, err
		}
		v, err := p.store.CreateCompany(ctx, mapped)
		return ref(datasource.EntityCompany, v.Id), err
	case datasource.EntityLead:
		var req leadsapi.CreateLeadRequest
		if err := datasource.StrictDecode(raw, &req); err != nil {
			return datasource.EntityRef{}, err
		}
		req.Source = &in.Source
		mapped, err := LeadCreationInput(req)
		if err != nil {
			return datasource.EntityRef{}, err
		}
		v, _, err := p.store.CreateLead(ctx, mapped)
		return ref(datasource.EntityLead, v.Id), err
	case datasource.EntityRelationship:
		var req relationshipsapi.CreateRelationshipRequest
		if err := datasource.StrictDecode(raw, &req); err != nil {
			return datasource.EntityRef{}, err
		}
		req.Source = in.Source
		mapped, err := relationshipCreateInput(req)
		if err != nil {
			return datasource.EntityRef{}, err
		}
		row, err := p.store.CreateRelationship(ctx, mapped)
		// The edge's own id, not an endpoint's: the caller asked for a
		// relationship and the read-back has to reach the row it created.
		return edgeRef(row.ID), err
	default:
		return datasource.EntityRef{}, &datasource.UnsupportedEntityError{Type: string(in.EntityType)}
	}
}

func (p *Provider) Update(ctx context.Context, in datasource.UpdateInput) (datasource.EntityRef, error) {
	raw, err := datasource.RawFields(in.Patch)
	if err != nil {
		return datasource.EntityRef{}, err
	}
	switch in.Ref.Type {
	case datasource.EntityContact:
		update, err := contactUpdateFrom(raw, in)
		if err != nil {
			return datasource.EntityRef{}, err
		}
		v, err := p.store.UpdateContact(ctx, ids.From[ids.ContactKind](in.Ref.ID), update)
		return ref(datasource.EntityContact, v.Id), err
	case datasource.EntityCompany:
		update, err := companyUpdateFrom(raw, in)
		if err != nil {
			return datasource.EntityRef{}, err
		}
		v, err := p.store.UpdateCompany(ctx, ids.From[ids.CompanyKind](in.Ref.ID), update)
		return ref(datasource.EntityCompany, v.Id), err
	case datasource.EntityLead:
		update, err := leadUpdateFrom(raw, in)
		if err != nil {
			return datasource.EntityRef{}, err
		}
		v, err := p.store.UpdateLead(ctx, ids.From[ids.LeadKind](in.Ref.ID), update)
		return ref(datasource.EntityLead, v.Id), err
	case datasource.EntityRelationship:
		update, err := relationshipUpdateFrom(raw, in)
		if err != nil {
			return datasource.EntityRef{}, err
		}
		row, err := p.store.UpdateRelationship(ctx, in.Ref.ID, update)
		return edgeRef(row.ID), err
	default:
		return datasource.EntityRef{}, &datasource.UnsupportedEntityError{Type: string(in.Ref.Type)}
	}
}

func (p *Provider) Archive(ctx context.Context, r datasource.EntityRef) (datasource.EntityRef, error) {
	return p.ArchiveAt(ctx, datasource.ArchiveInput{Ref: r})
}

// ArchivableTypes is datasource.RecordArchiverV2's: the three this module's
// switch below actually serves.
func (p *Provider) ArchivableTypes(context.Context) ([]datasource.EntityType, error) {
	return []datasource.EntityType{
		datasource.EntityContact, datasource.EntityCompany, datasource.EntityRelationship,
	}, nil
}

// RefuseArchive is datasource.RecordArchiverV2's stage-time half: each store's
// own authority probes, run without the write.
func (p *Provider) RefuseArchive(ctx context.Context, r datasource.EntityRef) error {
	switch r.Type {
	case datasource.EntityContact:
		return p.store.RefuseArchiveContact(ctx, ids.From[ids.ContactKind](r.ID))
	case datasource.EntityCompany:
		return p.store.RefuseArchiveCompany(ctx, ids.From[ids.CompanyKind](r.ID))
	case datasource.EntityRelationship:
		return p.store.RefuseArchiveRelationship(ctx, r.ID)
	default:
		return &datasource.UnsupportedEntityError{Type: string(r.Type)}
	}
}

// ArchiveAt is Archive carrying the version the caller's authority named.
func (p *Provider) ArchiveAt(ctx context.Context, in datasource.ArchiveInput) (datasource.EntityRef, error) {
	switch in.Ref.Type {
	case datasource.EntityContact:
		v, err := p.store.ArchiveContact(ctx, ids.From[ids.ContactKind](in.Ref.ID), in.IfVersion)
		return ref(datasource.EntityContact, v.Id), err
	case datasource.EntityCompany:
		v, err := p.store.ArchiveCompany(ctx, ids.From[ids.CompanyKind](in.Ref.ID), in.IfVersion)
		return ref(datasource.EntityCompany, v.Id), err
	case datasource.EntityRelationship:
		row, err := p.store.ArchiveRelationship(ctx, in.Ref.ID, in.IfVersion)
		return edgeRef(row.ID), err
	default:
		return datasource.EntityRef{}, &datasource.UnsupportedEntityError{Type: string(in.Ref.Type)}
	}
}

// Merge folds source into target for contact/company and returns the
// survivor's ref. The store owns the collision-aware relink, the
// restrictive consent rule, and the single audit transaction.
func (p *Provider) Merge(ctx context.Context, in datasource.MergeInput) (datasource.EntityRef, error) {
	switch in.Type {
	case datasource.EntityContact:
		v, err := p.store.MergeContact(ctx, ids.From[ids.ContactKind](in.SourceID), ids.From[ids.ContactKind](in.TargetID), nil)
		return ref(datasource.EntityContact, v.Id), err
	case datasource.EntityCompany:
		v, err := p.store.MergeCompany(ctx, ids.From[ids.CompanyKind](in.SourceID), ids.From[ids.CompanyKind](in.TargetID), nil)
		return ref(datasource.EntityCompany, v.Id), err
	default:
		return datasource.EntityRef{}, &datasource.UnsupportedEntityError{Type: string(in.Type)}
	}
}

// PromoteLead exposes the features/01 §6.4 graduation to the tool surface
// (a provider extension: interfaces.md §3 has no promotion verb yet).
func (p *Provider) PromoteLead(
	ctx context.Context, id ids.UUID, trigger string, evidenceNote *string, ifVersion *int64, choice datasource.PromotionDealChoice,
) (datasource.EntityRef, bool, error) {
	in := PromotionDealInput(choice)
	in.Trigger, in.EvidenceNote, in.IfVersion = trigger, evidenceNote, ifVersion
	contact, merged, err := p.store.PromoteLead(ctx, ids.From[ids.LeadKind](id), in)
	return ref(datasource.EntityContact, contact.Id), merged, err
}

// WithParticipantRosterReader uses the owning module’s authorized reader so preview and execution share its policy.
func (p *Provider) WithParticipantRosterReader(read ParticipantRosterReader) *Provider {
	p.store = p.store.WithParticipantRosterReader(read)
	return p
}

// WithDealOpener connects machine qualification to the owning deal writer.
func (p *Provider) WithDealOpener(opener LeadDealOpener) *Provider {
	p.store = p.store.WithDealOpener(opener)
	return p
}
