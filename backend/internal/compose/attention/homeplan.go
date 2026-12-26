// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"unicode/utf8"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type orderSource interface {
	DatedOrder(context.Context) (briefapi.HomeReview, error)
}

// The usual read batches a review with deal facts. A failed deal lane
// must not make a successful personal read impossible.
func (s *Service) independentReview(ctx context.Context) *briefapi.HomeReview {
	src, ok := s.homeDeals.(personalReviewSource)
	if !ok {
		return nil
	}
	var review briefapi.HomeReview
	err := s.degradable(ctx, "home_review", laneBudget, func(ctx context.Context) error {
		var err error
		review, err = src.PersonalReview(ctx)
		return err
	})
	if err != nil {
		slog.WarnContext(ctx, "Home review read failed", "reason", "independent_read")
		return nil
	}
	return &review
}

// An absent target may be outside the tile window. An explicitly blocked
// target must stay hidden even when the saved order still names it.
type planTarget struct {
	live bool
	name string
}
type targets map[string]planTarget

func planTargets(home *briefapi.HomeDeals, leads []contacts.HomeLead) targets {
	out := make(targets, len(leads)+len(home.Deals)+len(home.OtherWork))
	for _, deal := range home.Deals {
		active := deal.PauseEndsAt == nil && (deal.State != commonapi.HomeDealRowStateScheduled || deal.PrivateCheck != nil && *deal.PrivateCheck)
		out["deal:"+deal.Id.String()] = planTarget{active, deal.Name}
		if a := deal.Action; a != nil && a.TaskId != nil {
			title := deal.Name
			if a.TaskSubject != nil && *a.TaskSubject != "" {
				title = *a.TaskSubject
			}
			out[reviewKey(deal)] = planTarget{true, title}
		}
	}
	for _, lead := range leads {
		out["lead:"+lead.ID.String()] = planTarget{lead.AssessmentStatus != "dormant" && contacts.LeadStatus(lead.Status).Open(), lead.Name}
	}
	for _, item := range home.OtherWork {
		key := workObligation(item)
		switch item.Source {
		case sourceTask:
			t := out[key]
			t.live = true
			if item.Title != nil {
				t.name = *item.Title
			}
			out[key] = t
		case sourceWaiting, sourceAwaitingReply:
			out.addMail(key, item.EmailSummary)
		}
	}
	return out
}

func (live targets) addMail(key string, mail *commonapi.EmailSummary) {
	if prior, known := live[key]; known && !prior.live {
		return
	}
	if mail == nil || mail.DisplayStatus == commonapi.EmailAccessStatusWithheld {
		live[key] = planTarget{}
		return
	}
	target := planTarget{live: true}
	if mail.Subject != nil {
		target.name = *mail.Subject
	}
	live[key] = target
}

func (s *Service) homePlan(ctx context.Context, home *briefapi.HomeDeals, leads []contacts.HomeLead, noPublication bool) *briefapi.HomePlan {
	if noPublication {
		return &briefapi.HomePlan{Mode: briefapi.HomePlanModeWorking, Items: []briefapi.HomeDecision{}}
	}
	review := home.Review
	if review != nil && review.Coverage == briefapi.HomeReviewCoverageComplete && review.AsOf != nil &&
		review.First == nil && healthyPlanSources(home) && !slices.ContainsFunc(review.Decisions, actionable) {
		return &briefapi.HomePlan{Mode: briefapi.HomePlanModeQuiet, AsOf: review.AsOf, Items: []briefapi.HomeDecision{}}
	}
	live := planTargets(home, leads)
	plan := s.selectPlan(ctx, home, live)
	s.fillMissingLeadNames(ctx, plan.Items, live)
	for i, item := range plan.Items {
		if name := live[item.Obligation].name; item.Headline == nil && name != "" && !strings.HasPrefix(item.Why, name) {
			plan.Items[i].Why = name + " — " + item.Why
			if item.PriorityOnly != nil && *item.PriorityOnly && utf8.RuneCountInString(name) <= 72 {
				plan.Items[i].Headline = &name
			}
		}
	}
	return plan
}

