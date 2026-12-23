// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"errors"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// reviewSaying answers the personal review and none of Home's deal rows.
type reviewSaying struct {
	HomeDealSource
	review crmcontracts.HomeReview
	err    error
}

func (r reviewSaying) PersonalReview(context.Context) (crmcontracts.HomeReview, error) {
	return r.review, r.err
}

func reviewOf(coverage crmcontracts.HomeReviewCoverage, action crmcontracts.HomeDecisionAction, deal ids.UUID) crmcontracts.HomeReview {
	return crmcontracts.HomeReview{
		Coverage:  coverage,
		Decisions: []crmcontracts.HomeDecision{{Obligation: "deal:" + deal.String(), Action: action}},
	}
}

func ownedDealsDay(owner ids.UUID, deals ...ids.UUID) crmcontracts.Attention {
	rows := make([]crmcontracts.AttentionItem, 0, len(deals))
	for _, deal := range deals {
		rows = append(rows, dealItemOwned(deal, owner))
	}
	return crmcontracts.Attention{AsOf: rankInstant, AtRisk: &rows}
}

func TestAWorklistSaysOnItsFirstPageThatTheReviewTookPartInItsOrder(t *testing.T) {
	t.Parallel()
	ctx := readerAt(principal.RowScopeAll)
	deals := []ids.UUID{ids.NewV7(), ids.NewV7(), ids.NewV7()}
	day := ownedDealsDay(readerOf(ctx), deals...)
	svc := &Service{homeDeals: reviewSaying{review: reviewOf(
		crmcontracts.HomeReviewCoverageComplete, crmcontracts.HomeDecisionActionAct, deals[2])}}

	first := svc.worklistFrom(ctx, day, scopeMine, "", 2, waitingRead{}, worklistCursor{}, nil)

	if first.OrderedByReview == nil || !*first.OrderedByReview {
		t.Fatalf("ordered_by_review = %v over a queue the review ranked", first.OrderedByReview)
	}
	if lead := first.Queue[0].Subject; lead == nil || ids.UUID(lead.Id) != deals[2] {
		t.Fatalf("the reviewed deal does not lead: %+v", lead)
	}
	if first.NextCursor == nil {
		t.Fatal("three rows paged two at a time minted no cursor")
	}
	cursor, err := decodeCursor(*first.NextCursor, scopeMine, "", ids.Nil)
	if err != nil {
		t.Fatal(err)
	}
	later := svc.worklistFrom(ctx, day, scopeMine, "", 2, waitingRead{}, cursor, nil)
	if later.OrderedByReview != nil {
		t.Errorf("a later page answers ordered_by_review = %v; only the first carries it", *later.OrderedByReview)
	}
}

func TestAWorklistClaimsNoReviewThatRankedNoneOfItsRows(t *testing.T) {
	t.Parallel()
	ctx := readerAt(principal.RowScopeAll)
	deal, colleague := ids.NewV7(), ids.NewV7()
	const (
		complete = crmcontracts.HomeReviewCoverageComplete
		act      = crmcontracts.HomeDecisionActionAct
	)
	ranking := reviewSaying{review: reviewOf(complete, act, deal)}
	for name, tc := range map[string]struct {
		svc   Service
		scope string
		owner ids.UUID
	}{
		"no review is wired":         {scope: scopeMine},
		"the review read failed":     {svc: Service{homeDeals: reviewSaying{review: ranking.review, err: errors.New("no answer")}}, scope: scopeMine},
		"the review is pending":      {svc: Service{homeDeals: reviewSaying{review: crmcontracts.HomeReview{Coverage: crmcontracts.HomeReviewCoveragePending}}}, scope: scopeMine},
		"it found only routine work": {svc: Service{homeDeals: reviewSaying{review: reviewOf(complete, crmcontracts.HomeDecisionActionRoutine, deal)}}, scope: scopeMine},
		"it ranked other work":       {svc: Service{homeDeals: reviewSaying{review: reviewOf(complete, act, ids.NewV7())}}, scope: scopeMine},
		"the scope is all":           {svc: Service{homeDeals: ranking}, scope: scopeAll},
		"the day is a colleague's":   {svc: Service{homeDeals: ranking, taskOwner: colleague}, scope: scopeMine, owner: colleague},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			owner := tc.owner
			if owner.IsZero() {
				owner = readerOf(ctx)
			}
			out := tc.svc.worklistFrom(ctx, ownedDealsDay(owner, deal), tc.scope, "", 25, waitingRead{}, worklistCursor{}, nil)
			if len(out.Queue) != 1 {
				t.Fatalf("the queue holds %d rows, want the one deal", len(out.Queue))
			}
			if out.OrderedByReview != nil {
				t.Errorf("ordered_by_review = %v, want it absent", *out.OrderedByReview)
			}
		})
	}
}

func TestARankOnReorderedLeadsCountsOnlyAgainstOtherWork(t *testing.T) {
	t.Parallel()
	ctx := readerAt(principal.RowScopeAll)
	reviewed, other := ids.NewV7(), ids.NewV7()
	lead := func(id ids.UUID, position int) ranked {
		row := websiteReply(crmcontracts.Lead{Id: openapi_types.UUID(id)}, rankInstant)
		row.leadPosition = position
		return row
	}
	inBandOf := func(row ranked) ranked {
		row.item.Id, row.item.Subject, row.leadPosition = "other-work", nil, 0
		return row
	}
	svc := &Service{homeDeals: reviewSaying{review: crmcontracts.HomeReview{
		Coverage:  crmcontracts.HomeReviewCoverageComplete,
		Decisions: []crmcontracts.HomeDecision{{Obligation: "lead:" + reviewed.String(), Action: crmcontracts.HomeDecisionActionAct}},
	}}}
	first, second := lead(other, 1), lead(reviewed, 2)
	for name, tc := range map[string]struct {
		rows []ranked
		want bool
	}{
		"leads alone go back to their own order": {rows: []ranked{first, second}},
		"other work shares their band":           {rows: []ranked{first, second, inBandOf(first)}, want: true},
		"one lead keeps its reviewed place":      {rows: []ranked{second, inBandOf(first)}, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := svc.rankReviewedWork(ctx, scopeMine, worklistCursor{}, tc.rows)
			if (got != nil && *got) != tc.want {
				t.Fatalf("ordered_by_review = %v, want %t", got, tc.want)
			}
			if sortByRank(tc.rows); !tc.want && tc.rows[0].item.Id != other.String() {
				t.Error("the review rank moved a lead above its own position")
			}
		})
	}
}
