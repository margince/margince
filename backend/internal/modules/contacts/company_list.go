// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The company list read: the shared listPage runner bound to the
// company table — DM-VOCAB-2 sort vocabulary, the shared filter
// chain, and the company row scan + domain attachment.

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/dormancy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/companytypes"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// companyEntity is the company's auth object and table name.
const companyEntity = "company"

// maxCompanyIDFilter bounds the id filter, matching the contract's maxItems:
// one board's worth of companies, not an export.
const maxCompanyIDFilter = 100

// companyNameColumn is the company's display column — the quick-find
// target and the DM-VOCAB-2 name sort key.
const companyNameColumn = "display_name"

// ListCompaniesInput carries the company list's contract
// parameters.
type ListCompaniesInput struct {
	// TagIDs narrows to the accounts carrying these tags, combined by TagMode.
	// The predicate is storekit's, shared with the contact and deal lists.
	TagIDs  []ids.UUID
	TagMode storekit.TagMode
	// IDs narrows to these companies, at most maxCompanyIDFilter of them.
	IDs []ids.UUID
	// IncludeAnchor admits the installation's own company (ADR-0082/A127).
	IncludeAnchor bool
	Cursor        *string
	Offset        *int
	Limit         *int
	Query         *string
	OwnerID       *ids.UserID
	// OwnerTeamID narrows to a team's rows; Unassigned to the unowned queue.
	// Both narrow the caller's row scope and never widen it — see
	// storekit.OwnershipClause, which also refuses two of them at once.
	OwnerTeamID *ids.TeamID
	Unassigned  *bool
	// Two questions, asked separately because one value could not answer both.
	// Status is where the account stands with us: an account holds one, and the
	// filter matches any of the ones named. RelationshipType is what the company
	// is to us and holds several: a partner is often a customer as well.
	Status []string
	// StatusAny names more stages an account may be at. A wrong value is
	// reported under its own parameter, status_any.
	StatusAny        []string
	RelationshipType *string
	// ExtensionRelationshipType is RelationshipType for an `ext:<unit>:<type>`
	// value, kept apart so the closed core enum stays closed.
	ExtensionRelationshipType *string
	// Industry is free text on the record; SizeBand is the contract's enum.
	Industry *string
	SizeBand *string
	// SourceSystem and SourceID narrow, together, to the company holding that
	// id in the outside system.
	SourceSystem *string
	SourceID     *string
	// Domain narrows to the account that lists one domain — the
	// employer-inference lookup, spelled as a filter over the same
	// company_domain rows the page attaches.
	Domain          *string
	IncludeArchived bool
	// CapturedByKind filters on the captured_by prefix (ADR-0075/A121 §3a).
	CapturedByKind *string
	// AiWritten filters on whether an AI wrote into the record (§3a).
	AiWritten *bool
	// Sort is the contract's sort spec, validated against the core
	// vocabulary below plus the workspace's active cf_ columns.
	Sort *string
	// CustomFilters carries the request's cf_* query parameters —
	// equality matches against active custom columns (storekit listquery).
	CustomFilters map[string]string
	// Membership narrows to one list's members (list_id).
	Membership storekit.ListMemberFilter
	// MemberOf is the list a seam caller narrowed to; the provider resolves it
	// into Membership before the read.
	MemberOf *ids.UUID
	// Partner narrows to companies whose live partner programme matches.
	Partner partnerProgramFilter
	// Dormancy narrows to the companies on one rung of the dormancy ladder.
	Dormancy *string
}

// companyListFields is the company list's core sortable
// vocabulary — exactly the data-model §13.5 DM-VOCAB-2 set; active cf_
// columns join it per request.
var companyListFields = map[string]storekit.SortField{
	createdAtColumn:    storekit.Column(storekit.KindTimestamp),
	updatedAtColumn:    storekit.Column(storekit.KindTimestamp),
	companyNameColumn:  storekit.Column(fieldcatalog.TypeText),
	ownerIDColumn:      storekit.OwnerNameSort(companyEntity),
	lastActivityColumn: storekit.Column(storekit.KindTimestamp),
	columnDescription:  storekit.Column(fieldcatalog.TypeText),
	// The column the list draws, in the funnel's order rather than the
	// alphabet's. The cursor field is renamed with the order it continues.
	filterStatus: {Kind: fieldcatalog.TypeNumber, Expr: orderByLifecycle, CursorField: "status_funnel"},
	// The three the list draws and does not store (company_sorts.go).
	"website_url":     {Kind: fieldcatalog.TypeText, Expr: orderByPrimaryDomain},
	"contact_count":   {Kind: fieldcatalog.TypeNumber, Expr: orderByContactCount},
	"open_deal_count": {Kind: fieldcatalog.TypeNumber, Expr: orderByOpenDealCount},
}

