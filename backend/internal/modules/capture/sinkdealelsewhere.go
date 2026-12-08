// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The rungs that reach a deal through a contact's seat at another company.

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// decideByStakeholderElsewhere ties the mail to an open deal at another company
// through a seat, as for a consultant on a client's deal. A seat of a proven
// participant files the mail. A seat of a contact only named in a header asks a
// colleague instead, because a sender could name anyone there.
func decideByStakeholderElsewhere(ctx context.Context, tx pgx.Tx, facts dealFacts, candidates DealCandidates) (DealVerdict, error) {
	if len(facts.provenContacts) > 0 {
		staked, err := candidates.OpenDealsOfStakeholders(ctx, tx, facts.provenContacts, 2)
		if err != nil || len(staked) > 0 {
			return withBasis(oneDeal(staked, WhichDeal{StakeholderIDs: facts.provenContacts}), DealBasisStakeholder, DealBasisNamedStakeholder), err
		}
	}
	named, err := candidates.OpenDealsOfStakeholders(ctx, tx, facts.contacts, 1)
	if err != nil || len(named) == 0 {
		return DealVerdict{Outcome: DealNone}, err
	}
	return DealVerdict{Outcome: DealAmbiguous, Question: WhichDeal{StakeholderIDs: facts.contacts}, Basis: DealBasisNamedStakeholder}, nil
}

// joinStakeholdersElsewhere weighs a company suggestion together with the open
// deals at other companies on which a proven participant holds a seat. A
// partner whose employer has a deal of its own is the case. Either side can be
// what the mail is about, so the deals are asked about as one set. A contact
// only named in a header adds nothing: a sender could name anyone there.
// Explicit evidence, a thread or a conflict, stands as it is.
func joinStakeholdersElsewhere(ctx context.Context, tx pgx.Tx, facts dealFacts, candidates DealCandidates, verdict DealVerdict) (DealVerdict, error) {
	if !verdict.Basis.weighsStakeholdersElsewhere() || len(facts.provenContacts) == 0 || len(facts.companies) != 1 {
		return verdict, nil
	}
	company := facts.companies[0]
	elsewhere, err := stakedElsewhere(ctx, tx, candidates, facts.provenContacts, company)
	if err != nil || len(elsewhere) == 0 {
		return verdict, err
	}
	own := []ids.UUID{verdict.Deal}
	if verdict.Outcome != DealLinked {
		if own, err = candidates.OpenDealsOfCompanyUpTo(ctx, tx, company, DealQuestionCandidates); err != nil {
			return DealVerdict{}, err
		}
	}
	basis := DealBasisAmbiguous
	if verdict.Basis == DealBasisDeliveringCompany {
		basis = DealBasisDeliveringCompany
	}
	question := WhichDeal{CompanyID: company, StakeholderIDs: facts.provenContacts, Deals: unionOfDeals(own, elsewhere)}
	return DealVerdict{Outcome: DealAmbiguous, Question: question, Basis: basis}, nil
}

// stakedElsewhere is the open deals, not of company, on which one of contacts
// holds a seat.
func stakedElsewhere(ctx context.Context, tx pgx.Tx, candidates DealCandidates, contacts []ids.UUID, company ids.UUID) ([]ids.UUID, error) {
	staked, err := candidates.OpenDealsOfStakeholders(ctx, tx, contacts, DealQuestionCandidates)
	if err != nil {
		return nil, err
	}
	var elsewhere []ids.UUID
	for _, deal := range staked {
		own, err := candidates.IsOpenDealOfCompanies(ctx, tx, deal, []ids.UUID{company})
		if err != nil {
			return nil, err
		}
		if !own {
			elsewhere = append(elsewhere, deal)
		}
	}
	return elsewhere, nil
}

// unionOfDeals is both sets once each, in id order, bounded as every
// question's set is. A deal that qualifies on both sides counts once.
func unionOfDeals(a, b []ids.UUID) []ids.UUID {
	all := slices.Concat(a, b)
	slices.SortFunc(all, func(x, y ids.UUID) int { return strings.Compare(x.String(), y.String()) })
	all = slices.Compact(all)
	return all[:min(len(all), DealQuestionCandidates)]
}
