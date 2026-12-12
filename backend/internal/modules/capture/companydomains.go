// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/freemail"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func companyDomainsTx(ctx context.Context, tx pgx.Tx, domains []string) (map[string]DomainClass, error) {
	out := map[string]DomainClass{}
	if !auth.ReadGranted(ctx, "company") {
		return out, nil
	}
	type candidate struct {
		Domain    string   `json:"domain"`
		Spellings []string `json:"spellings"`
	}
	candidates := []candidate{}
	seen := map[string]bool{}
	for _, domain := range domains {
		domain = owndomain.Fold(domain)
		if domain == "" || seen[domain] {
			continue
		}
		seen[domain] = true
		spellings := append([]string{}, owndomain.Spellings(domain)...)
		spellings = append(spellings, freemail.Ancestors(domain)...)
		candidates = append(candidates, candidate{Domain: domain, Spellings: spellings})
	}
	if len(candidates) == 0 {
		return out, nil
	}
	encoded, err := json.Marshal(candidates)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT candidate.domain,matched.id,matched.display_name
 FROM jsonb_to_recordset(@domains::jsonb) candidate(domain text,spellings jsonb)
 CROSS JOIN LATERAL (
 SELECT c.id,c.display_name,d.domain AS company_domain,
 d.domain=ANY(ARRAY(SELECT jsonb_array_elements_text(candidate.spellings))) AS exact
 FROM company_domain d JOIN company c ON c.id=d.company_id
 WHERE (d.domain=ANY(ARRAY(SELECT jsonb_array_elements_text(candidate.spellings)))
 OR right(d.domain,length(candidate.domain)+1)='.'||candidate.domain)
 AND d.archived_at IS NULL AND c.archived_at IS NULL
 ORDER BY exact DESC,d.domain,c.id LIMIT 20
 ) matched ORDER BY candidate.domain,matched.exact DESC,matched.company_domain,matched.id`, pgx.NamedArgs{"domains": encoded})
	if err != nil {
		return nil, err
	}
	type match struct {
		Domain string
		ID     ids.UUID
		Name   string
	}
	matches, err := pgx.CollectRows(rows, pgx.RowToStructByPos[match])
	if err != nil {
		return nil, err
	}
	keys := make([]ids.UUID, 0, len(matches))
	for _, match := range matches {
		keys = append(keys, match.ID)
	}
	visible, err := auth.VisibleSubset(ctx, tx, "company", keys)
	if err != nil {
		return nil, err
	}
	for _, match := range matches {
		if out[match.Domain].Role == DomainRoleNone && visible[match.ID] {
			out[match.Domain] = DomainClass{Role: DomainRoleCompany, Company: match.Name}
		}
	}
	return out, nil
}