// companyDomainClause narrows the page to the account that lists one
// domain, or "" when the caller named none.
//
// The value is reduced by the SAME parse the write path applies
// (parseCompanyDomains → values.ParseDomain), so a caller who pasted
// `https://www.acme.example/careers` out of a signature asks about the host
// the column actually holds. A value that reduces to no host at all matches
// nothing, which is the honest answer to a domain that is not one — the
// caller asked about an account by something no account can list.
//
// Domain-row liveness follows the caller's own archived question. A live page
// compares against live domain rows: the account that holds the domain NOW is
// the one a lookup means, and `uq_company_domain` indexes exactly those. But
// archiving an account archives its domain rows in the same transaction, so
// pinning liveness here would make `include_archived=true&domain=…` a page
// that can never contain the archived account that held it — an empty answer
// reading "nobody ever had this", which is the same confident wrong answer
// this filter exists to prevent, inverted.
//
// EXISTS rather than a join: an account lists several domains, and a join
// would return it once per row the keyset cursor would then page over as if
// they were distinct accounts.
func companyDomainClause(domain *string, includeArchived bool, arg func(any) int) string {
	if domain == nil {
		return ""
	}
	live := " AND d.archived_at IS NULL"
	if includeArchived {
		live = ""
	}
	return storekit.SQLf(`EXISTS (
		SELECT 1 FROM company_domain d
		WHERE d.company_id = company.id
		  AND `+owndomain.FoldedEqualsSQL("d", "$%[1]d")+live+`)`,
		arg(foldDomainQuery(*domain)))
}

// foldDomainQuery reduces a caller's domain to the host company_domain
// stores, or to a value no row can carry when it names no host. It answers a
// string rather than a parse error because a filter that cannot match is a
// page with nothing in it, not a request the surface should refuse: the
// caller named an account by something, and no account has it.
func foldDomainQuery(raw string) string {
	parsed, err := owndomain.ParseDomain(raw)
	if err != nil {
		return ""
	}
	return parsed.String()
}

// ListCompanies is the row-scoped company list read:
// quick-find, owner, domain and custom-field filters,
// keyset pagination under the validated sort.
// companyCommonFilters is the shared filter set for an account list: every dial
// the contact and lead lists also carry, plus the domain an account is found by.
//
// Named for what it holds rather than for its list, because the rename put it
// next to listfilters.go's companyListFilters — the wire-name FilterSet — and
// two things called the same thing in one package is the defect this rename
// exists to remove.
func companyCommonFilters(in ListCompaniesInput) listFilters {
	return listFilters{
		IncludeArchived: in.IncludeArchived,
		CapturedByKind:  in.CapturedByKind,
		AiWritten:       in.AiWritten,
		entity:          companyEntity,
		OwnerID:         in.OwnerID,
		OwnerTeamID:     in.OwnerTeamID,
		Unassigned:      in.Unassigned,
		Query:           in.Query,
		CustomFilters:   in.CustomFilters,
		nameColumn:      companyNameColumn,
		identifier:      storekit.CompanyDomains,
		Membership:      in.Membership,
	}
}

// ListCompanies answers one page of accounts under the caller's row scope,
// filtered by the dials the contract declares and ordered by the shared sort.
func (s *Store) ListCompanies(ctx context.Context, in ListCompaniesInput) ([]crmcontracts.Company, storekit.Page, error) {
	return listPage(s.withRollupAsOf(ctx), s, in.Sort, in.Limit, companyListSpec(in, s.clock(), s.companyTypes))
}

// ListCompaniesTx is ListCompanies inside a caller-opened transaction. Same
// gate, filters and row scope; the catalog answer is threaded in because a
// caller-opened read cannot fetch it without a second connection.
func (s *Store) ListCompaniesTx(ctx context.Context, tx pgx.Tx, in ListCompaniesInput, active CustomColumns) ([]crmcontracts.Company, storekit.Page, error) {
	if err := auth.Require(ctx, companyEntity, principal.ActionRead); err != nil {
		return nil, storekit.Page{}, err
	}
	spec := companyListSpec(in, s.clock(), s.companyTypes)
	ctx, err := spec.prepare(s.withRollupAsOf(ctx), tx)
	if err != nil {
		return nil, storekit.Page{}, err
	}
	recs, page, err := listPageTx(ctx, tx, in.Sort, storekit.ClampLimit(in.Limit), active.cols, spec)
	if recs == nil {
		recs = []crmcontracts.Company{}
	}
	return recs, page, err
}

