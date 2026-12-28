// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// The deal's field masks, applied where the row meets the wire. A rep reads
// every deal in the workspace; the amount of one that is not theirs to change
// is withheld — null, and named in masked_fields so the reader can tell it
// from an amount nobody entered.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auditattribution"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/fieldmask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// maskObject is the RBAC object a deal's masks are configured under — a
// different vocabulary from dealTable, which happens to spell it the same way:
// the object is what an administrator writes in field_mask, the table is what
// Postgres calls the relation, and renaming one would not rename the other.
//
// The database holds this package to it: maskable_field carries this name
// against every key below, and field_mask references that pair, so a mask
// naming something nothing here withholds is refused where it is written
// rather than going quietly inert where it is read.
const maskObject = fieldmask.Deal

// dealWithholders is how each field a mask may name is withheld on the wire.
// WHICH fields those are, and what each drags with it, is the fieldmask
// package's — every surface that meets a masked deal reads that one table, and
// this is the half only the deal can do: nulling the struct.
//
// The keys are checked against the catalog by
// TestEveryMaskableDealFieldHasSomethingThatWithholdsIt, so a field added
// there and forgotten here fails rather than going quietly unenforced.
//
//nolint:goconst // wire field names against column names, each its own vocabulary
var dealWithholders = map[string]func(*commonapi.Deal){
	"work_starts_on":     func(d *commonapi.Deal) { d.WorkStartsOn = nil },
	"amount_minor":       func(d *commonapi.Deal) { d.AmountMinor, d.BillingMonths, d.BillingModel = nil, nil, nil },
	"expected_arr_minor": func(d *commonapi.Deal) { d.ExpectedArrMinor = nil },
	"currency":           func(d *commonapi.Deal) { d.Currency = nil },
	// The three references. They are withheld by the same mechanism as a role
	// mask because the reader needs the same thing from them: a null they can
	// tell from an empty field. Which rows they are withheld ON is a different
	// question, answered per row by unreadableReferences.
	filterCompanyID:         func(d *commonapi.Deal) { d.CompanyId = nil },
	filterProjectID:         func(d *commonapi.Deal) { d.ProjectId = nil },
	filterPartnerCompanyID:  func(d *commonapi.Deal) { d.PartnerCompanyId = nil },
	partnerAttributionField: func(d *commonapi.Deal) { d.PartnerAttribution = nil },
}

// finishDealPage is what every page of deals goes through before it leaves the
// store, a single read's one-row page included. It applies the read masks
// and names who created each deal and who set its probability. It also names
// the main contact and dates the newest email on each card. The lists and the
// single read share it, so a pass added here reaches all three.
func finishDealPage(ctx context.Context, tx pgx.Tx, page []commonapi.Deal) error {
	if err := attachDealBilling(ctx, tx, page); err != nil {
		return err
	}
	if err := maskDeals(ctx, tx, page); err != nil {
		return err
	}
	if err := auditattribution.StampCreators(ctx, tx, "deal", page,
		func(d commonapi.Deal) ids.UUID { return ids.UUID(d.Id) },
		auditattribution.NoneWithheld[commonapi.Deal],
		func(d *commonapi.Deal, who *commonapi.PrincipalAttribution) { d.CreatedBy = who }); err != nil {
		return err
	}
	if err := stampProbabilitySetters(ctx, tx, page); err != nil {
		return err
	}
	if err := attachMainContact(ctx, tx, page); err != nil {
		return err
	}
	return attachLastEmail(ctx, tx, page)
}

// finishDealForCaller is finishDealPage over ONE row about to leave the store
// — a single read, or the echo of a write, which is a read too.
func finishDealForCaller(ctx context.Context, tx pgx.Tx, d commonapi.Deal) (commonapi.Deal, error) {
	one := []commonapi.Deal{d}
	if err := finishDealPage(ctx, tx, one); err != nil {
		return commonapi.Deal{}, err
	}
	return one[0], nil
}

// maskDeals withholds, per row, what this reader may not have: the columns
// their ROLE masks, and the references naming a record they could not open.
// auth.ApplyFieldMasks is the shared pass every masked record type goes
// through; this spends its own round trips only on what is deal-specific —
// write authority, and which references the page's rows point at.
func maskDeals(ctx context.Context, tx pgx.Tx, deals []commonapi.Deal) error {
	dealID := func(d commonapi.Deal) ids.UUID { return ids.UUID(d.Id) }
	writable, err := auth.StampRecordAffordances(ctx, tx, auth.DealArchive, deals, dealID,
		func(d *commonapi.Deal, may bool) { d.Writable = &may },
		func(d *commonapi.Deal, may bool) { d.Archivable = &may }, func(row *commonapi.Deal, reason *string) { row.WriteRefusal = reason })
	if err != nil {
		return err
	}
	extra, err := unreadableReferences(ctx, tx, deals)
	if err != nil {
		return err
	}
	return auth.ApplyFieldMasks(ctx, tx, maskObject, deals, dealID, dealWithholders,
		func(d *commonapi.Deal, names []string) { d.MaskedFields = &names },
		extra, writable)
}

