// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// CompanyMatchKeys answers the keys of a company. DedupeCompany answers the
// company for a name and domain only when their folded, squashed text contains
// one of the keys. A caller narrows many names to the ones that carry a key.
//
// The domain lanes need a held domain, whole or under a subdomain. A name that
// spells a domain contains it too. The name lane files a pair only when the
// two names are one brand (keepCorroborated). A candidate brings no address or
// number, so only that rule can pass, and then its name contains the brand.
// An archived company answers no keys, because no lane returns it.
func CompanyMatchKeys(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID) ([]string, error) {
	if err := auth.Require(ctx, "company", principal.ActionRead); err != nil {
		return nil, err
	}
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