func companyListSpec(in ListCompaniesInput, now time.Time, declared companytypes.Registry) listPageSpec[crmcontracts.Company] {
	shared := companyCommonFilters(in)
	// The ladder is the installation's setting, read in the page's own
	// transaction before the filters render.
	var ladder dormancy.Ladder
	return listPageSpec[crmcontracts.Company]{
		entity: companyEntity,
		cursor: in.Cursor,
		offset: in.Offset,
		prepare: func(ctx context.Context, tx pgx.Tx) (context.Context, error) {
			if in.Dormancy == nil {
				return ctx, nil
			}
			policy, err := DormancyPolicyTx(ctx, tx)
			ladder = policy.Ladder
			return ctx, err
		},
		columns: func(context.Context, func(any) int) (string, error) { return companyColumns, nil },
		fields:  companyListFields,
		filters: func(ctx context.Context, active []fieldcatalog.Column, arg func(any) int) ([]string, error) {
			where, err := shared.clauses(active, arg)
			if err != nil {
				return nil, err
			}
			// The installation's own company is not one of the accounts this
			// list answers about, so it is excluded unless asked for
			// (ADR-0082). Appended here beside the other company-only
			// filters rather than in the shared set: the anchor is a fact about
			// companies, and no contact or deal has one.
			if !in.IncludeAnchor {
				where = append(where, "NOT is_anchor")
			}
			if len(in.IDs) > maxCompanyIDFilter {
				return nil, httperr.Validation("id", "too_many",
					fmt.Sprintf("name at most %d companies per request", maxCompanyIDFilter))
			}
			if len(in.IDs) > 0 {
				where = append(where, storekit.SQLf("company.id = ANY($%d)", arg(in.IDs)))
			}
			sourceKey, err := storekit.SourceKeyClauses(in.SourceSystem, in.SourceID, arg)
			if err != nil {
				return nil, err
			}
			where = append(where, sourceKey...)
			where = appendCompanyLinkClauses(ctx, where, in, arg)
			where, err = appendCompanyStandingClauses(ctx, where, in, ladder, now, arg)
			if err != nil {
				return nil, err
			}
			return appendCompanyEnumClauses(where, in, declared, arg)
		},
		scan: scanCompanyPage,
		attach: func(ctx context.Context, tx pgx.Tx, companies []crmcontracts.Company) error {
			if err := attachCompanyDomains(ctx, tx, companies); err != nil {
				return err
			}
			if err := attachCompanyRelationshipTypes(ctx, tx, companies); err != nil {
				return err
			}
			if err := attachCompanyPartners(ctx, tx, companies); err != nil {
				return err
			}
			if err := attachCompanyCreators(ctx, tx, companies); err != nil {
				return err
			}
			if err := storekit.AttachRowTags(ctx, tx, companyEntity, companies,
				func(o crmcontracts.Company) ids.UUID { return ids.UUID(o.Id) },
				func(o *crmcontracts.Company, tags []storekit.RowTag) { o.Tags = wireRowTags(tags) }); err != nil {
				return err
			}
			// One sample for the page, for the reason the single read binds
			// one: every row on it is counted against the same day.
			if err := stampCompanyCapabilities(ctx, tx, companies); err != nil {
				return err
			}
			return attachCompanyCounts(ctx, tx, companies, rollupAsOf(ctx))
		},
		cursorKey: func(last crmcontracts.Company) (time.Time, ids.UUID) {
			return last.CreatedAt, ids.UUID(last.Id)
		},
	}
}

// appendCompanyEnumClauses adds the narrowings on a closed vocabulary or free
// text column.
//
// A value outside an enum is a client mistake, not a selection that matches
// nothing. An empty 200 page would tell the reader the account list is empty
// when the contract never accepted the question. The check runs here, inside
// the store, so it lands after listPage's auth.Require.
func appendCompanyEnumClauses(where []string, in ListCompaniesInput, declared companytypes.Registry, arg func(any) int) ([]string, error) {
	// A slice, not a map, so a request wrong in both names `status` every time.
	for _, check := range []struct {
		param  string
		stages []string
	}{{filterStatus, in.Status}, {"status_any", in.StatusAny}} {
		for _, status := range check.stages {
			if !crmcontracts.ListCompaniesParamsStatus(status).Valid() {
				return nil, httperr.Validation(check.param, "not_a_known_value",
					"filter by the account stages the contract defines, or leave the parameter off")
			}
		}
	}
	if stages := append(slices.Clone(in.Status), in.StatusAny...); len(stages) > 0 {
		where = append(where, storekit.SQLf("status = ANY($%d)", arg(stages)))
	}
	if in.Industry != nil {
		if !crmcontracts.ListCompaniesParamsIndustry(*in.Industry).Valid() {
			return nil, httperr.Validation("industry", "not_a_known_value",
				"filter by one of the industries the contract defines, or leave the parameter off")
		}
		where = append(where, storekit.SQLf("industry = $%d", arg(*in.Industry)))
	}
	if in.SizeBand != nil {
		if !crmcontracts.ListCompaniesParamsSizeBand(*in.SizeBand).Valid() {
			return nil, httperr.Validation("size_band", "not_a_known_value",
				"filter by one of the size bands the contract defines, or leave the parameter off")
		}
		where = append(where, storekit.SQLf("size_band = $%d", arg(*in.SizeBand)))
	}
	if in.RelationshipType != nil {
		if !crmcontracts.ListCompaniesParamsRelationshipType(*in.RelationshipType).Valid() {
			return nil, httperr.Validation("relationship_type", "not_a_known_value",
				"filter by one of the relationship types the contract defines, or leave the parameter off")
		}
		where = append(where, relationshipTypeClause(arg(*in.RelationshipType)))
	}
	if in.ExtensionRelationshipType != nil {
		if _, known := declared.Lookup(*in.ExtensionRelationshipType); !known {
			return nil, httperr.Validation("extension_relationship_type", "not_a_known_value",
				"filter by a company type an installed extension declares, or leave the parameter off")
		}
		where = append(where, relationshipTypeClause(arg(*in.ExtensionRelationshipType)))
	}
	return where, nil
}

