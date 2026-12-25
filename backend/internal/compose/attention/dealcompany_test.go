// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"slices"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAReviewedOfferOnADealNamesTheDealsCompany(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 9, 6, 9, 0, 0, 0, time.UTC)
	sent, deal, company := ids.NewV7(), ids.NewV7(), ids.NewV7()
	svc := (&Service{awaiting: &countingAwaiting{rows: []AwaitedReply{
		{ActivityID: sent, DealID: deal, SentAt: at, EmailSummary: &commonapi.EmailSummary{}},
	}}}).WithRowBatch(func(_ context.Context, want RowRequest) (RowFacts, error) {
		if !slices.Equal(want.Deals, []ids.UUID{deal}) {
			t.Errorf("asked for the deals %v, want %v", want.Deals, deal)
		}
		return RowFacts{DealCompanies: map[ids.UUID]CompanyName{deal: {ID: company, Name: "Acme GmbH"}}}, nil
	})
	day := briefapi.Worklist{}
	review := briefapi.HomeReview{Decisions: []briefapi.HomeDecision{{Obligation: "sent:" + sent.String(), Action: briefapi.HomeDecisionActionAct}}}
	svc.addReviewedOffers(t.Context(), &day, &review, at, time.UTC)
	if len(day.Queue) != 1 || day.Queue[0].DealCompany == nil || day.Queue[0].DealCompany.Name != "Acme GmbH" {
		t.Fatalf("the added rows are %+v, want one that names Acme GmbH", day.Queue)
	}
}

func TestDealRowsNameTheDealsCompanyInOneRead(t *testing.T) {
	deal, hidden, company := ids.NewV7(), ids.NewV7(), ids.NewV7()
	about := func(kind string, id ids.UUID) briefapi.WorklistItem {
		return briefapi.WorklistItem{
			Id: ids.NewV7().String(), Source: "task",
			Subject: &commonapi.AttentionSubject{Type: commonapi.AttentionSubjectType(kind), Id: openapi_types.UUID(id)},
		}
	}
	rows := []briefapi.WorklistItem{
		about(subjectDeal, deal),
		about(subjectDeal, deal),
		about(subjectDeal, hidden),
		about(subjectCompany, company),
		{Id: "no-record", Source: "task"},
	}
	var asked [][]ids.UUID
	svc := (&Service{}).WithRowBatch(func(_ context.Context, want RowRequest) (RowFacts, error) {
		asked = append(asked, want.Deals)
		return RowFacts{DealCompanies: map[ids.UUID]CompanyName{deal: {ID: company, Name: "Acme GmbH"}}}, nil
	})

	if err := svc.nameRows(context.Background(), rows, nil); err != nil {
		t.Fatalf("naming the deals' companies: %v", err)
	}

	if want := [][]ids.UUID{{deal, hidden}}; !slices.EqualFunc(asked, want, slices.Equal) {
		t.Fatalf("the reader was asked %v, wanted one call naming %v", asked, want)
	}
	for _, row := range rows[:2] {
		if got := row.DealCompany; got == nil || ids.UUID(got.Id) != company || got.Name != "Acme GmbH" {
			t.Errorf("the deal's row names %+v, wanted Acme GmbH", got)
		}
	}
	for _, row := range rows[2:] {
		if row.DealCompany != nil {
			t.Errorf("row %q names %+v, wanted no company", row.Id, row.DealCompany)
		}
	}
}
