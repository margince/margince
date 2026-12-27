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
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestPlanKeepsReviewedLeadsOutsideTheCardWindow(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	r := &briefapi.HomeReview{Coverage: briefapi.HomeReviewCoveragePending, AsOf: &at}
	var leads []contacts.HomeLead
	for i := range 56 {
		id := ids.NewV7()
		leads = append(leads, contacts.HomeLead{ID: id, Status: "new"})
		d := briefapi.HomeDecision{Obligation: "lead:" + id.String(), Action: briefapi.HomeDecisionActionRoutine}
		if i >= 51 {
			d.Action = briefapi.HomeDecisionActionCheck
			d.Why = "Check the delivery date."
		}
		r.Decisions = append(r.Decisions, d)
	}
	r.First = &r.Decisions[54].Obligation
	home := &briefapi.HomeDeals{Review: r}
	svc := &Service{}
	p := svc.homePlan(t.Context(), home, leads, false)
	if p.Mode != briefapi.HomePlanModeDated || p.AsOf != r.AsOf || len(p.Items) != 5 || p.Items[0] != r.Decisions[54] || p.Items[1] != r.Decisions[51] {
		t.Fatalf("lost the dated order %+v", p)
	}
	p = svc.homePlan(t.Context(), home, leads[:54], false)
	if len(p.Items) != 3 || p.Items[0] != r.Decisions[51] {
		t.Fatalf("no safe successor %+v", p)
	}
	p = svc.homePlan(t.Context(), home, nil, false)
	if p.Mode != briefapi.HomePlanModeWorking || len(p.Items) > 0 {
		t.Fatalf("retained unavailable targets %+v", p)
	}
}

func TestSavedOrderCannotUndoRetirementOrPause(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	revision := ids.NewV7().String()
	task := "activity:" + ids.NewV7().String()
	deal := "deal:" + ids.NewV7().String()
	saved := briefapi.HomeReview{AsOf: &at, Revision: &revision, Coverage: briefapi.HomeReviewCoveragePartial, Decisions: []briefapi.HomeDecision{
		{Obligation: task, Action: briefapi.HomeDecisionActionCheck, Why: "Check the task."},
		{Obligation: deal, Action: briefapi.HomeDecisionActionCheck, Why: "Check the deal."},
	}}
	current := saved
	current.Decisions = []briefapi.HomeDecision{{Obligation: task, Action: briefapi.HomeDecisionActionUnknown}, saved.Decisions[1]}
	live := targets{deal: {live: false}}
	base := &briefapi.HomePlan{Mode: briefapi.HomePlanModeWorking}
	plan := completePlan(base, &current, saved, live)
	if len(plan.Items) != 0 || plan.Mode != briefapi.HomePlanModeWorking || plan.AsOf != &at {
		t.Fatalf("revived a withdrawn priority: %+v", plan)
	}
	current.Coverage = briefapi.HomeReviewCoverageComplete
	plan = completePlan(base, &current, saved, targets{})
	if len(plan.Items) != 1 || plan.Items[0].Obligation != deal || plan.Mode != briefapi.HomePlanModePersonal {
		t.Fatalf("lost the active choice: %+v", plan)
	}
}

type unreadableOrder struct{ HomeDealSource }

func (unreadableOrder) DatedOrder(context.Context) (briefapi.HomeReview, error) {
	return briefapi.HomeReview{}, errors.New("read failed")
}

func TestFailedOrderReadCannotBeCached(t *testing.T) {
	t.Parallel()
	home := &briefapi.HomeDeals{}
	loaded := sectionOf(0, nil, nil, false)
	home.Sections.Deals, home.Sections.Leads, home.Sections.OtherWork = loaded, loaded, loaded
	svc := &Service{homeDeals: unreadableOrder{}}
	plan := svc.homePlan(t.Context(), home, nil, false)
	if healthyPlanSources(home) || plan.Mode != briefapi.HomePlanModeWorking {
		t.Fatalf("reusable response after order failure: %+v, %+v", home.Sections, plan)
	}
}

