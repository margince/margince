// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"errors"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestPlanKeepsReviewedLeadsOutsideTheCardWindow(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	r := &crmcontracts.HomeReview{Coverage: crmcontracts.HomeReviewCoveragePending, AsOf: &at}
	var leads []contacts.HomeLead
	for i := range 56 {
		id := ids.NewV7()
		leads = append(leads, contacts.HomeLead{ID: id, Status: "new"})
		d := crmcontracts.HomeDecision{Obligation: "lead:" + id.String(), Action: crmcontracts.HomeDecisionActionRoutine}
		if i >= 51 {
			d.Action = crmcontracts.HomeDecisionActionCheck
			d.Why = "Check the delivery date."
		}
		r.Decisions = append(r.Decisions, d)
	}
	r.First = &r.Decisions[54].Obligation
	home := &crmcontracts.HomeDeals{Review: r}
	svc := &Service{}
	p := svc.homePlan(t.Context(), home, leads, false)
	if p.Mode != crmcontracts.HomePlanModeDated || p.AsOf != r.AsOf || len(p.Items) != 5 || p.Items[0] != r.Decisions[54] || p.Items[1] != r.Decisions[51] {
		t.Fatalf("lost the dated order %+v", p)
	}
	p = svc.homePlan(t.Context(), home, leads[:54], false)
	if len(p.Items) != 3 || p.Items[0] != r.Decisions[51] {
		t.Fatalf("no safe successor %+v", p)
	}
	p = svc.homePlan(t.Context(), home, nil, false)
	if p.Mode != crmcontracts.HomePlanModeWorking || len(p.Items) > 0 {
		t.Fatalf("retained unavailable targets %+v", p)
	}
}

func TestSavedOrderCannotUndoRetirementOrPause(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	revision := ids.NewV7().String()
	task := "activity:" + ids.NewV7().String()
	deal := "deal:" + ids.NewV7().String()
	saved := crmcontracts.HomeReview{AsOf: &at, Revision: &revision, Coverage: crmcontracts.HomeReviewCoveragePartial, Decisions: []crmcontracts.HomeDecision{
		{Obligation: task, Action: crmcontracts.HomeDecisionActionCheck, Why: "Check the task."},
		{Obligation: deal, Action: crmcontracts.HomeDecisionActionCheck, Why: "Check the deal."},
	}}
	current := saved
	current.Decisions = []crmcontracts.HomeDecision{{Obligation: task, Action: crmcontracts.HomeDecisionActionUnknown}, saved.Decisions[1]}
	live := map[string]bool{deal: false}
	base := &crmcontracts.HomePlan{Mode: crmcontracts.HomePlanModeWorking}
	plan := completePlan(base, &current, saved, live)
	if len(plan.Items) != 0 || plan.Mode != crmcontracts.HomePlanModeWorking || plan.AsOf != &at {
		t.Fatalf("revived a withdrawn priority: %+v", plan)
	}
	current.Coverage = crmcontracts.HomeReviewCoverageComplete
	plan = completePlan(base, &current, saved, map[string]bool{})
	if len(plan.Items) != 1 || plan.Items[0].Obligation != deal || plan.Mode != crmcontracts.HomePlanModePersonal {
		t.Fatalf("lost the active choice: %+v", plan)
	}
}

type unreadableOrder struct{ HomeDealSource }

func (unreadableOrder) DatedOrder(context.Context) (crmcontracts.HomeReview, error) {
	return crmcontracts.HomeReview{}, errors.New("read failed")
}

func TestFailedOrderReadCannotBeCached(t *testing.T) {
	t.Parallel()
	home := &crmcontracts.HomeDeals{}
	loaded := sectionOf(0, nil, nil, false)
	home.Sections.Deals, home.Sections.Leads, home.Sections.OtherWork = loaded, loaded, loaded
	svc := &Service{homeDeals: unreadableOrder{}}
	plan := svc.homePlan(t.Context(), home, nil, false)
	if healthyPlanSources(home) || plan.Mode != crmcontracts.HomePlanModeWorking {
		t.Fatalf("reusable response after order failure: %+v, %+v", home.Sections, plan)
	}
}

