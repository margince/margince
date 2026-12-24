// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Bringing an archived contact or company back: the statements storekit's
// un-archive runs for each, and the entry points that ask for it. What an
// archive records and why an un-archive refuses are in storekit/unarchive.go.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// restoreRelationship brings a link back only while every record it links is
// live: a live link to an archived record would answer the lists that record
// left.
const restoreRelationship = `UPDATE relationship r SET archived_at = NULL
	WHERE r.id = $1 AND r.archived_at = $2
	  AND NOT EXISTS (SELECT 1 FROM contact c WHERE c.id IN (r.contact_id, r.counterparty_contact_id) AND c.archived_at IS NOT NULL)
	  AND NOT EXISTS (SELECT 1 FROM company c WHERE c.id IN (r.company_id, r.counterparty_company_id) AND c.archived_at IS NOT NULL)
	  AND NOT EXISTS (SELECT 1 FROM deal d WHERE d.id = r.deal_id AND d.archived_at IS NOT NULL)
	  AND NOT EXISTS (SELECT 1 FROM project p WHERE p.id = r.project_id AND p.archived_at IS NOT NULL)`

// The tables a company archive retires that no other file here names, and the
// field an un-archive names when another record holds that value now.
const (
	tableCompanyDomain = "company_domain"
	tablePartner       = "partner"
	takenEmail         = "email"
	takenDomain        = "domain"
)

var contactUnarchive = storekit.UnarchiveShape{
	Table: contactEntity,
	Lock:  `SELECT full_name, archived_at, merged_into_id IS NOT NULL, version FROM contact WHERE id = $1 FOR UPDATE`,
	Taken: `SELECT e.email FROM contact_email e
		WHERE e.id = ANY($1) AND e.archived_at = $2
		  AND EXISTS (SELECT 1 FROM contact_email live WHERE live.email = e.email AND live.archived_at IS NULL)
		LIMIT 1`,
	TakenFrom: tableContactEmail, TakenField: takenEmail,
	Children: []storekit.ChildRestore{
		{Table: tableContactEmail, Statement: `UPDATE contact_email e SET archived_at = NULL,
			is_primary = e.is_primary AND NOT EXISTS (SELECT 1 FROM contact_email o
			  WHERE o.contact_id = e.contact_id AND o.id <> e.id AND o.is_primary
			    AND (o.archived_at IS NULL OR (o.archived_at = $2 AND (o.position, o.created_at, o.email) < (e.position, e.created_at, e.email))))
			WHERE e.id = $1 AND e.archived_at = $2`},
		{Table: tableContactPhone, Statement: `UPDATE contact_phone p SET archived_at = NULL,
			is_primary = p.is_primary AND NOT EXISTS (SELECT 1 FROM contact_phone o
			  WHERE o.contact_id = p.contact_id AND o.id <> p.id AND o.is_primary
			    AND (o.archived_at IS NULL OR (o.archived_at = $2 AND (o.position, o.created_at, o.id) < (p.position, p.created_at, p.id))))
			WHERE p.id = $1 AND p.archived_at = $2 AND ` + supportedSignaturePhone},
		{Table: "contact_channel_identity", Statement: `UPDATE contact_channel_identity SET archived_at = NULL WHERE id = $1 AND archived_at = $2`},
		{Table: tableRelationship, Statement: restoreRelationship},
	},
	Restored: crmcontracts.PublicEventContactRestored{},
}

var companyUnarchive = storekit.UnarchiveShape{
	Table: companyEntity,
	Lock:  `SELECT display_name, archived_at, merged_into_id IS NOT NULL, version FROM company WHERE id = $1 FOR UPDATE`,
	Taken: `SELECT d.domain FROM company_domain d
		WHERE d.id = ANY($1) AND d.archived_at = $2
		  AND EXISTS (SELECT 1 FROM company_domain live WHERE live.domain = d.domain AND live.archived_at IS NULL)
		LIMIT 1`,
	TakenFrom: tableCompanyDomain, TakenField: takenDomain,
	// Types before the partner row: the partner invariant reads live types.
	Children: []storekit.ChildRestore{
		{Table: tableCompanyDomain, Statement: `UPDATE company_domain SET archived_at = NULL WHERE id = $1 AND archived_at = $2`},
		{Table: "company_relationship_type", Statement: `UPDATE company_relationship_type SET archived_at = NULL WHERE id = $1 AND archived_at = $2`},
		{Table: tablePartner, Statement: `UPDATE partner SET archived_at = NULL WHERE id = $1 AND archived_at = $2`},
		{Table: tableRelationship, Statement: restoreRelationship},
	},
	Restored: crmcontracts.PublicEventCompanyRestored{},
}

// RestoreContactTx brings an archived contact back on the caller's
// transaction, conditioned on ifVersion, and files the employer twins the
// restore can create. with.Erased is required (storekit.RestoreWith says why).
func (s *Store) RestoreContactTx(
	ctx context.Context, tx pgx.Tx, id ids.ContactID, ifVersion *int64, with storekit.RestoreWith,
) (storekit.RestoreReport, error) {
	report, err := s.RestoreContactLeavingTwinsTx(ctx, tx, id, ifVersion, with)
	if err != nil {
		return report, err
	}
	return report, s.FileRestoredEmployerTwinsTx(ctx, tx, []ids.ContactID{id})
}

