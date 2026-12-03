// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package financematch answers the finance mirror's match suggestions with the
// company dedupe engine. One engine answers both questions. So a customer is
// suggested onto the company that a new record of its name and domain would be
// filed as a duplicate of.
package financematch

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/finance"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Matcher answers finance.CompanyMatcher over contacts.DedupeCompany.
type Matcher struct{}

var _ finance.CompanyMatcher = Matcher{}

// matchedOnDomain is the stored-side axis contacts names a domain rival by.
const matchedOnDomain = "domain"

// MatchCompanies drops a free-mail domain first, as the dedupe engine asks of
// every caller. The free-mail list is read inside the asking transaction,
// because an administrator may change it while the server runs.
func (Matcher) MatchCompanies(
	ctx context.Context, tx pgx.Tx, name, domain string,
) ([]finance.CompanyCandidate, error) {
	var domains []string
	if domain != "" {
		consumer, err := capture.MatcherTx(ctx, tx)
		if err != nil {
			return nil, err
		}
		if !consumer.IsConsumer(domain) {
			domains = []string{domain}
		}
	}
	match, err := contacts.DedupeCompany(ctx, tx, contacts.CompanyCandidate{DisplayName: name, Domains: domains})
	if err != nil {
		return nil, err
	}
	var out []finance.CompanyCandidate
	add := func(candidate finance.CompanyCandidate) {
		if !slices.ContainsFunc(out, func(held finance.CompanyCandidate) bool { return held.CompanyID == candidate.CompanyID }) {
			out = append(out, candidate)
		}
	}
	if match.Decision == contacts.DecisionExactCollision {
		add(finance.CompanyCandidate{CompanyID: match.CompanyID, Reason: crmcontracts.FinanceCustomerMatchReasonDomain})
		if match.DomainSplit != nil {
			add(finance.CompanyCandidate{CompanyID: match.DomainSplit.Rival, Reason: crmcontracts.FinanceCustomerMatchReasonDomain})
		}
	}
	for _, rival := range match.Ranked {
		reason := crmcontracts.FinanceCustomerMatchReasonName
		// A name that spells a domain finds its holder on the domain axis. Only
		// a rival found by the customer's own domain carries a domain reason.
		if rival.MatchedField == matchedOnDomain && rival.CandidateValue != name {
			reason = crmcontracts.FinanceCustomerMatchReasonDomain
		}
		add(finance.CompanyCandidate{CompanyID: rival.CompanyID, Reason: reason})
	}
	return out, nil
}

// MatchKeys is contacts.CompanyMatchKeys: the keys come from the ladder that
// MatchCompanies asks, so the two cannot drift apart.
func (Matcher) MatchKeys(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID) ([]string, error) {
	return contacts.CompanyMatchKeys(ctx, tx, companyID)
}
