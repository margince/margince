// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Placing a ghost at an account (ADR-0078 §2.1b) — the employer half of the
// matcher, split from the contact half so each file holds one concept.
//
// It answers the weaker of the two questions the import exists for: not "who
// is this contact" but "does this connection work somewhere we sell to". A
// wrong answer here misattributes a reach count; a wrong answer on the contact
// side attaches a stranger to a customer record. The two carry different
// evidence bars for that reason.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func matchGhostCompanies(ctx context.Context, tx pgx.Tx) error {
	// Resolved in Go rather than SQL because the account key is
	// NormalizeCompanyName — case- and accent-folded AND stripped of its trailing
	// legal suffix, so a connection at "Acme GmbH" reaches the account stored
	// as "Acme". Reproducing that strip in SQL would be a second spelling of
	// the PO-PARAM-1 suffix list, and two spellings of a normalizer drift
	// until they disagree about a customer's name.
	companies, err := companyKeys(ctx, tx)
	if err != nil {
		return err
	}
	if len(companies) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id, owner_user_id, company_name FROM linkedin_connection
		 WHERE company_name IS NOT NULL AND tombstoned_at IS NULL`)
	if err != nil {
		return fmt.Errorf("contacts: reading LinkedIn connections to place: %w", err)
	}
	var ghostIDs, companyIDs []ids.UUID
	for rows.Next() {
		var ghost, ghostOwner ids.UUID
		var company string
		if err := rows.Scan(&ghost, &ghostOwner, &company); err != nil {
			rows.Close()
			return err
		}
		// The SAME cleaner the import applies, then the narrow fallbacks. A
		// fallback is accepted only when it resolves to exactly one account —
		// companyKeys already drops every ambiguous key — so a looser lookup can
		// widen what is FOUND without ever widening what is GUESSED.
		employerForm := companyLegalForm(cleanLinkedInCompany(company))
		for _, key := range companyStringKeys(company) {
			company, known := companies[key]
			if !known {
				continue
			}
			// A different legal form stops the search as a privacy refusal does:
			// a looser key would only reach the same account by a weaker claim.
			if company.namesAnotherEntity(employerForm) {
				break
			}
			// A key that resolves ONLY to an account this member may not be
			// told about stops the search rather than falling through to a
			// looser key: the looser key is a weaker claim, and answering a
			// privacy refusal with a worse guess is not an improvement.
			if company.reachableBy(ghostOwner) {
				ghostIDs = append(ghostIDs, ghost)
				companyIDs = append(companyIDs, company.id)
			}
			break
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(ghostIDs) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE linkedin_connection g
		   SET matched_company_id = t.company_id, updated_at = now()
		  FROM unnest($1::uuid[], $2::uuid[]) AS t(ghost_id, company_id)
		 WHERE g.id = t.ghost_id AND g.matched_company_id IS DISTINCT FROM t.company_id`,
		ghostIDs, companyIDs); err != nil {
		return fmt.Errorf("contacts: attaching LinkedIn connections to accounts: %w", err)
	}
	return nil
}

// companyCandidate is one account a ghost could be placed at, with what capture
// privacy needs to decide whether THIS ghost's owner may be told about it.
type companyCandidate struct {
	id      ids.UUID
	private bool
	owner   ids.UUID
	// legalForm is the account's own legal form (companyLegalForm), "" when
	// its name carries none.
	legalForm string
}

// namesAnotherEntity reports whether an employer written with one legal form
// names an account written with another. "Acme GmbH" and "Acme Inc" can be two
// companies in two countries. A form missing on either side is no evidence
// either way, since a member writes "Acme" for "Acme GmbH".
func (c companyCandidate) namesAnotherEntity(employerForm string) bool {
	return employerForm != "" && c.legalForm != "" && employerForm != c.legalForm
}

// reachableBy answers whether a member may have their connection placed at this
// account.
//
// The capture-privacy arm, matching ghostOwnerCapturePrivacy on the contact
// side. Row scope arrives through the caller's own clause, because the sweep
// runs under each owner's real principal. Placing a connection at an account the member cannot read would report its
// existence to them through a reach count — the arithmetic on that payload is
// differenceable, so an account in neither the visible list nor the unresolved
// total would itself be the disclosure.
func (c companyCandidate) reachableBy(member ids.UUID) bool {
	return !c.private || c.owner == member
}

// companyKeys is every live account by its normalized name. An ambiguous key —
// two accounts that normalize the same — is dropped rather than picked
// between: attaching a colleague's network to the wrong account is a worse
// answer than attaching it to none.
func companyKeys(ctx context.Context, tx pgx.Tx) (map[string]companyCandidate, error) {
	// The caller's company row scope, because this pass now runs under the ghost
	// OWNER's own authority: an account outside their scope must not become a
	// placement, or a reach count reports an account they may not read.
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	scope, err := auth.ScopeClauseFor(ctx, "company", "o", arg)
	if err != nil {
		return nil, err
	}
	visible := sqlAlwaysVisible
	if scope != "" {
		visible = scope
	}
	rows, err := tx.Query(ctx, storekit.SQLf(`
		SELECT o.id, o.display_name, o.visibility = 'owner',
		       coalesce(o.owner_id, '00000000-0000-0000-0000-000000000000'::uuid)
		  FROM company o WHERE o.archived_at IS NULL AND (%s)`, visible), args...)
	if err != nil {
		return nil, fmt.Errorf("contacts: reading accounts for LinkedIn placement: %w", err)
	}
	defer rows.Close()
	out := map[string]companyCandidate{}
	ambiguous := map[string]bool{}
	for rows.Next() {
		var c companyCandidate
		var name string
		if err := rows.Scan(&c.id, &name, &c.private, &c.owner); err != nil {
			return nil, err
		}
		key := NormalizeCompanyName(name)
		if key == "" {
			continue
		}
		c.legalForm = companyLegalForm(name)
		if _, seen := out[key]; seen {
			ambiguous[key] = true
			continue
		}
		out[key] = c
	}
	for key := range ambiguous {
		delete(out, key)
	}
	return out, rows.Err()
}