func (s *Service) fillMissingLeadNames(ctx context.Context, items []briefapi.HomeDecision, names targets) {
	var missing []ids.UUID
	for _, item := range items {
		key, lead := strings.CutPrefix(item.Obligation, "lead:")
		if !lead || names[item.Obligation].name != "" || item.Headline != nil {
			continue
		}
		if id, err := ids.Parse(key); err == nil {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 || s.names == nil {
		return
	}
	err := s.degradable(ctx, "home_priority_labels", laneBudget, func(ctx context.Context) error {
		labels, err := s.names.Labels(ctx, string(subjectLead), missing)
		if err != nil {
			return err
		}
		for id, name := range labels {
			names["lead:"+id.String()] = planTarget{true, name}
		}
		return nil
	})
	if err != nil {
		slog.WarnContext(ctx, "Home priority names unavailable", "count", len(missing))
	}
}

// Only a plan with every actionable choice can skip the separate order read.
func projectedPlan(review *briefapi.HomeReview, live targets) (*briefapi.HomePlan, bool) {
	p := &briefapi.HomePlan{Mode: briefapi.HomePlanModeWorking, Items: []briefapi.HomeDecision{}}
	if review == nil {
		return p, false
	}
	p.AsOf = review.AsOf
	if p.AsOf == nil || review.Coverage == briefapi.HomeReviewCoverageUnavailable {
		return p, false
	}
	seen := map[string]bool{}
	first := 0
	for _, d := range review.Decisions {
		if !actionable(d) || seen[d.Obligation] {
			continue
		}
		seen[d.Obligation] = live[d.Obligation].live && strings.TrimSpace(d.Why) != ""
		if !seen[d.Obligation] {
			continue
		}
		if review.First != nil && d.Obligation == *review.First {
			first = len(p.Items)
		}
		p.Items = append(p.Items, d)
	}
	if len(p.Items) == 0 {
		return p, false
	}
	if first > 0 {
		choice := p.Items[first]
		copy(p.Items[1:first+1], p.Items[:first])
		p.Items[0] = choice
	}
	p.Mode = briefapi.HomePlanModePersonal
	if review.Coverage == briefapi.HomeReviewCoveragePending {
		p.Mode = briefapi.HomePlanModeDated
	}
	return p, len(p.Items) == len(seen)
}

func (s *Service) selectPlan(ctx context.Context, home *briefapi.HomeDeals, live targets) *briefapi.HomePlan {
	review := home.Review
	p, complete := projectedPlan(review, live)
	if complete {
		return p
	}
	src, ok := s.homeDeals.(orderSource)
	if !ok {
		return p
	}
	ctx, cancel := context.WithTimeout(ctx, laneBudget)
	defer cancel()
	var order briefapi.HomeReview
	err := s.degradable(ctx, "home_priority_order", laneBudget, func(ctx context.Context) error {
		var err error
		order, err = src.DatedOrder(ctx)
		return err
	})
	if err == nil {
		err = s.degradable(ctx, "home_priority_mail", laneBudget, func(ctx context.Context) error {
			return s.checkMissingMail(ctx, home, order, live)
		})
	} else {
		order = briefapi.HomeReview{}
	}
	if err != nil {
		slog.WarnContext(ctx, "Home order read failed", "reason", "order_unavailable")
		if home.Sections.Deals.State == briefapi.HomeSectionStateStateLoaded {
			home.Sections.Deals = sectionOf(len(home.Deals), nil, []string{"review"}, false)
		}
	}
	return completePlan(p, review, order, live)
}

// The selected target can fall outside the card window. A negative
// decision on a visible row (pause, dormancy) takes precedence.
func completePlan(p *briefapi.HomePlan, review *briefapi.HomeReview, order briefapi.HomeReview, live targets) *briefapi.HomePlan {
	if order.AsOf == nil {
		return p
	}
	same := review != nil && review.Revision != nil && order.Revision != nil && *review.Revision == *order.Revision
	if !same && len(p.Items) > 0 {
		return p
	}
	includeDetachedChoices(order, live)
	// Only the current review can retire a choice in this revision.
	if same {
		p, _ = projectedPlan(review, live)
		if p.Mode == briefapi.HomePlanModeDated {
			restoreChoiceNames(p.Items, order.Decisions)
		}
	} else {
		order.Coverage = briefapi.HomeReviewCoveragePending
		dated, _ := projectedPlan(&order, live)
		if len(dated.Items) > 0 {
			return dated
		}
	}
	if p.AsOf == nil {
		p.AsOf = order.AsOf
	}
	return p
}

// An accessible message alone cannot prove that a reply is still due.
func (s *Service) checkMissingMail(ctx context.Context, home *briefapi.HomeDeals, order briefapi.HomeReview, live targets) error {
	incoming, sent := unresolvedMail(order.Decisions, live)
	var truncated bool
	if incoming && s.waiting != nil {
		cut, err := s.checkIncoming(ctx, home, live)
		if err != nil {
			return err
		}
		truncated = cut
	}
	if sent && s.awaiting != nil {
		cut, err := s.checkSent(ctx, home, live)
		if err != nil {
			return err
		}
		truncated = truncated || cut
	}
	if !truncated {
		return nil
	}
	incoming, sent = unresolvedMail(order.Decisions, live)
	if incoming || sent {
		return errors.New("mail scan ended before the saved choices were verified")
	}
	return nil
}

func healthyPlanSources(home *briefapi.HomeDeals) bool {
	const loaded = briefapi.HomeSectionStateStateLoaded
	return home.Sections.Deals.State == loaded && home.Sections.Leads.State == loaded && home.Sections.OtherWork.State == loaded
}

func includeDetachedChoices(order briefapi.HomeReview, live targets) {
	for _, d := range order.Decisions {
		if _, present := live[d.Obligation]; present || !actionable(d) {
			continue
		}
		kind, _, _ := strings.Cut(d.Obligation, ":")
		switch kind {
		case activityScope, string(subjectLead), subjectDeal:
			live[d.Obligation] = planTarget{live: true}
		}
	}
}

func restoreChoiceNames(items, decisions []briefapi.HomeDecision) {
	named := make(map[string]string, len(decisions))
	for _, choice := range decisions {
		named[choice.Obligation] = choice.Why
	}
	for i, item := range items {
		if why := named[item.Obligation]; strings.HasSuffix(why, " — "+item.Why) {
			items[i].Why = why
		}
	}
}

func (s *Service) checkIncoming(ctx context.Context, home *briefapi.HomeDeals, live targets) (bool, error) {
	actor, ok := principal.Actor(ctx)
	if !ok {
		return false, nil
	}
	rows, cut, err := s.waiting.Unanswered(ctx, home.AsOf, WaitingFor{Owner: &actor.UserID})
	if err != nil {
		return false, err
	}

	for _, r := range rows {
		if r.OwnerID == actor.UserID && !r.BccOnly && !r.AddressedElsewhere && !r.JudgeWithheld && !r.AsksNothing && r.MeetingBookedAt == nil {
			live.addMail("mail:"+r.ActivityID.String(), r.EmailSummary)
		}
	}
	return cut, nil
}

func unresolvedMail(items []briefapi.HomeDecision, live targets) (incoming, sent bool) {
	for _, d := range items {
		if _, known := live[d.Obligation]; !actionable(d) || known {
			continue
		}
		incoming = incoming || strings.HasPrefix(d.Obligation, "mail:")
		sent = sent || strings.HasPrefix(d.Obligation, "sent:")
	}
	return incoming, sent
}

func (s *Service) checkSent(ctx context.Context, home *briefapi.HomeDeals, live targets) (bool, error) {
	rows, cut, err := s.awaiting.ReviewFollowUps(ctx, home.AsOf)
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		live.addMail("sent:"+r.ActivityID.String(), r.EmailSummary)
	}
	return cut, nil
}
