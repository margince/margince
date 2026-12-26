// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"errors"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// reviewSaying answers the personal review and none of Home's deal rows.
type reviewSaying struct {
	HomeDealSource
	review briefapi.HomeReview
	err    error
}

func (r reviewSaying) PersonalReview(context.Context) (briefapi.HomeReview, error) {
	return r.review, r.err
}

func reviewOf(action briefapi.HomeDecisionAction, deal ids.UUID) briefapi.HomeReview {
	return briefapi.HomeReview{
		Coverage:  briefapi.HomeReviewCoverageComplete,
		Decisions: []briefapi.HomeDecision{{Obligation: "deal:" + deal.String(), Action: action}},
	}
}

func ownedDealsDay(owner ids.UUID, deals ...ids.UUID) briefapi.Attention {
	rows := make([]briefapi.AttentionItem, 0, len(deals))
	for _, deal := range deals {
		rows = append(rows, dealItemOwned(deal, owner))
	}
	return briefapi.Attention{AsOf: rankInstant, AtRisk: &rows}
}

func TestAWorklistSaysOnItsFirstPageThatTheReviewTookPartInItsOrder(t *testing.T) {
	t.Parallel()
	ctx := readerAt(principal.RowScopeAll)
	deals := []ids.UUID{ids.NewV7(), ids.NewV7(), ids.NewV7()}
	day := ownedDealsDay(readerOf(ctx), deals...)
	svc := &Service{homeDeals: reviewSaying{review: reviewOf(
		briefapi.HomeDecisionActionAct, deals[2])}}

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
	deal, beside, colleague := ids.NewV7(), ids.NewV7(), ids.NewV7()
	const act = briefapi.HomeDecisionActionAct
	ranking := reviewSaying{review: reviewOf(act, deal)}
	for name, tc := range map[string]struct {
		svc   Service
		scope string
		owner ids.UUID
		want  bool
	}{
		"it ranked one of them":      {svc: Service{homeDeals: ranking}, scope: scopeMine, want: true},
		"no review is wired":         {scope: scopeMine},
		"the review read failed":     {svc: Service{homeDeals: reviewSaying{review: ranking.review, err: errors.New("no answer")}}, scope: scopeMine},
		"the review is pending":      {svc: Service{homeDeals: reviewSaying{review: briefapi.HomeReview{Coverage: briefapi.HomeReviewCoveragePending}}}, scope: scopeMine},
		"it found only routine work": {svc: Service{homeDeals: reviewSaying{review: reviewOf(briefapi.HomeDecisionActionRoutine, deal)}}, scope: scopeMine},
		"it ranked other work":       {svc: Service{homeDeals: reviewSaying{review: reviewOf(act, ids.NewV7())}}, scope: scopeMine},
		"the scope is all":           {svc: Service{homeDeals: ranking}, scope: scopeAll},
		"the day is a colleague's":   {svc: Service{homeDeals: ranking, taskOwner: colleague}, scope: scopeMine, owner: colleague},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			owner := tc.owner
			if owner.IsZero() {
				owner = readerOf(ctx)
			}
			out := tc.svc.worklistFrom(ctx, ownedDealsDay(owner, beside, deal), tc.scope, "", 25, waitingRead{}, worklistCursor{}, nil)
			if len(out.Queue) != 2 {
				t.Fatalf("the queue holds %d rows, want the two deals", len(out.Queue))
			}
			if got := out.OrderedByReview != nil; got != tc.want {
				t.Errorf("ordered_by_review present = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestARankCountsOnlyAgainstARowThePinAndTheBandLeaveLevel(t *testing.T) {
	t.Parallel()
	ctx := readerAt(principal.RowScopeAll)
	reviewed := ids.NewV7()
	svc := &Service{homeDeals: reviewSaying{review: reviewOf(
		briefapi.HomeDecisionActionAct, reviewed)}}
	about := func(deal ids.UUID, level int) ranked {
		row := candidate(deal.String(), level)
		row.item.Subject = subjectOf("deal", deal)
		return row
	}
	other := ids.NewV7()
	for name, tc := range map[string]struct {
		rows []ranked
		want bool
	}{
		"it stands alone":                     {rows: []ranked{about(reviewed, levelPromise)}},
		"the other row is in another band":    {rows: []ranked{about(reviewed, levelPromise), about(other, levelRoutine)}},
		"its pin alone puts it first":         {rows: []ranked{about(other, levelPromise), about(reviewed, levelPinned)}},
		"both rows are pinned":                {rows: []ranked{about(other, levelPinned), about(reviewed, levelPinned)}, want: true},
		"both rows are in one band, unpinned": {rows: []ranked{about(other, levelPromise), about(reviewed, levelPromise)}, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := svc.rankReviewedWork(ctx, scopeMine, worklistCursor{}, tc.rows)
			if (got != nil && *got) != tc.want {
				t.Fatalf("ordered_by_review = %v, want %t", got, tc.want)
			}
		})
	}
}

func TestARankOnReorderedLeadsCountsOnlyAgainstOtherWork(t *testing.T) {
	t.Parallel()
	ctx := readerAt(principal.RowScopeAll)
	reviewed, other := ids.NewV7(), ids.NewV7()
	lead := func(id ids.UUID, position int) ranked {
		row := websiteReply(commonapi.Lead{Id: openapi_types.UUID(id)}, rankInstant)
		row.leadPosition = position
		return row
	}
	inBandOf := func(row ranked) ranked {
		row.item.Id, row.item.Subject, row.leadPosition = "other-work", nil, 0
		return row
	}
	svc := &Service{homeDeals: reviewSaying{review: briefapi.HomeReview{
		Coverage:  briefapi.HomeReviewCoverageComplete,
		Decisions: []briefapi.HomeDecision{{Obligation: "lead:" + reviewed.String(), Action: briefapi.HomeDecisionActionAct}},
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
			if !tc.want && tc.rows[0].item.Id != other.String() {
				t.Error("the review rank moved a lead above its own position")
			}
		})
	}
}

func TestReviewCreditFollowsTheRankingDecision(t *testing.T) {
	t.Parallel()
	promise := candidate("promise", levelPromise)
	promise.imminentPromise = true
	buyer := candidate("buyer", levelWaiting)
	buyer.confirmedBuyer = true
	rows := append(orderingCorpus(), promise, buyer)
	for i := range rows {
		for j := range rows {
			if i == j {
				continue
			}
			pair := []ranked{rows[i], rows[j]}
			pair[0].reviewRank, pair[1].reviewRank = 0, 1
			_, step := rankDecision(&pair[0], &pair[1], rankSteps)
			if step == nil {
				t.Fatal("different review ranks were never compared")
			}
			if got := sortByRank(pair); got != (step.name == "order") {
				t.Fatalf("%s and %s separated by %s, ordered_by_review = %t", pair[0].item.Id, pair[1].item.Id, step.name, got)
			}
		}
	}
}

func TestWorklistCreditsTheReviewOnlyUntilAPromiseTakesPrecedence(t *testing.T) {
	t.Parallel()
	ctx := readerAt(principal.RowScopeAll)
	owner := readerOf(ctx)
	promise, later := ids.NewV7(), ids.NewV7()
	svc := &Service{homeDeals: reviewSaying{review: briefapi.HomeReview{
		Coverage:  briefapi.HomeReviewCoverageComplete,
		Decisions: []briefapi.HomeDecision{{Obligation: "activity:" + later.String(), Action: briefapi.HomeDecisionActionAct}},
	}}}
	task := func(id ids.UUID, due time.Time) briefapi.AttentionItem {
		return taskItem(Task{ID: id, AssigneeID: &owner, PersonalSource: new("commitment"), Commitment: true, DueAt: &due, DueHasTime: true},
			rankInstant, rankInstant.Add(24*time.Hour), time.UTC)
	}
	due := rankInstant.Add(promiseWindow)
	day := briefapi.Attention{Planned: []briefapi.AttentionItem{task(later, due.Add(time.Hour)), task(promise, due)}}
	for _, tc := range []struct {
		now    time.Time
		first  ids.UUID
		credit bool
	}{
		{rankInstant.Add(-time.Second), later, true},
		{rankInstant, promise, false},
	} {
		day.AsOf = tc.now
		out := svc.worklistFrom(ctx, day, scopeMine, "", 10, waitingRead{}, worklistCursor{}, nil)
		if len(out.Queue) != 2 || out.Queue[0].Id != tc.first.String() || (out.OrderedByReview != nil) != tc.credit {
			t.Fatalf("at %v want %v first and review credit %v, got %v with %d rows", tc.now, tc.first, tc.credit, out.OrderedByReview, len(out.Queue))
		}
	}
}

func TestLeadOrderRespectsAPinInTheSameUrgencyBand(t *testing.T) {
	t.Parallel()
	rows := []ranked{
		websiteReply(commonapi.Lead{Id: openapi_types.UUID(ids.NewV7())}, rankInstant),
		websiteReply(commonapi.Lead{Id: openapi_types.UUID(ids.NewV7())}, rankInstant),
	}
	rows[0].leadPosition, rows[1].leadPosition = 1, 2
	rows = applyPins(rows, map[RowRef]bool{refOf(rows[1]): true})
	sortByRank(rows)
	if !rows[0].pinned {
		t.Fatal("the personal lead order displaced the reader's pin")
	}
}