// unreadableReferences answers, for each row of the page, which of a deal's
// links to another record this caller could not open — the extra names
// auth.ApplyFieldMasks withholds alongside the role's own masks. Every seat of
// the workspace reads every deal — a deal is customer identity — but the
// records it POINTS AT are not: a company can be capture-private to the
// colleague who captured it, and a project keeps its own own/team row scope.
// Handing the id back regardless would make the deal an existence oracle over
// rows the reader's own company and project reads would refuse.
//
// The write path has enforced exactly this rule all along: applyDealLinkPatches
// gates all three references with auth.EnsureLinkTarget before setting them.
// The system already agrees you may not NAME a company you cannot see;
// this is the half that never asked when handing one back.
//
// ONE statement per referenced table for the whole page, never a probe per row.
func unreadableReferences(ctx context.Context, tx pgx.Tx, deals []commonapi.Deal) (func(int) []string, error) {
	companyIDs := make([]ids.UUID, 0, 2*len(deals))
	projectIDs := make([]ids.UUID, 0, len(deals))
	for _, d := range deals {
		// partner_company_id points at the same table as company_id, so one
		// company query answers both arms.
		for _, ref := range []*openapi_types.UUID{d.CompanyId, d.PartnerCompanyId} {
			if ref != nil {
				companyIDs = append(companyIDs, ids.UUID(*ref))
			}
		}
		if d.ProjectId != nil {
			projectIDs = append(projectIDs, ids.UUID(*d.ProjectId))
		}
	}
	// VisibleSubset answers an empty list without a round trip, so a page that
	// names no company or no project pays for neither.
	visibleCompanies, err := auth.VisibleSubset(ctx, tx, "company", companyIDs)
	if err != nil {
		return nil, err
	}
	visibleProjects, err := auth.VisibleSubset(ctx, tx, "project", projectIDs)
	if err != nil {
		return nil, err
	}
	return func(i int) []string {
		d := deals[i]
		var extra []string
		if d.CompanyId != nil && !visibleCompanies[ids.UUID(*d.CompanyId)] {
			extra = append(extra, filterCompanyID)
		}
		if d.PartnerCompanyId != nil && !visibleCompanies[ids.UUID(*d.PartnerCompanyId)] {
			extra = append(extra, filterPartnerCompanyID)
		}
		if d.ProjectId != nil && !visibleProjects[ids.UUID(*d.ProjectId)] {
			extra = append(extra, filterProjectID)
		}
		return extra
	}, nil
}

// refuseMaskedSort refuses a sort over a column the caller's role masks on any
// row, through the refusal every list offering a maskable order shares. The
// deal's own contribution is which of its columns can be withheld at all.
//
// The Value sort orders by the base value. A mask on any input
// fieldmask.DealBaseValueInputs names refuses it, the currency included.
func refuseMaskedSort(ctx context.Context, sort *string) error {
	withholdable := func(field string) bool {
		_, ok := dealWithholders[field]
		return ok
	}
	if !sortsByValue(sort) {
		return auth.RefuseMaskedSort(ctx, maskObject, sort, withholdable)
	}
	for _, input := range fieldmask.DealBaseValueInputs() {
		if err := auth.RefuseMaskedSort(ctx, maskObject, &input, withholdable); err != nil {
			return err
		}
	}
	return nil
}

func attachDealBilling(ctx context.Context, tx pgx.Tx, deals []commonapi.Deal) error {
	if len(deals) == 0 {
		return nil
	}
	keys := make([]ids.UUID, len(deals))
	for i, d := range deals {
		keys[i] = ids.UUID(d.Id)
	}
	visible, err := auth.VisibleSubset(ctx, tx, dealTable, keys)
	if err != nil {
		return err
	}
	var allowed []ids.UUID
	for _, id := range keys {
		if visible[id] {
			allowed = append(allowed, id)
		}
	}
	rows, err := tx.Query(ctx, `SELECT deal_id, billing_model, billing_interval_months, interval_count
 FROM deal_line_item WHERE deal_id=ANY(@deals)`, pgx.StrictNamedArgs{"deals": allowed})
	if err != nil {
		return fmt.Errorf("read deal billing: %w", err)
	}
	defer rows.Close()
	byDeal := make(map[ids.UUID][]DealLineInput)
	for rows.Next() {
		var id ids.UUID
		var line DealLineInput
		if err := rows.Scan(&id, &line.BillingModel, &line.IntervalMonths, &line.IntervalCount); err != nil {
			return fmt.Errorf("scan deal billing: %w", err)
		}
		byDeal[id] = append(byDeal[id], line)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read deal billing rows: %w", err)
	}
	for i, id := range keys {
		deals[i].BillingModel, deals[i].BillingMonths = dealBilling(byDeal[id])
	}
	return nil
}