type savedPrioritySource struct {
	HomeDealSource
	order briefapi.HomeReview
}

func (s savedPrioritySource) DatedOrder(context.Context) (briefapi.HomeReview, error) {
	return s.order, nil
}

type brokenFollowUps struct{ Awaiting }

func (brokenFollowUps) ReviewFollowUps(context.Context, time.Time) ([]AwaitedReply, bool, error) {
	return nil, false, errors.New("mail unavailable")
}

func TestFailedMailCheckKeepsTheDatedLeadNames(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	order := briefapi.HomeReview{AsOf: &at, Coverage: briefapi.HomeReviewCoveragePartial}
	leads := []contacts.HomeLead{{ID: ids.NewV7(), Name: "Ada", Status: "new"}, {ID: ids.NewV7(), Name: "Sam", Status: "new"}}
	for _, key := range []string{"sent:" + ids.NewV7().String(), "lead:" + leads[0].ID.String(), "lead:" + leads[1].ID.String()} {
		order.Decisions = append(order.Decisions, briefapi.HomeDecision{Obligation: key, Action: briefapi.HomeDecisionActionCheck, Why: "Check this."})
	}
	svc := &Service{homeDeals: savedPrioritySource{order: order}, awaiting: brokenFollowUps{}}
	home := &briefapi.HomeDeals{}
	home.Sections.Deals = sectionOf(0, nil, nil, false)
	plan := svc.homePlan(t.Context(), home, leads, false)
	if plan.Mode != briefapi.HomePlanModeDated || len(plan.Items) != 2 || plan.Items[0].Why != "Ada — Check this." || plan.Items[1].Why != "Sam — Check this." || home.Sections.Deals.State != briefapi.HomeSectionStateStatePartial {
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
	order := briefapi.HomeReview{Decisions: []briefapi.HomeDecision{{Obligation: key, Action: briefapi.HomeDecisionActionCheck}}}
	if err := svc.checkMissingMail(t.Context(), &briefapi.HomeDeals{}, order, targets{}); err == nil {
		t.Fatal("truncated scan treated an unresolved message as answered")
	}
}

func TestTasksKeepTheirNamesBetweenReviews(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	review := &briefapi.HomeReview{Coverage: briefapi.HomeReviewCoveragePending, AsOf: &at}
	home := &briefapi.HomeDeals{Review: review}
	for _, title := range []string{"Check delivery", "Confirm terms"} {
		task := openapi_types.UUID(ids.NewV7())
		action := &commonapi.HomeDealAction{TaskId: &task, TaskSubject: &title}
		home.Deals = append(home.Deals, commonapi.HomeDealRow{Id: openapi_types.UUID(ids.NewV7()), Action: action})
		review.Decisions = append(review.Decisions, briefapi.HomeDecision{Obligation: "activity:" + task.String(), Action: briefapi.HomeDecisionActionCheck, Why: "Review this."})
	}
	for _, coverage := range []briefapi.HomeReviewCoverage{briefapi.HomeReviewCoverageComplete, briefapi.HomeReviewCoveragePending} {
		review.Coverage = coverage
		plan := (&Service{}).homePlan(t.Context(), home, nil, false)
		if len(plan.Items) != 2 || plan.Items[0].Why != "Check delivery — Review this." || plan.Items[1].Why != "Confirm terms — Review this." {
			t.Fatalf("ambiguous tasks: %+v", plan)
		}
		if review.Decisions[0].Why != "Review this." || review.Decisions[1].Why != "Review this." {
			t.Fatal("display names changed the published review")
		}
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
			review := briefapi.HomeReview{
				AsOf: &at, Revision: &revision, First: &sent, Coverage: briefapi.HomeReviewCoveragePending,
				Decisions: []briefapi.HomeDecision{{Obligation: sent, Action: briefapi.HomeDecisionActionCheck, Why: "Check the offer."}},
			}
			home := &briefapi.HomeDeals{Review: &review, AsOf: at}
			if withDeal {
				id := openapi_types.UUID(ids.NewV7())
				home.Deals = []commonapi.HomeDealRow{{Id: id, Name: "Delivery"}}
				review.Decisions = append(review.Decisions, briefapi.HomeDecision{Obligation: "deal:" + id.String(), Action: briefapi.HomeDecisionActionCheck, Why: "Confirm dates."})
			}
			svc := &Service{homeDeals: savedPrioritySource{order: review}, awaiting: source}
			home.Sections.Deals = sectionOf(len(home.Deals), nil, nil, false)
			if !svc.addReviewedOffers(t.Context(), &briefapi.Worklist{}, &review, at, time.UTC) || review.First == nil || *review.First != sent {
				t.Fatal("incomplete scan retired a priority")
			}
			unverified := svc.homePlan(t.Context(), home, nil, false)
			if home.Sections.Deals.State != briefapi.HomeSectionStateStatePartial || len(unverified.Items) != len(review.Decisions)-1 {
				t.Fatalf("cached or unverified choice: %+v", unverified)
			}
			svc.awaiting = &countingAwaiting{rows: []AwaitedReply{{ActivityID: mail, EmailSummary: &commonapi.EmailSummary{}}}}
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
	review := briefapi.HomeReview{First: &key, Coverage: briefapi.HomeReviewCoveragePending, Decisions: []briefapi.HomeDecision{
		{Obligation: key, Action: briefapi.HomeDecisionActionCheck, Why: "Private offer."},
	}}
	retry := svc.addReviewedOffers(t.Context(), &briefapi.Worklist{}, &review, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), time.UTC)
	if retry || review.First != nil || len(review.Decisions) > 0 {
		t.Fatalf("retained denied offer: %+v", review)
	}
}

func TestBuyerReplyJoinsTheOrderOnlyOnce(t *testing.T) {
	t.Parallel()
	id := openapi_types.UUID(ids.NewV7())
	mail := openapi_types.UUID(ids.NewV7())
	key := "lead:" + id.String()
	ordinary := briefapi.HomeDecision{Obligation: "activity:" + ids.NewV7().String()}
	lead := briefapi.HomeLeadRow{Id: id, State: briefapi.HomeLeadRowStateReplyDue, Reply: &briefapi.HomeLeadReply{}, LastInboundId: &mail}
	home := briefapi.HomeDeals{Plan: &briefapi.HomePlan{Items: []briefapi.HomeDecision{ordinary}}, Leads: briefapi.HomeLeads{Rows: []briefapi.HomeLeadRow{lead}}}
	check := func(want int, first string, origin briefapi.HomePriorityRefOrigin) {
		t.Helper()
		order := homeOrder(home)
		if len(order) != want || order[0].Obligation != first || order[0].Origin != origin {
			t.Fatalf("unexpected priorities %+v", order)
		}
	}
	check(1, ordinary.Obligation, briefapi.HomePriorityRefOriginReviewed)
	home.Leads.Rows[0].LeadIntent = new(commonapi.LeadIntentBuyer)
	check(2, key, briefapi.HomePriorityRefOriginLive)
	home.Plan.Items = append(home.Plan.Items, briefapi.HomeDecision{Obligation: key})
	check(2, key, briefapi.HomePriorityRefOriginReviewed)
	home.Plan.Items = home.Plan.Items[:1]
	home.OtherWork = []briefapi.WorklistItem{{Source: sourceWaiting, Level: levelWaiting, Id: mail.String(), Consequence: buyerWaits}}
	check(2, "mail:"+mail.String(), briefapi.HomePriorityRefOriginLive)
	home.Plan.Items = append(home.Plan.Items, briefapi.HomeDecision{Obligation: key})
	check(2, key, briefapi.HomePriorityRefOriginReviewed)
	home.Plan.Items = append(home.Plan.Items, briefapi.HomeDecision{Obligation: "mail:" + mail.String()})
	check(2, "mail:"+mail.String(), briefapi.HomePriorityRefOriginReviewed)
	home.Plan.Items = home.Plan.Items[:1]
	if c := homeCounts(nil, home.OtherWork, 0, home.Leads.Rows, time.Time{}, time.UTC); c.WorkThrough != 1 || c.LeadsNeedYou != 1 {
		t.Fatalf("one email counted twice: %+v", c)
	}
	home.OtherWork[0].Id = ids.NewV7().String()
	if c := homeCounts(nil, home.OtherWork, 0, home.Leads.Rows, time.Time{}, time.UTC); c.WorkThrough != 2 {
		t.Fatalf("distinct email lost: %+v", c)
	}
	home.OtherWork = nil
	home.Leads.Rows[0].Unassigned = true
	check(1, ordinary.Obligation, briefapi.HomePriorityRefOriginReviewed)
}

func TestWithheldMailCannotCarrySavedWords(t *testing.T) {
	at := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	id := ids.NewV7().String()
	home := &briefapi.HomeDeals{
		OtherWork: []briefapi.WorklistItem{{Id: id, Source: sourceWaiting, EmailSummary: &commonapi.EmailSummary{DisplayStatus: commonapi.EmailAccessStatusWithheld}}},
		Review:    &briefapi.HomeReview{Coverage: briefapi.HomeReviewCoveragePending, AsOf: &at, Decisions: []briefapi.HomeDecision{{Obligation: "mail:" + id, Action: briefapi.HomeDecisionActionAct, Why: "Private"}}},
	}
	if plan := (&Service{}).homePlan(t.Context(), home, nil, false); len(plan.Items) != 0 {
		t.Fatal("withheld message retained its explanation")
	}
	live := planTargets(home, nil)
	live.addMail("mail:"+id, &commonapi.EmailSummary{})
	if live["mail:"+id].live {
		t.Fatal("a later scan overrode a withheld message")
	}
}

func TestHomeWorkFollowsLivePromotionsAndKeepsAdvice(t *testing.T) {
	t.Parallel()
	due := rankInstant.Add(10 * time.Minute)
	promise := classifyCommitment(briefapi.AttentionItem{Id: "promise", Source: "conversation_claim", DueAt: &due}, rankInstant)
	buyer := briefapi.WorklistItem{Id: "buyer", Source: sourceWaiting, Level: levelWaiting, Consequence: buyerWaits}
	routine := briefapi.WorklistItem{Id: "routine", Source: sourceTask}
	items := []briefapi.HomeDecision{
		{Obligation: "activity:routine", Action: briefapi.HomeDecisionActionAct, Why: "Share case study."},
		{Obligation: "mail:buyer", Action: briefapi.HomeDecisionActionAct, Why: "Confirm the scope."},
	}
	home := briefapi.HomeDeals{AsOf: rankInstant, Plan: &briefapi.HomePlan{Items: items}, OtherWork: []briefapi.WorklistItem{promise.item, buyer, routine}}
	order := homeOrder(home)
	if len(order) != 3 || order[1].Origin != briefapi.HomePriorityRefOriginReviewed {
		t.Fatalf("lost advice from promoted buyer: %+v", order)
	}
	for i, want := range []string{"activity:promise", "mail:buyer", "activity:routine"} {
		if got := workObligation(home.OtherWork[i]); got != want || order[i].Obligation != want {
			t.Errorf("position %d: work %q, briefing %q, want %q", i, got, order[i].Obligation, want)
		}
	}
}

func TestHomeOrdersBuyersByTheLivePlanAcrossSources(t *testing.T) {
	t.Parallel()
	mail := briefapi.WorklistItem{Id: "mail", Source: sourceWaiting, Level: levelWaiting, Consequence: buyerWaits}
	deal := commonapi.HomeDealRow{Id: openapi_types.UUID(ids.NewV7()), CountsForToday: true, Source: commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKindRequest, Ref: &commonapi.AttentionSubject{Id: openapi_types.UUID(ids.NewV7())}}}
	lead := briefapi.HomeLeadRow{Id: openapi_types.UUID(ids.NewV7()), State: briefapi.HomeLeadRowStateReplyDue, Reply: &briefapi.HomeLeadReply{}, LeadIntent: new(commonapi.LeadIntentBuyer)}
	home := briefapi.HomeDeals{OtherWork: []briefapi.WorklistItem{mail}, Deals: []commonapi.HomeDealRow{deal}, Leads: briefapi.HomeLeads{Rows: []briefapi.HomeLeadRow{lead}}}
	keys := []string{"lead:" + lead.Id.String(), reviewKey(deal), workObligation(mail)}
	for first := range keys {
		plan := &briefapi.HomePlan{}
		for i := range keys {
			plan.Items = append(plan.Items, briefapi.HomeDecision{Obligation: keys[(first+i)%len(keys)], Action: briefapi.HomeDecisionActionAct})
		}
		home.Plan = plan
		order := homeOrder(home, "activity:pin")
		if len(order) != 4 || order[0].Obligation != "activity:pin" {
			t.Fatalf("lost pin or buyer: %+v", order)
		}
		for i, item := range plan.Items {
			if order[i+1].Obligation != item.Obligation || order[i+1].Origin != briefapi.HomePriorityRefOriginReviewed {
				t.Fatalf("buyer order: %+v, plan %+v", order, plan.Items)
			}
		}
	}
}

