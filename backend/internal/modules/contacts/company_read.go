// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Reading one company: the three entry points a caller can arrive
// through, and the one row read they all share.
//
// Split from company.go because that file had grown past the 500-line
// cap carrying the create, the update, the replace-sets and this at once. The
// read is a concept of its own: it is where the computed fields are attached,
// where the archived filter is honoured, and where every column the record
// carries is scanned in one place.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// GetCompany reads one company under the caller's own gates: the
// object grant first, then row visibility, then the row itself. The grant is
// asked before the transaction as well as inside EnsureReadable, so a caller
// holding none costs no connection.
func (s *Store) GetCompany(ctx context.Context, id ids.CompanyID, archived storekit.ArchivedFilter) (companiesapi.Company, error) {
	if err := auth.Require(ctx, "company", principal.ActionRead); err != nil {
		return companiesapi.Company{}, err
	}
	var out companiesapi.Company
	err := s.tx(ctx, func(tx pgx.Tx) (err error) {
		active, err := s.activeColumnsIn(ctx, tx, "company")
		if err != nil {
			return err
		}
		out, err = getCompanyInTx(s.withRollupAsOf(ctx), tx, id, archived, active)
		return err
	})
	return out, err
}

// GetCompanyTx is GetCompany for a caller that already opened a
// transaction — the composite record read, which must see every one of its
// sections at the same instant and cannot afford a second connection per
// section. Same gates in the same order; only the transaction is borrowed.
//
// active is the caller's to fetch, with ActiveCompanyColumns, before it
// opens that transaction: the catalog read runs a transaction of its own, and a
// second connection taken from inside the caller's would commit separately and
// block undetectably against a lock the caller already holds.
func (s *Store) GetCompanyTx(ctx context.Context, tx pgx.Tx, id ids.CompanyID,
	archived storekit.ArchivedFilter, active CustomColumns,
) (companiesapi.Company, error) {
	return getCompanyInTx(s.withRollupAsOf(ctx), tx, id, archived, active.cols)
}

// getCompanyInTx is the shared body of the store-opened and
// caller-opened company reads.
func getCompanyInTx(ctx context.Context, tx pgx.Tx, id ids.CompanyID,
	archived storekit.ArchivedFilter, active []fieldcatalog.Column,
) (companiesapi.Company, error) {
	if err := auth.EnsureReadable(ctx, tx, "company", id.UUID); err != nil {
		return companiesapi.Company{}, err
	}
	out, err := readCompany(ctx, tx, id, archived, active)
	if err != nil {
		return companiesapi.Company{}, err
	}
	// Sampled once for this read. The open-deal count and the pipeline total
	// come from one rollup row read at this date. A response never pairs a
	// count from one FX day with a total from the next.
	asOf := rollupAsOf(ctx)
	// The contact count, on the single read too, so the page a list row opens
	// into agrees with the row. Attached here rather than in readCompany: a
	// write's before-image has no use for it.
	idx := map[openapi_types.UUID]*companiesapi.Company{out.Id: &out}
	if err := fillContactCounts(ctx, tx, idx, []ids.UUID{id.UUID}); err != nil {
		return companiesapi.Company{}, fmt.Errorf("read company counts: %w", err)
	}
	// STATE-4: open_deal_count and the computed fields share the list's gate.
	// The gate is a pure permission check (no query). A caller without both
	// grants never pays for the rollup read, and both fields stay nil, so
	// omitempty drops their keys on marshal (T1). With both grants, one rollup
	// statement feeds both fields.
	if pipelineCountsVisible(ctx) {
		open, err := openPipelineRollup(ctx, tx, id, asOf)
		if err != nil {
			return companiesapi.Company{}, fmt.Errorf("read open pipeline rollup: %w", err)
		}
		out.OpenDealCount = &open.dealCount
		rows := companyComputedFields(open)
		out.ComputedFields = &rows
	}
	return out, nil
}

// readCompanyRow is one company row with its children, and what a before-image
// or an internal check reads.
func readCompanyRow(ctx context.Context, tx pgx.Tx, id ids.CompanyID, archived storekit.ArchivedFilter, active []fieldcatalog.Column) (companiesapi.Company, error) {
	q := `SELECT ` + companyColumns + storekit.SelectSuffix(active) + ` FROM company WHERE id = $1`
	if archived == storekit.LiveOnly {
		q += ` AND archived_at IS NULL`
	}
	o, err := scanCompany(tx.QueryRow(ctx, q, id), active, nil)
	if errors.Is(err, pgx.ErrNoRows) {
		return companiesapi.Company{}, apperrors.ErrNotFound
	}
	if err != nil {
		return companiesapi.Company{}, err
	}
	companies := []companiesapi.Company{o}
	if err := stampCompanyCapabilities(ctx, tx, companies); err != nil {
		return companiesapi.Company{}, err
	}
	if err := attachCompanyDomains(ctx, tx, companies); err != nil {
		return companiesapi.Company{}, err
	}
	if err := attachCompanyRelationshipTypes(ctx, tx, companies); err != nil {
		return companiesapi.Company{}, err
	}
	if err := attachCompanyPartners(ctx, tx, companies); err != nil {
		return companiesapi.Company{}, err
	}
	return companies[0], nil
}

