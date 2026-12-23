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
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/employment"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const cardSourceArg = "card"

// Older imports may predate the folded domain column. Read the addresses themselves.
func cardEmployerAddress(ctx context.Context, tx pgx.Tx, contact ids.ContactID, name string) (string, string, error) {
	rows, err := tx.Query(ctx, `SELECT email FROM contact_email
 WHERE contact_id=@contact AND archived_at IS NULL AND source=@card AND email_type IN (@otherKind,@workKind)
 LIMIT @addressLimit`, pgx.NamedArgs{contactEntity: contact, cardSourceArg: vcardSource, "otherKind": channelKindOther, "workKind": emailTypeWork, "addressLimit": maxContactEmails + 1})
	if err != nil {
		return "", "", err
	}
	emails, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(emails) == 0 || len(emails) > maxContactEmails {
		return "", "", err
	}
	host := owndomain.OfAddress(emails[0])
	for _, email := range emails[1:] {
		if owndomain.OfAddress(email) != host {
			return "", "", nil
		}
	}
	domain, ok := freemail.Hostname(host)
	if !ok || domain != host {
		return "", "", nil
	}
	label := strings.ReplaceAll(freemail.RegistrableLabel(domain), "-", "")
	if label == "" || genericBrandWords[label] || !slices.Contains(compactNames(name), label) {
		return "", "", nil
	}
	return emails[0], domain, nil
}

// An unclassified address can identify the named employer without becoming a work address.
func (s *Store) cardEmployerDomains(ctx context.Context, tx pgx.Tx, contact ids.ContactID, name string, existing *ids.CompanyID) ([]CompanyDomainInput, error) {
	email, domain, err := cardEmployerAddress(ctx, tx, contact, name)
	if err != nil || email == "" {
		return nil, err
	}
	if err := lockCompanyNameWrites(ctx, tx); err != nil {
		return nil, err
	}
	if err := storekit.LockConsumerDomain(ctx, tx, domain); err != nil {
		return nil, err
	}
	if err := lockDomainAdmissionTx(ctx, tx, domain); err != nil {
		return nil, err
	}
	own, err := owndomain.Read(ctx, tx, auth.TrustedOwnDomainsSQL)
	if err != nil || own.CoversDomain(domain) {
		return nil, err
	}
	facts, err := s.employerDomainFactsTx(ctx, tx, email)
	if err != nil || len(facts.Owners) > 1 {
		return nil, err
	}
	if len(facts.Owners) == 1 {
		// A weak domain hint must not displace a named employer or transfer a claim.
		if existing != nil {
			return nil, nil
		}
		named, err := exactEmployerName(ctx, tx, name)
		if err != nil || (named != nil && named.UUID != facts.Owners[0].CompanyID) {
			return nil, err
		}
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
}, maximum int64,
) (int64, error) {
	if err := auth.Require(ctx, companyEntity, principal.ActionRead); err != nil {
		return 0, err
	}
	var count int64
	err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 FROM company o WHERE `+missingCardDomain+` LIMIT @estimateLimit) candidates`, pgx.NamedArgs{cardSourceArg: vcardSource, "estimateLimit": maximum + 1}).Scan(&count)
	return count, err
}

// RepairCardDomainsTx uses the same evidence and company writer as a live import or edit.
func (s *Store) RepairCardDomainsTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int) (EmployerRepairPage, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return EmployerRepairPage{}, err
	}
	if err := auth.Require(ctx, companyEntity, principal.ActionRead); err != nil {
		return EmployerRepairPage{}, err
	}
	rows, err := tx.Query(ctx, `SELECT o.id FROM company o WHERE o.id>@after AND `+missingCardDomain+` ORDER BY o.id LIMIT @cardPageSize`, pgx.NamedArgs{cardSourceArg: vcardSource, afterCursorArg: after, "cardPageSize": limit})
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
	// A domain insert can commit while the row lock waits. Check its absence in a fresh snapshot.
	if _, err := storekit.LockRow(ctx, tx, companyEntity, id.UUID, storekit.LiveOnly); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	var name string
	err := tx.QueryRow(ctx, `SELECT o.display_name FROM company o WHERE o.id=@company AND `+missingCardDomain, pgx.NamedArgs{companyEntity: id, cardSourceArg: vcardSource}).Scan(&name)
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
 WHERE r.company_id=@company AND  `+employment.LiveCurrentPrimarySQL("r")+`
 AND r.source=@card AND c.source_system=@card AND c.archived_at IS NULL AND c.merged_into_id IS NULL
 AND c.visibility='workspace' LIMIT 2`, pgx.NamedArgs{companyEntity: id, cardSourceArg: vcardSource})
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
	_, err = s.UpdateCompanyTx(ctx, tx, id, UpdateCompanyInput{Domains: &domains, domainSource: vcardSource}, CustomColumns{})
	return err == nil, err
}