func TestNewInquiryAndUrgentTaskCanInterruptAQuietCheck(t *testing.T) {
	t.Parallel()
	lead := briefapi.HomeLeadRow{Id: openapi_types.UUID(ids.NewV7()), NewSinceBrief: true, LastInboundId: new(openapi_types.UUID(ids.NewV7())), State: briefapi.HomeLeadRowStateReplyDue, Reply: &briefapi.HomeLeadReply{}}
	task := briefapi.WorklistItem{Id: "due", Source: sourceTask, Level: levelAgreed, Urgent: new(true)}
	plan := &briefapi.HomePlan{Items: []briefapi.HomeDecision{
		{Obligation: "activity:delivery", Action: briefapi.HomeDecisionActionAct},
		{Obligation: "deal:check", Action: briefapi.HomeDecisionActionCheck},
	}}
	home := briefapi.HomeDeals{Plan: plan, OtherWork: []briefapi.WorklistItem{task}, Leads: briefapi.HomeLeads{Rows: []briefapi.HomeLeadRow{lead}}}
	order := homeOrder(home)
	want := []string{"lead:" + lead.Id.String(), "activity:delivery", "activity:due", "deal:check"}
	if len(order) != len(want) {
		t.Fatalf("missing work: %+v", order)
	}
	for i, key := range want {
		if order[i].Obligation != key {
			t.Fatalf("order: %+v", order)
		}
	}
	for _, intent := range []commonapi.LeadIntent{commonapi.LeadIntentSpam, commonapi.LeadIntentVendor} {
		home.Leads.Rows[0].LeadIntent = &intent
		if got := homeOrder(home); len(got) != 3 || got[0].Obligation != "activity:delivery" {
			t.Fatalf("promoted %s: %+v", intent, got)
		}
	}
}

func TestUrgentTasksKeepTheirReviewedOrderWhenPassingACheck(t *testing.T) {
	t.Parallel()
	plan := &briefapi.HomePlan{Items: []briefapi.HomeDecision{{Obligation: "deal:check", Action: briefapi.HomeDecisionActionCheck}}}
	home := briefapi.HomeDeals{Plan: plan}
	for _, id := range []string{"later", "first"} {
		home.OtherWork = append(home.OtherWork, briefapi.WorklistItem{Id: id, Source: sourceTask, Level: levelAgreed, Urgent: new(true)})
	}
	for _, id := range []string{"first", "later"} {
		plan.Items = append(plan.Items, briefapi.HomeDecision{Obligation: "activity:" + id, Action: briefapi.HomeDecisionActionAct})
	}
	order := homeOrder(home)
	if len(order) != 3 || order[0].Obligation != "activity:first" || order[1].Obligation != "activity:later" || order[2].Obligation != "deal:check" || home.OtherWork[0].Id != "first" {
		t.Fatalf("urgent work reordered: %+v", order)
	}
}