type savedPrioritySource struct {
	HomeDealSource
	order crmcontracts.HomeReview
}

func (s savedPrioritySource) DatedOrder(context.Context) (crmcontracts.HomeReview, error) {
	return s.order, nil
}

type brokenFollowUps struct{ Awaiting }

func (brokenFollowUps) ReviewFollowUps(context.Context, time.Time) ([]AwaitedReply, bool, error) {
	return nil, false, errors.New("mail unavailable")
}

func TestFailedMailCheckKeepsTheDatedLeadNames(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	order := crmcontracts.HomeReview{AsOf: &at, Coverage: crmcontracts.HomeReviewCoveragePartial}
	leads := []contacts.HomeLead{{ID: ids.NewV7(), Name: "Ada", Status: "new"}, {ID: ids.NewV7(), Name: "Sam", Status: "new"}}
	for _, key := range []string{"sent:" + ids.NewV7().String(), "lead:" + leads[0].ID.String(), "lead:" + leads[1].ID.String()} {
		order.Decisions = append(order.Decisions, crmcontracts.HomeDecision{Obligation: key, Action: crmcontracts.HomeDecisionActionCheck, Why: "Check this."})
	}
	svc := &Service{homeDeals: savedPrioritySource{order: order}, awaiting: brokenFollowUps{}}
	home := &crmcontracts.HomeDeals{}
	home.Sections.Deals = sectionOf(0, nil, nil, false)
	plan := svc.homePlan(t.Context(), home, leads, false)
	if plan.Mode != crmcontracts.HomePlanModeDated || len(plan.Items) != 2 || plan.Items[0].Why != "Ada — Check this." || plan.Items[1].Why != "Sam — Check this." || home.Sections.Deals.State != crmcontracts.HomeSectionStateStatePartial {
		t.Fatalf("lost or ambiguous choices: %+v", plan)
	}
	svc.names = &stubNames{labels: map[ids.UUID]string{leads[0].ID: "Ada", leads[1].ID: "Sam"}}
	plan = svc.homePlan(t.Context(), home, nil, false)
	if len(plan.Items) != 2 || plan.Items[0].Why != "Ada — Check this." || plan.Items[1].Why != "Sam — Check this." {
		t.Fatalf("failed lead list lost choices: %+v", plan)
	}
}

type truncatedFollowUps struct{ Awaiting }

func (truncatedFollowUps) ReviewFollowUps(context.Context, time.Time) ([]AwaitedReply, bool, error) {
	return nil, true, nil
}

func TestTruncatedMailCannotConfirmAnEmptyPlan(t *testing.T) {
	t.Parallel()
	svc := &Service{awaiting: truncatedFollowUps{}}
	key := "sent:" + ids.NewV7().String()
	order := crmcontracts.HomeReview{Decisions: []crmcontracts.HomeDecision{{Obligation: key, Action: crmcontracts.HomeDecisionActionCheck}}}
	if err := svc.checkMissingMail(t.Context(), &crmcontracts.HomeDeals{}, order, map[string]bool{}); err == nil {
		t.Fatal("truncated scan treated an unresolved message as answered")
	}
}

