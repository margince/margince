// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type orderSource interface {
	DatedOrder(context.Context) (crmcontracts.HomeReview, error)
}

// The usual read batches a review with deal facts. A failed deal lane
// must not make a successful personal read impossible.
func (s *Service) independentReview(ctx context.Context) *crmcontracts.HomeReview {
	src, ok := s.homeDeals.(personalReviewSource)
	if !ok {
		return nil
	}
	var review crmcontracts.HomeReview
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

// A live obligation may be outside the tile window. Only a checked
// target can be promoted to an independent link.
func planTargets(home *crmcontracts.HomeDeals, leads []contacts.HomeLead) map[string]bool {
	live := map[string]bool{}
	for _, deal := range home.Deals {
		live["deal:"+deal.Id.String()] = deal.PauseEndsAt == nil && (deal.State != crmcontracts.HomeDealRowStateScheduled || deal.PrivateCheck != nil && *deal.PrivateCheck)
		if deal.Action != nil && deal.Action.TaskId != nil {
			live["activity:"+deal.Action.TaskId.String()] = true
		}
	}
	for _, lead := range leads {
		live["lead:"+lead.ID.String()] = lead.AssessmentStatus != "dormant" && contacts.LeadStatus(lead.Status).Open()
	}
	for _, item := range home.OtherWork {
		switch item.Source {
		case sourceTask:
			live["activity:"+item.Id] = true
		case sourceWaiting:
			live["mail:"+item.Id] = true
		case sourceAwaitingReply:
			live["sent:"+item.Id] = true
		}
	}
	return live
}

func planItems(review *crmcontracts.HomeReview, live map[string]bool) []crmcontracts.HomeDecision {
	items := []crmcontracts.HomeDecision{}
	if review == nil || review.AsOf == nil || review.Coverage == crmcontracts.HomeReviewCoverageUnavailable {
		return items
	}
	seen := map[string]bool{}
	for _, d := range review.Decisions {
		if !actionable(d) || strings.TrimSpace(d.Why) == "" || !live[d.Obligation] || seen[d.Obligation] {
			continue
		}
		seen[d.Obligation] = true
		items = append(items, d)
	}
	if review.First != nil {
		i := slices.IndexFunc(items, func(d crmcontracts.HomeDecision) bool { return d.Obligation == *review.First })
		if i > 0 {
			first := items[i]
			copy(items[1:i+1], items[:i])
			items[0] = first
		}
	}
	return items
}

func (s *Service) homePlan(ctx context.Context, home *crmcontracts.HomeDeals, leads []contacts.HomeLead, noPublication bool) *crmcontracts.HomePlan {
	if noPublication {
		return &crmcontracts.HomePlan{Mode: crmcontracts.HomePlanModeWorking, Items: []crmcontracts.HomeDecision{}}
	}
	plan := s.selectPlan(ctx, home, leads)
	if plan.Mode == crmcontracts.HomePlanModeDated {
		names := make(map[string]string, len(leads))
		nameDealActions(home.Deals, names)
		nameWorkItems(home.OtherWork, names)
		for _, lead := range leads {
			names["lead:"+lead.ID.String()] = lead.Name
		}
		s.fillMissingLeadNames(ctx, plan.Items, names)
		for i, item := range plan.Items {
			if name := names[item.Obligation]; item.Headline == nil && name != "" && !strings.HasPrefix(item.Why, name) {
				plan.Items[i].Why = name + " — " + item.Why
			}
		}
	}
	return plan
}

func (s *Service) fillMissingLeadNames(ctx context.Context, items []crmcontracts.HomeDecision, names map[string]string) {
	var missing []ids.UUID
	for _, item := range items {
		key, lead := strings.CutPrefix(item.Obligation, "lead:")
		if _, known := names[item.Obligation]; !lead || known || item.Headline != nil {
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
			names["lead:"+id.String()] = name
		}
		return nil
	})
	if err != nil {
		slog.WarnContext(ctx, "Home priority names unavailable", "count", len(missing))
	}
}

