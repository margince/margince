// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// CompanyMatchKeys answers the strings one of which a name or domain must
// contain, once folded and stripped of its word separators, for DedupeCompany
// to answer this company for it. A caller narrows a large set of names to the
// ones that may select the company, and asks DedupeCompany of those alone.
//
// Each lane of the ladder needs one key. The domain lanes need a held domain,
// whole or under a subdomain, and the name that spells a domain spells one too.
// The name lane files a pair only when the two names are one brand
// (keepCorroborated), and a candidate brings no address or number to share; so
// the candidate's squashed name equals the company's, and its whole name
// contains it. An archived company answers no keys, because no lane returns it.
func CompanyMatchKeys(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID) ([]string, error) {
	var display, legal string
	var domains []string
	err := tx.QueryRow(ctx, `
		SELECT c.display_name, coalesce(c.legal_name, ''),
		       coalesce((SELECT array_agg(d.domain) FROM company_domain d
		                  WHERE d.company_id = c.id AND d.archived_at IS NULL), '{}')
		  FROM company c
		 WHERE c.id = $1 AND c.archived_at IS NULL`, companyID).Scan(&display, &legal, &domains)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the company's match keys: %w", err)
	}
	var keys []string
	add := func(key string) {
		if key != "" && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	for _, name := range []string{display, legal} {
		add(squashedOf(companyNameForMatching(name)))
	}
	for _, domain := range domains {
		for _, spelling := range owndomain.Spellings(domain) {
			add(spelling)
		}
	}
	return keys, nil
}