// relationshipTypeClause is EXISTS, not a join. An account carries several
// types, and a join would return it once per row for the keyset cursor to page over.
func relationshipTypeClause(argument int) string {
	return storekit.SQLf(`EXISTS (
		SELECT 1 FROM company_relationship_type rt
		WHERE rt.company_id = company.id
		  AND rt.relationship_type = $%d AND rt.archived_at IS NULL)`, argument)
}

// scanCompanyPage drains one list query's rows: each company
// plus, under a non-default sort, the row's cursor key (the trailing
// __cursor_key column CursorKeySuffix appended).
func scanCompanyPage(rows pgx.Rows, active []fieldcatalog.Column, sorted *storekit.ListSort) ([]crmcontracts.Company, []*string, error) {
	var companies []crmcontracts.Company
	var cursorKeys []*string
	for rows.Next() {
		var key *string
		extra := []any{}
		if sorted != nil {
			extra = append(extra, &key)
		}
		o, err := scanCompany(rows, active, extra...)
		if err != nil {
			return nil, nil, err
		}
		companies = append(companies, o)
		cursorKeys = append(cursorKeys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return companies, cursorKeys, nil
}

// appendCompanyLinkClauses adds the narrowings that reach ANOTHER table — a
// domain row and a tagging — rather than a column on company. They are
// grouped because they share that shape, and because the list they sit in has
// a size ceiling that a third one would push through.
func appendCompanyLinkClauses(
	ctx context.Context, where []string, in ListCompaniesInput, arg func(any) int,
) []string {
	if clause := companyDomainClause(in.Domain, in.IncludeArchived, arg); clause != "" {
		where = append(where, clause)
	}
	if clause := storekit.TagFilterClause(
		ctx, companyEntity, "company.id", in.TagIDs, in.TagMode, arg,
	); clause != "" {
		where = append(where, clause)
	}
	return where
}

// appendCompanyStandingClauses adds the narrowings on how the account stands
// with us: its partner programme and its rung on the dormancy ladder.
func appendCompanyStandingClauses(
	ctx context.Context, where []string, in ListCompaniesInput, ladder dormancy.Ladder, now time.Time, arg func(any) int,
) ([]string, error) {
	partner, err := companyPartnerClause(ctx, in.Partner, arg)
	if err != nil {
		return nil, err
	}
	if partner != "" {
		where = append(where, partner)
	}
	if in.Dormancy == nil {
		return where, nil
	}
	clause, err := dormancyClause(*in.Dormancy, ladder, now, arg)
	if err != nil {
		return nil, err
	}
	return append(where, clause), nil
}

// dormancyClause narrows to the companies on one rung today, by the window the
// company page's reading agrees with (dormancy.Ladder.WindowOf).
func dormancyClause(rung string, ladder dormancy.Ladder, now time.Time, arg func(any) int) (string, error) {
	if !slices.Contains(dormancy.Rungs(), dormancy.Rung(rung)) {
		return "", httperr.Validation("dormancy", "not_a_known_value",
			"filter by new, active, cooling, dormant or stale, or leave the parameter off")
	}
	asOf := fmt.Sprintf("$%d::timestamptz", arg(now))
	// A date-only last activity sits in the window from the start of its own date,
	// as the company page's reading counts it. The loosened window on the stored
	// column is the indexed range; the precision is read only for the rows in it.
	window := ladder.WindowOf(dormancy.Rung(rung))
	lastActivity := occurredday.StartAtSQL("company.last_activity_at",
		"(CASE WHEN "+LastActivityDaySQL("company")+" THEN 'day' ELSE 'instant' END)")
	return window.Loosened().SQL("company.last_activity_at", "company.created_at", asOf) + " AND " +
		window.SQL(lastActivity, "company.created_at", asOf), nil
}