func nameChoice(items []crmcontracts.HomeDecision, key, name string) {
	for i, d := range items {
		if d.Obligation == key && d.Why != "" {
			items[i].Why = name + " — " + d.Why
			return
		}
	}
}

func (s *Service) selectPlan(ctx context.Context, home *crmcontracts.HomeDeals, leads []contacts.HomeLead) *crmcontracts.HomePlan {
	review := home.Review
	live := planTargets(home, leads)
	p := &crmcontracts.HomePlan{Mode: crmcontracts.HomePlanModeWorking, Items: planItems(review, live)}
	if review != nil {
		p.AsOf = review.AsOf
		if len(p.Items) > 0 {
			p.Mode = crmcontracts.HomePlanModePersonal
			if review.Coverage == crmcontracts.HomeReviewCoveragePending {
				p.Mode = crmcontracts.HomePlanModeDated
			}
		}
		if review.Coverage == crmcontracts.HomeReviewCoverageComplete && review.AsOf != nil && review.First == nil && len(ReviewedRanks(review)) == 0 && healthyPlanSources(home) {
			p.Mode = crmcontracts.HomePlanModeQuiet
			return p
		}
	}
	if len(p.Items) > 0 && len(p.Items) == len(ReviewedRanks(review)) {
		return p
	}
	src, ok := s.homeDeals.(orderSource)
	if !ok {
		return p
	}
	ctx, cancel := context.WithTimeout(ctx, laneBudget)
	defer cancel()
	var order crmcontracts.HomeReview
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
		order = crmcontracts.HomeReview{}
	}
	if err != nil {
		slog.WarnContext(ctx, "Home order read failed", "reason", "order_unavailable")
		if home.Sections.Deals.State == crmcontracts.HomeSectionStateStateLoaded {
			home.Sections.Deals = sectionOf(len(home.Deals), nil, []string{"review"}, false)
		}
	}
	return completePlan(p, review, order, live)
}

// The selected target can fall outside the card window. A negative
// decision on a visible row (pause, dormancy) takes precedence.
func completePlan(p *crmcontracts.HomePlan, review *crmcontracts.HomeReview, order crmcontracts.HomeReview, live map[string]bool) *crmcontracts.HomePlan {
	if order.AsOf == nil {
		return p
	}
	same := review != nil && review.Revision != nil && order.Revision != nil && *review.Revision == *order.Revision
	if !same && len(p.Items) > 0 {
		return p
	}
	if p.AsOf == nil {
		p.AsOf = order.AsOf
	}
	includeDetachedChoices(order, live)
	if same {
		// Reconciliation may already have retired the entire publication.
		// Its earlier order must never undo that decision.
		p.Items = planItems(review, live)
		if review.Coverage == crmcontracts.HomeReviewCoveragePending {
			restoreChoiceNames(p.Items, order.Decisions)
		}
		if len(p.Items) > 0 {
			p.Mode = crmcontracts.HomePlanModePersonal
			if review.Coverage == crmcontracts.HomeReviewCoveragePending {
				p.Mode = crmcontracts.HomePlanModeDated
			}
		}
		return p
	}
	items := planItems(&order, live)
	if len(items) > 0 {
		return &crmcontracts.HomePlan{Mode: crmcontracts.HomePlanModeDated, AsOf: order.AsOf, Items: items}
	}
	return p
}

