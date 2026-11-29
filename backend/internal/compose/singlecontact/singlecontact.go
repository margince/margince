// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package singlecontact declares the deal filter that answers "which open deals
// depend on a single contact" without a second record kind in the query grammar.
//
// A deal matches when it is open and one live contact sits on its committee.
// The caller must be able to see that contact. A match never names or counts a
// hidden contact. A non-match can show that a hidden contact exists, as the
// withheld-seat count already does. A contact under a processing restriction
// never shows: it is left out of both counts.
//
// Held by: TestSingleContactDealsAreOneAnswerOnEveryDoor
// (backend/internal/compose/integration)
package singlecontact

import (
	"context"
	"maps"

	"github.com/margince/margince/backend/internal/compose/analyticsquery"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Token stands in for the committee count in a deal report's filter expression.
// The count depends on the caller's contact scope, which a static catalog
// cannot hold, so the engine binds it per request (reportsql.go).
const Token = "<<deal-single-contact:t>>" //nolint:gosec // an SQL placeholder the engine substitutes, not a credential

// ExprSQL is the filter over a deal report aliased t. Only an open deal can
// depend on a contact; a closed one reads false.
const ExprSQL = "(t.status = 'open' AND " + Token + ")"

// Clause is the committee test for the caller, with the scope's arguments bound
// through arg. It reads the seats deals.StakeholderSeats reads, and counts
// distinct contacts where that list has one entry per seat. The committee
// (every live seat the caller is not barred from) must hold one contact, and
// the caller must be able to see it. It asks the contact read grant itself.
func Clause(ctx context.Context, arg func(any) int) (string, error) {
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return "", err
	}
	seats, err := deals.StakeholderSeatBounds(ctx, "r.deal_id = t.id", arg)
	if err != nil {
		return "", err
	}
	return "(SELECT count(DISTINCT p.id) = 1 AND count(DISTINCT p.id) FILTER (WHERE " + seats.Visible +
		") = 1 FROM " + seats.From + " WHERE " + seats.Where + ")", nil
}

// Extend adds the filter to a deal report's vocabulary. The maps are copied,
// because every request shares the prebuilt catalog. The filter reads contacts
// and the edges to them, so it owes both grants.
func Extend(filters, grants map[string]string) (outFilters, outGrants map[string]string) {
	outFilters = maps.Clone(filters)
	if outFilters == nil {
		outFilters = map[string]string{}
	}
	outFilters[analyticsquery.FilterSingleContact] = ExprSQL
	outGrants = maps.Clone(grants)
	if outGrants == nil {
		outGrants = map[string]string{}
	}
	outGrants[analyticsquery.FilterSingleContact] = "contact relationship"
	return outFilters, outGrants
}
