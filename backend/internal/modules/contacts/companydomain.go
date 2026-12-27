// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// setCompanyDomain records the company's own website as its primary domain —
// the same handle the cold-start read-back resolves companies by, so a
// company saved by hand is findable exactly like one read from a site.
//
// A company has at most ONE primary domain (uq_company_domain_primary), so a
// later save naming a new site must demote the old one first: inserting a
// second primary would collide, and a swallowed collision would mean the human
// edited their website, got a 200, and kept the old one.
func (s *Store) setCompanyDomain(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, website, by string) error {
	host, err := companyHost(website)
	if err != nil {
		return err
	}
	if err := s.refuseConsumerCompanyDomains(ctx, tx, companyID, []CompanyDomainInput{{Domain: host}}); err != nil {
		return err
	}
	// Changing the company's domain is an admin act, even though editing the
	// rest of the company profile is not.
	//
	// This domain decides whether mail is STORED: correspondence among contacts
	// on it produces zero rows (ADR-0082/A127), and a connector never offers a
	// skipped message again. Leaving it on `company.update` — which a rep
	// holds — would let any rep name a customer's domain here and permanently
	// stop the workspace keeping that customer's mail. The own-domain settings
	// surface gates the same decision on `capture_settings`; this is the other
	// writer of that set, and it takes the same grant.
	//
	// Only a CHANGE is gated: re-saving the company with its existing domain is
	// an ordinary profile edit and stays open to whoever may edit the profile.
	changing, err := companyDomainWouldChange(ctx, tx, companyID, host)
	if err != nil {
		return err
	}
	if changing {
		if err := requireOwnDomainAuthority(ctx, tx, companyID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE company_domain SET is_primary = false
		  WHERE company_id = $1
		    AND is_primary AND archived_at IS NULL AND domain <> lower($2)`,
		companyID, host); err != nil {
		return fmt.Errorf("demote previous company domain: %w", err)
	}

	// A live domain is unique across the INSTALLATION — uq is on (domain) where
	// archived_at IS NULL, with no tenant term — so re-saving the same site
	// re-primaries the row we already have, and a domain some CUSTOMER company
	// already owns is a conflict: claiming it here would silently move a record
	// off its company. Anything that narrows this back to a subset of the
	// installation has to change the index, not just this statement.
	// Through the shared probe, which is what makes this door answer a taken
	// domain exactly as the domains endpoint does: a typed 409 NAMING the
	// company already holding it, when the caller may see that company. The
	// disclosure rule lives there, once.
	if err := claimedDomainOwner(ctx, tx, companyID, host); err != nil {
		return err
	}

	var owner ids.CompanyID
	err = tx.QueryRow(ctx,
		`INSERT INTO company_domain (company_id, domain, is_primary, source, captured_by, domain_folded)
		 VALUES ($1, lower($2), true, 'manual', $3, $4)
		 ON CONFLICT (domain) WHERE archived_at IS NULL
		 DO UPDATE SET is_primary = true
		 WHERE company_domain.company_id = EXCLUDED.company_id
		 RETURNING company_id`,
		companyID, host, by, owndomain.StoredOwn(host)).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		// The probe above said the domain was free, so reaching here means a
		// concurrent claim landed between the two statements. The unique index
		// is the structural guarantee; the owner is not in hand, so the typed
		// error carries no id — the SHAPE stays the same under a race, which is
		// what stops a client having to handle two answers to one question.
		return &DuplicateDomainError{Domain: host}
	}
	if err != nil {
		return fmt.Errorf("set company domain: %w", err)
	}
	if err := storekit.OwnCompanyDomainsChanged(ctx, tx, companyID.UUID); err != nil {
		return err
	}
	return touchChildSetParent(ctx, tx, entityCompany, companyID.UUID)
}

// requireOwnDomainAuthority admits a change to the own company's domains only
// with capture_settings:update, because they decide which mail is stored. It
// asks nothing of any other company.
func requireOwnDomainAuthority(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID) error {
	var own bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM company WHERE id = $1 AND is_anchor)`, companyID).Scan(&own); err != nil {
		return fmt.Errorf("contacts: reading whether company %s is the installation's own: %w", companyID, err)
	}
	if !own {
		return nil
	}
	return auth.Require(ctx, "capture_settings", principal.ActionUpdate)
}

// companyHost reduces a website to the bare domain the company_domain
// index keys on, accepting what a human actually types: "acme.com" as readily
// as "https://www.acme.com/about". The transport rejects an unparseable
// website before it gets here; this guard keeps a malformed one out of the
// domain index rather than storing it.
//
// It is the ONE reducer, and that is what the trailing dot is doing here. The
// FQDN root form — `acme.example.`, and `https://acme.example./about`, where the
// dot is inside the URL and trimming the string never reaches it — is the same
// name to DNS and a different string to an index. Left in on the write side, one
// company reachable by two spellings becomes two companies, which is the
// duplicate this module exists to prevent; left in on one side only, a read and
// a write disagree about what they are looking at. The root dot is not part of
// the key.
func companyHost(website string) (string, error) {
	if !strings.Contains(website, "://") {
		website = "https://" + website
	}
	parsed, err := url.Parse(website)
	if err != nil || parsed.Hostname() == "" {
		return "", fmt.Errorf("contacts: company website %q has no host", website)
	}
	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	host = strings.TrimPrefix(host, "www.")
	if host == "" {
		return "", fmt.Errorf("contacts: company website %q has no host", website)
	}
	domain, err := owndomain.ParseDomain(host)
	if err != nil {
		return "", fmt.Errorf("contacts: company website %q has no valid host: %w", website, err)
	}
	return domain.String(), nil
}

// companyDomainWouldChange reports whether host differs from the anchor's
// current primary domain — the only case that alters what counts as internal.
//
// FOR UPDATE, because this read DECIDES a permission and the write it decides
// for happens later in the same transaction. Unlocked, at READ COMMITTED, a
// concurrent change to the primary domain lands in between: a caller
// re-submitting what WAS the domain reads "unchanged", skips the
// capture_settings grant, and then writes a value that is now a change. That
// is a rep silently reverting the installation's own domain — and the domain
// decides which mail is stored at all. The lock makes the decision and the
// write one unit; a competing writer waits and this one re-reads its result.
func companyDomainWouldChange(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, host string) (bool, error) {
	var current string
	err := tx.QueryRow(ctx,
		`SELECT domain FROM company_domain
		  WHERE company_id = $1
		    AND is_primary AND archived_at IS NULL
		    FOR UPDATE`,
		companyID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		// No domain yet: the first one is a change from nothing.
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("read the company's current domain: %w", err)
	}
	return !strings.EqualFold(current, host), nil
}

func domainSummaries(domains []CompanyDomainInput) []map[string]any {
	out := make([]map[string]any, 0, len(domains))
	for _, d := range domains {
		out = append(out, map[string]any{"domain": d.Domain, "is_primary": d.IsPrimary})
	}
	return out
}
