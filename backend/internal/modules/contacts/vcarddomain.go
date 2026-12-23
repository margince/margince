// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/freemail"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// An unclassified address can identify the named employer without becoming a work address.
func (s *Store) cardEmployerDomains(ctx context.Context, tx pgx.Tx, contact ids.ContactID, name string, existing *ids.CompanyID) ([]CompanyDomainInput, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT email_domain_folded FROM contact_email
 WHERE contact_id=@contact AND archived_at IS NULL AND source=@card AND email_type IN (@other,@work)
 LIMIT 2`, pgx.NamedArgs{"contact": contact, "card": vcardSource, "other": channelKindOther, "work": emailTypeWork})
	if err != nil {
		return nil, err
	}
	hosts, err := pgx.CollectRows(rows, pgx.RowTo[*string])
	if err != nil || len(hosts) != 1 || hosts[0] == nil {
		return nil, err
	}
	host := *hosts[0]
	domain, ok := freemail.Hostname(host)
	if !ok || domain != host {
		return nil, nil
	}
	label := strings.ReplaceAll(freemail.RegistrableLabel(domain), "-", "")
	if label == "" || genericBrandWords[label] || !slices.Contains(compactNames(name), label) {
		return nil, nil
	}
	if err := lockCompanyNameWrites(ctx, tx); err != nil {
		return nil, err
	}
	if err := storekit.LockConsumerDomain(ctx, tx, domain); err != nil {
		return nil, err
	}
	own, err := owndomain.Read(ctx, tx, auth.TrustedOwnDomainsSQL)
	if err != nil || own.CoversDomain(domain) {
		return nil, err
	}
	facts, err := s.employerHostFactsTx(ctx, tx, domain)
	// A new contact may join a visible domain owner. A repair cannot move an existing employment.
	if err != nil || len(facts.Owners) > 1 || (existing != nil && len(facts.Owners) > 0) {
		return nil, err
	}
	return employerDomainsVisible(ctx, tx, facts)
}

// A removed domain records a choice. Never put it back during an upgrade.
const missingCardDomain = `o.source_system=@card AND o.archived_at IS NULL AND o.merged_into_id IS NULL
 AND o.visibility='workspace' AND NOT o.is_anchor
 AND NOT EXISTS (SELECT 1 FROM company_domain d WHERE d.company_id=o.id)`

// CountMissingCardDomains stops at the first candidate beyond the estimate.
func CountMissingCardDomains(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, maximum int64) (int64, error) {
	if err := auth.Require(ctx, companyEntity, principal.ActionRead); err != nil {
		return 0, err
	}
	var count int64
	err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 FROM company o WHERE `+missingCardDomain+` LIMIT @cap) candidates`, pgx.NamedArgs{"card": vcardSource, "cap": maximum + 1}).Scan(&count)
	return count, err
}

// RepairCardDomainsTx uses the same evidence and company writer as a live import or edit.
func (s *Store) RepairCardDomainsTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int) (EmployerRepairPage, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return EmployerRepairPage{}, err
	}
	rows, err := tx.Query(ctx, `SELECT o.id FROM company o WHERE o.id>@after AND `+missingCardDomain+` ORDER BY o.id LIMIT @page`, pgx.NamedArgs{"card": vcardSource, "after": after, "page": limit})
	if err != nil {
		return EmployerRepairPage{}, err
	}
	scanned, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return EmployerRepairPage{}, err
	}
	page := EmployerRepairPage{Scanned: scanned}
	for _, id := range scanned {
		changed, err := s.repairCardDomain(ctx, tx, ids.From[ids.CompanyKind](id))
		if err != nil {
			return EmployerRepairPage{}, err
		}
		if changed {
			page.Changed++
		}
	}
	return page, nil
}

func (s *Store) repairCardDomain(ctx context.Context, tx pgx.Tx, id ids.CompanyID) (bool, error) {
	if err := lockCompanyNameWrites(ctx, tx); err != nil {
		return false, err
	}
	var name string
	err := tx.QueryRow(ctx, `SELECT o.display_name FROM company o WHERE o.id=@company AND `+missingCardDomain+` FOR UPDATE`, pgx.NamedArgs{"company": id, "card": vcardSource}).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	matches, err := EmployerNameMatchesTx(ctx, tx, name)
	if err != nil || len(matches) != 1 || matches[0] != id {
		return false, err
	}
	rows, err := tx.Query(ctx, `SELECT c.id FROM relationship r JOIN contact c ON c.id=r.contact_id
 WHERE r.company_id=@company AND r.kind='employment' AND r.archived_at IS NULL AND r.ended_at IS NULL
 AND r.source=@card AND c.source_system=@card AND c.archived_at IS NULL AND c.merged_into_id IS NULL
 AND c.visibility='workspace' LIMIT 2`, pgx.NamedArgs{"company": id, "card": vcardSource})
	if err != nil {
		return false, err
	}
	contacts, err := pgx.CollectRows(rows, pgx.RowTo[ids.ContactID])
	if err != nil || len(contacts) != 1 {
		return false, err
	}
	domains, err := s.cardEmployerDomains(ctx, tx, contacts[0], name, &id)
	if err != nil || len(domains) == 0 {
		return false, err
	}
	_, err = s.UpdateCompanyTx(ctx, tx, id, UpdateCompanyInput{Domains: &domains}, CustomColumns{})
	return err == nil, err
}
