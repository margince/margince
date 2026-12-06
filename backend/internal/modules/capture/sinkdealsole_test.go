// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// soleDealCompany is one company with one open deal, a stakeholder on it and
// a project that may be in delivery.
type soleDealCompany struct {
	OpenDeals
	deal        ids.UUID
	stakeholder ids.UUID
	delivering  bool
}

func (c soleDealCompany) OpenDealsOfCompany(context.Context, pgx.Tx, ids.UUID) ([]ids.UUID, error) {
	return []ids.UUID{c.deal}, nil
}

func (c soleDealCompany) OpenDealsWithStakeholders(_ context.Context, _ pgx.Tx, _ ids.UUID, contacts []ids.UUID) ([]ids.UUID, error) {
	if slices.Contains(contacts, c.stakeholder) {
		return []ids.UUID{c.deal}, nil
	}
	return nil, nil
}

func (c soleDealCompany) CompanyHasDeliveringProject(context.Context, pgx.Tx, ids.UUID) (bool, error) {
	return c.delivering, nil
}

func TestACompanysOneOpenDealTakesMailBesideADeliveringProjectOnlyThroughItsStakeholder(t *testing.T) {
	company, deal, stakeholder, projectContact := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	linked := DealVerdict{Outcome: DealLinked, Deal: deal, Basis: DealBasisSoleOpenDeal}
	staked := DealVerdict{Outcome: DealLinked, Deal: deal, Basis: DealBasisStakeholder}
	asked := DealVerdict{Outcome: DealAmbiguous, Question: WhichDeal{CompanyID: company}, Basis: DealBasisDeliveringCompany}
	cases := []struct {
		name       string
		delivering bool
		meeting    bool
		contacts   []ids.UUID
		want       DealVerdict
	}{
		{"mail from a project contact asks", true, false, []ids.UUID{projectContact}, asked},
		{"mail with no contact asks", true, false, nil, asked},
		{"mail from the deal's stakeholder files on it", true, false, []ids.UUID{projectContact, stakeholder}, staked},
		{"a meeting is never asked about", true, true, []ids.UUID{projectContact}, linked},
		{"without delivery the one deal takes the mail", false, false, []ids.UUID{projectContact}, linked},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			candidates := soleDealCompany{deal: deal, stakeholder: stakeholder, delivering: tc.delivering}
			facts := dealFacts{meeting: tc.meeting, companies: []ids.UUID{company}, contacts: tc.contacts}
			got, err := decideByCompany(context.Background(), nil, facts, candidates)
			if err != nil {
				t.Fatal(err)
			}
			if got.Outcome != tc.want.Outcome || got.Deal != tc.want.Deal || got.Basis != tc.want.Basis || got.Question.CompanyID != tc.want.Question.CompanyID {
				t.Fatalf("verdict %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestADeliveringCompanysQuestionSkipsTheTopicCheck(t *testing.T) {
	if DealBasisDeliveringCompany.NeedsTopicCheck() {
		t.Fatal("the topic check would weigh only the one open deal and file the project's mail on it")
	}
}