// An accessible message alone cannot prove that a reply is still due.
func (s *Service) checkMissingMail(ctx context.Context, home *crmcontracts.HomeDeals, order crmcontracts.HomeReview, live map[string]bool) error {
	incoming, sent := unresolvedMail(order.Decisions, live)
	var truncated bool
	if incoming && s.waiting != nil {
		cut, err := s.checkIncoming(ctx, home, order, live)
		if err != nil {
			return err
		}
		truncated = cut
	}
	if sent && s.awaiting != nil {
		cut, err := s.checkSent(ctx, home, order, live)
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

func healthyPlanSources(home *crmcontracts.HomeDeals) bool {
	const loaded = crmcontracts.HomeSectionStateStateLoaded
	return home.Sections.Deals.State == loaded && home.Sections.Leads.State == loaded && home.Sections.OtherWork.State == loaded
}

func nameDealActions(deals []crmcontracts.HomeDealRow, names map[string]string) {
	for _, deal := range deals {
		names["deal:"+deal.Id.String()] = deal.Name
		if action := deal.Action; action != nil && action.TaskId != nil {
			title := deal.Name
			if action.TaskSubject != nil && *action.TaskSubject != "" {
				title = *action.TaskSubject
			}
			names["activity:"+action.TaskId.String()] = title
		}
	}
}

func nameWorkItems(rows []crmcontracts.WorklistItem, names map[string]string) {
	for _, row := range rows {
		switch row.Source {
		case sourceTask:
			if row.Title != nil {
				names["activity:"+row.Id] = *row.Title
			}
		case sourceWaiting, sourceAwaitingReply:
			if mail := row.EmailSummary; mail != nil && mail.Subject != nil && mail.DisplayStatus != crmcontracts.EmailAccessStatusWithheld {
				key := "mail:"
				if row.Source == sourceAwaitingReply {
					key = "sent:"
				}
				names[key+row.Id] = *mail.Subject
			}
		}
	}
}

func includeDetachedChoices(order crmcontracts.HomeReview, live map[string]bool) {
	for _, d := range order.Decisions {
		if _, present := live[d.Obligation]; present || !actionable(d) {
			continue
		}
		kind, _, _ := strings.Cut(d.Obligation, ":")
		switch kind {
		case activityScope, string(subjectLead), subjectDeal:
			live[d.Obligation] = true
		}
	}
}

func restoreChoiceNames(items, decisions []crmcontracts.HomeDecision) {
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

func (s *Service) checkIncoming(ctx context.Context, home *crmcontracts.HomeDeals, order crmcontracts.HomeReview, live map[string]bool) (bool, error) {
	actor, ok := principal.Actor(ctx)
	if !ok {
		return false, nil
	}
	rows, cut, err := s.waiting.Unanswered(ctx, home.AsOf, WaitingFor{Owner: &actor.UserID})
	if err != nil {
		return false, err
	}

	for _, r := range rows {
		if r.OwnerID == actor.UserID && !r.BccOnly && !r.AddressedElsewhere && !r.JudgeWithheld && !r.AsksNothing && r.MeetingBookedAt == nil && r.EmailSummary != nil && r.EmailSummary.DisplayStatus != crmcontracts.EmailAccessStatusWithheld {
			key := "mail:" + r.ActivityID.String()
			live[key] = true
			if subject := r.EmailSummary.Subject; subject != nil && *subject != "" {
				nameChoice(order.Decisions, key, *subject)
			}
		}
	}
	return cut, nil
}

func unresolvedMail(items []crmcontracts.HomeDecision, live map[string]bool) (incoming, sent bool) {
	for _, d := range items {
		if !actionable(d) || live[d.Obligation] {
			continue
		}
		incoming = incoming || strings.HasPrefix(d.Obligation, "mail:")
		sent = sent || strings.HasPrefix(d.Obligation, "sent:")
	}
	return incoming, sent
}

func (s *Service) checkSent(ctx context.Context, home *crmcontracts.HomeDeals, order crmcontracts.HomeReview, live map[string]bool) (bool, error) {
	rows, cut, err := s.awaiting.ReviewFollowUps(ctx, home.AsOf)
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		if r.EmailSummary != nil && r.EmailSummary.DisplayStatus != crmcontracts.EmailAccessStatusWithheld {
			key := "sent:" + r.ActivityID.String()
			live[key] = true
			if subject := r.EmailSummary.Subject; subject != nil && *subject != "" {
				nameChoice(order.Decisions, key, *subject)
			}
		}
	}
	return cut, nil
}