// RestoreContactLeavingTwinsTx is RestoreContactTx for a caller that restores
// several contacts in one transaction. It files their twins afterwards with
// FileRestoredEmployerTwinsTx, once every contact row it changes is locked.
//
//gate:parent-version-door
func (s *Store) RestoreContactLeavingTwinsTx(
	ctx context.Context, tx pgx.Tx, id ids.ContactID, ifVersion *int64, with storekit.RestoreWith,
) (storekit.RestoreReport, error) {
	if err := auth.RequireArchiveGrant(ctx, auth.ContactArchive); err != nil {
		return storekit.RestoreReport{}, err
	}
	if _, err := storekit.LockRow(ctx, tx, contactEntity, id.UUID, storekit.IncludeArchived); err != nil {
		return storekit.RestoreReport{}, err
	}
	if err := ensureRestorable(ctx, tx, auth.ContactArchive, contactEntity, id.UUID); err != nil {
		return storekit.RestoreReport{}, err
	}
	if err := refuseRestoreOverLead(ctx, tx, id); err != nil {
		return storekit.RestoreReport{}, err
	}
	return storekit.Unarchive(ctx, tx, contactUnarchive, id.UUID, ifVersion, with)
}

// FileRestoredEmployerTwinsTx files the same-employer twins of contacts a
// restore brought back. A restore returns the contact's employment edges, so
// it can hand the contact an employer it shares with a live one. The create's
// duplicate check ran before the archive, and it cannot have seen this.
//
// Every contact's lanes are taken first, sorted across all of them. A writer
// restoring many contacts then holds no lane while it waits on a contact row.
func (s *Store) FileRestoredEmployerTwinsTx(ctx context.Context, tx pgx.Tx, restored []ids.ContactID) error {
	// The restore's own right: only a caller that brought these contacts back
	// files what the restore created.
	if err := auth.RequireArchiveGrant(ctx, auth.ContactArchive); err != nil {
		return err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return err
	}
	subjects := make([]contactSubject, 0, len(restored))
	for _, id := range restored {
		subject, found, err := readContactSubject(ctx, tx, id)
		if err != nil {
			return err
		}
		if found {
			subjects = append(subjects, subject)
		}
	}
	if err := lockLanesForContacts(ctx, tx, subjects); err != nil {
		return err
	}
	for _, id := range restored {
		if err := fileEmployerTwins(ctx, tx, id, by, s.consumerMailMatcher); err != nil {
			return err
		}
	}
	return nil
}

// refuseRestoreOverLead refuses bringing a contact back while a live lead holds
// an address the archive retired with it, or its LinkedIn profile. The contact
// row is locked first, then the identity locks. The refusal is the un-archive's
// own, so the history and bulk undo name it as they name a taken address.
func refuseRestoreOverLead(ctx context.Context, tx pgx.Tx, id ids.ContactID) error {
	if _, err := storekit.LockRow(ctx, tx, contactEntity, id.UUID, storekit.IncludeArchived); err != nil {
		return err
	}
	var keys storekit.IdentityKeys
	if err := tx.QueryRow(ctx, `
		SELECT coalesce(array_agg(e.email) FILTER (WHERE e.email IS NOT NULL), '{}'),
		       coalesce((SELECT array_agg(s.handle) FROM contact_social s
		                  WHERE s.contact_id = c.id AND s.platform = $2), '{}')
		  FROM contact c
		  LEFT JOIN contact_email e ON e.contact_id = c.id AND e.archived_at = c.archived_at
		 WHERE c.id = $1
		 GROUP BY c.id`, id, SocialLinkedIn).Scan(&keys.Emails, &keys.LinkedInURLs); err != nil {
		return fmt.Errorf("read the keys a restore gives back: %w", err)
	}
	holders, err := storekit.LockIdentityHolders(ctx, tx, keys)
	if err != nil {
		return err
	}
	if len(holders.Leads) > 0 {
		return &storekit.RestoreRefusal{Reason: storekit.RestoreValueTaken, Detail: CodeLeadHoldsEmail}
	}
	return nil
}

// RestoreCompanyTx is RestoreContactTx for a company.
//
//gate:parent-version-door
func (s *Store) RestoreCompanyTx(
	ctx context.Context, tx pgx.Tx, id ids.CompanyID, ifVersion *int64, with storekit.RestoreWith,
) (storekit.RestoreReport, error) {
	if err := auth.RequireArchiveGrant(ctx, auth.CompanyArchive); err != nil {
		return storekit.RestoreReport{}, err
	}
	if _, err := storekit.LockRow(ctx, tx, companyEntity, id.UUID, storekit.IncludeArchived); err != nil {
		return storekit.RestoreReport{}, err
	}
	if err := ensureRestorable(ctx, tx, auth.CompanyArchive, companyEntity, id.UUID); err != nil {
		return storekit.RestoreReport{}, err
	}
	report, err := storekit.Unarchive(ctx, tx, companyUnarchive, id.UUID, ifVersion, with)
	if err != nil {
		return report, err
	}
	// The restore puts the company's domains back, the own company's among them.
	return report, storekit.OwnCompanyDomainsChanged(ctx, tx, id.UUID)
}

// ensureRestorable asks what the archive asks of the row: write authority and
// auth.EnsureRestorable. The caller asks the rule's grant and takes the row
// lock first, so both are judged under it. Not the live twin: the row is
// archived by definition, and a restore is the write meant to reach it.
func ensureRestorable(ctx context.Context, tx pgx.Tx, rule auth.ArchiveRule, table string, id ids.UUID) error {
	if err := auth.EnsureWritable(ctx, tx, table, id); err != nil {
		return err
	}
	return auth.EnsureRestorable(ctx, tx, rule, id)
}
