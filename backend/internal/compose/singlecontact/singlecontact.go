// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package singlecontact declares the deal filter that answers "which open deals
// depend on a single contact" without a second record kind in the query grammar.
//
// A deal matches when it is open and one live contact sits on its committee.
// The caller must be able to see that contact. A deal whose committee holds a
// contact the caller may not see does not match. A match is then never the way
// to learn that a hidden contact exists.
//
// Held by: TestSingleContactDealsAreOneAnswerOnEveryDoor
// (backend/internal/compose/integration)
package singlecontact

import (
	"context"
	"maps"

	"github.com/margince/margince/backend/internal/compose/analyticsquery"
	"github.com/margince/margince/backend/internal/modules/deals"
)

// Token stands in for the committee count in a deal report's filter expression.
// The count depends on the caller's contact scope, which a static catalog
// cannot hold, so the engine binds it per request (reportsql.go).
const Token = "<<deal-single-contact:t>>" //nolint:gosec // an SQL placeholder the engine substitutes, not a credential

// ExprSQL is the filter over a deal report aliased t. Only an open deal can
// depend on a contact; a closed one reads false.
const ExprSQL = "(t.status = 'open' AND " + Token + ")"

// Clause is the committee test for the caller, with the scope's arguments bound
// through arg. It reads the seats deals.StakeholderSeats reads. The committee
// (every live seat the caller is not barred from) must hold one contact. The
// caller must be able to see that contact.
func Clause(ctx context.Context, arg func(any) int) (string, error) {
	seats, err := deals.StakeholderSeatBounds(ctx, "r.deal_id = t.id", arg)
	if err != nil {
		return "", err
	}
	count := "(SELECT count(DISTINCT p.id) FROM " + seats.From + " WHERE " + seats.Where
	return "(" + count + ") = 1 AND " + count + " AND (" + seats.Visible + ")) = 1)", nil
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