// LastActivityDaySQL says the activity a company's stored clock names is a day
// entry, so days since it count from its own date. company is the table or its
// alias, SQL the caller renders.
func LastActivityDaySQL(company string) string {
	return occurredday.ClockIsDaySQL(storekit.CompanyClockRowsSQL(company), company+".last_activity_at")
}

// scanCompany scans core + active custom columns; extra receives
// any trailing expressions the caller's SELECT appended (the sorted
// list's cursor key). A non-nil rung receives the dormancy column only the
// list selects, which sits between the core and the custom columns.
func scanCompany(row pgx.Row, active []fieldcatalog.Column, rung **string, extra ...any) (companiesapi.Company, error) {
	var o companiesapi.Company
	var id ids.UUID
	var ownerID, parentID, mergedInto *ids.UUID
	var lifecycle string
	var addr commonapi.Address
	var resolvedCountries []string
	var logoObjectKey *string
	var linkedinURL, email *string
	var version int64
	var visibility string
	var assessAgainst *ids.UUID
	var authorName, authorSeatName *string
	var authorID *ids.UUID
	var lastActivityDay bool

	dests := []any{
		&id, &o.DisplayName, &o.LegalName, &o.Description, &o.Industry, &o.SizeBand, &ownerID, &visibility,
		&addr.Line1, &addr.Line2, &addr.City, &addr.Region, &addr.PostalCode, &addr.Country,
		&resolvedCountries,
		&lifecycle, &parentID, &mergedInto, &logoObjectKey, &linkedinURL, &o.Phone, &email, &o.Source, &o.CapturedBy,
		&o.SourceSystem, &authorID, &authorName, &authorSeatName,
		&version, &o.CreatedAt, &o.UpdatedAt, &o.ArchivedAt, &o.IsAnchor,
		&o.LastActivityAt, &o.LegalHold, &assessAgainst, &lastActivityDay,
	}
	if rung != nil {
		dests = append(dests, rung)
	}
	cf := storekit.ScanDests(active)
	if err := row.Scan(append(append(dests, cf...), extra...)...); err != nil {
		return o, err
	}
	if values := storekit.ExtractValues(active, cf); len(values) > 0 {
		o.AdditionalProperties = values
	}

	o.Id = openapi_types.UUID(id)
	o.OwnerId = uuidPtr(ownerID)
	if v := companiesapi.CompanyVisibility(visibility); v != "" {
		o.Visibility = &v
	}
	o.ParentCompanyId = uuidPtr(parentID)
	o.MergedIntoId = uuidPtr(mergedInto)
	lc := companiesapi.CompanyStatus(lifecycle)
	o.Status = &lc
	o.LogoUrl = LogoURL(id, logoObjectKey, LogoWide)
	o.LinkedinUrl = linkedinURL
	if email != nil {
		o.Email = new(openapi_types.Email(*email))
	}
	o.AssessAgainstEntityId = uuidPtr(assessAgainst)
	if a := addressOrNil(addr); a != nil {
		o.Address = a
	}
	o.AddressCountryMismatch = addressCountryMismatch(addr.Country, resolvedCountries)
	o.Version = &version
	o.LastActivityPrecision = occurredday.ClockPrecision[commonapi.OccurredPrecision](o.LastActivityAt, lastActivityDay)
	o.Author = sourceAuthorOf(authorID, authorSeatName, authorName, o.SourceSystem)
	o.ImportedFrom = provenance.ImportedFrom(o.SourceSystem)
	return o, nil
}

func attachCompanyDomains(ctx context.Context, tx pgx.Tx, companies []companiesapi.Company) error {
	if len(companies) == 0 {
		return nil
	}
	idx := make(map[openapi_types.UUID]*companiesapi.Company, len(companies))
	companyIDs := make([]ids.UUID, len(companies))
	for i := range companies {
		idx[companies[i].Id] = &companies[i]
		companyIDs[i] = ids.UUID(companies[i].Id)
	}

	rows, err := tx.Query(ctx,
		`SELECT company_id, id, domain, is_primary, source, captured_by
		 FROM company_domain WHERE company_id = ANY($1) AND archived_at IS NULL
		 ORDER BY is_primary DESC, created_at`, companyIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var companyID, domainID ids.UUID
		var d companiesapi.CompanyDomain
		if err := rows.Scan(&companyID, &domainID, &d.Domain, &d.IsPrimary, &d.Source, &d.CapturedBy); err != nil {
			return err
		}
		d.Id = openapi_types.UUID(domainID)
		o := idx[openapi_types.UUID(companyID)]
		if o.Domains == nil {
			o.Domains = &[]companiesapi.CompanyDomain{}
		}
		*o.Domains = append(*o.Domains, d)
		// website_url is DERIVED, never stored (ADR-0085): the primary domain
		// row is the canonical fact and a second column for it would be the
		// duplication that decision closes. The query already orders primary
		// first, so the first row for a company is the one to render.
		if o.WebsiteUrl == nil && d.IsPrimary {
			website := "https://" + d.Domain
			o.WebsiteUrl = &website
		}
	}
	return rows.Err()
}