func TestDatedTasksKeepTheirNamesOnDealCards(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	review := &crmcontracts.HomeReview{Coverage: crmcontracts.HomeReviewCoveragePending, AsOf: &at}
	home := &crmcontracts.HomeDeals{Review: review}
	for _, title := range []string{"Check delivery", "Confirm terms"} {
		task := openapi_types.UUID(ids.NewV7())
		action := &crmcontracts.HomeDealAction{TaskId: &task, TaskSubject: &title}
		home.Deals = append(home.Deals, crmcontracts.HomeDealRow{Id: openapi_types.UUID(ids.NewV7()), Action: action})
		review.Decisions = append(review.Decisions, crmcontracts.HomeDecision{Obligation: "activity:" + task.String(), Action: crmcontracts.HomeDecisionActionCheck, Why: "Review this."})
	}
	plan := (&Service{}).homePlan(t.Context(), home, nil, false)
	if len(plan.Items) != 2 || plan.Items[0].Why != "Check delivery — Review this." || plan.Items[1].Why != "Confirm terms — Review this." {
		t.Fatalf("ambiguous tasks: %+v", plan)
	}
}

func TestIncompleteOfferScanLeavesPrioritiesForIndependentVerification(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, source := range []Awaiting{brokenFollowUps{}, truncatedFollowUps{}} {
		for _, withDeal := range []bool{true, false} {
			mail := ids.NewV7()
			revision := ids.NewV7().String()
			sent := "sent:" + mail.String()
			review := crmcontracts.HomeReview{
				AsOf: &at, Revision: &revision, First: &sent, Coverage: crmcontracts.HomeReviewCoveragePending,
				Decisions: []crmcontracts.HomeDecision{{Obligation: sent, Action: crmcontracts.HomeDecisionActionCheck, Why: "Check the offer."}},
			}
			home := &crmcontracts.HomeDeals{Review: &review, AsOf: at}
			if withDeal {
				id := openapi_types.UUID(ids.NewV7())
				home.Deals = []crmcontracts.HomeDealRow{{Id: id, Name: "Delivery"}}
				review.Decisions = append(review.Decisions, crmcontracts.HomeDecision{Obligation: "deal:" + id.String(), Action: crmcontracts.HomeDecisionActionCheck, Why: "Confirm dates."})
			}
			svc := &Service{homeDeals: savedPrioritySource{order: review}, awaiting: source}
			home.Sections.Deals = sectionOf(len(home.Deals), nil, nil, false)
			if !svc.addReviewedOffers(t.Context(), &crmcontracts.Worklist{}, &review, at, time.UTC) || review.First == nil || *review.First != sent {
				t.Fatal("incomplete scan retired a priority")
			}
			unverified := svc.homePlan(t.Context(), home, nil, false)
			if home.Sections.Deals.State != crmcontracts.HomeSectionStateStatePartial || len(unverified.Items) != len(review.Decisions)-1 {
				t.Fatalf("cached or unverified choice: %+v", unverified)
			}
			svc.awaiting = &countingAwaiting{rows: []AwaitedReply{{ActivityID: mail, EmailSummary: &crmcontracts.EmailSummary{}}}}
			recovered := svc.homePlan(t.Context(), home, nil, false)
			if len(recovered.Items) != len(review.Decisions) || recovered.Items[0].Obligation != sent {
				t.Fatalf("lost offer: %+v", recovered)
			}
		}
	}
}

type withheldFollowUps struct{ Awaiting }

func (withheldFollowUps) ReviewFollowUps(context.Context, time.Time) ([]AwaitedReply, bool, error) {
	return nil, false, apperrors.ErrPermissionDenied
}

func TestDeniedOfferScanDropsTheDecisionAndItsWords(t *testing.T) {
	t.Parallel()
	svc := &Service{awaiting: withheldFollowUps{}}
	key := "sent:" + ids.NewV7().String()
	review := crmcontracts.HomeReview{First: &key, Coverage: crmcontracts.HomeReviewCoveragePending, Decisions: []crmcontracts.HomeDecision{
		{Obligation: key, Action: crmcontracts.HomeDecisionActionCheck, Why: "Private offer."},
	}}
	retry := svc.addReviewedOffers(t.Context(), &crmcontracts.Worklist{}, &review, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), time.UTC)
	if retry || review.First != nil || len(review.Decisions) > 0 {
		t.Fatalf("retained denied offer: %+v", review)
	}
}
