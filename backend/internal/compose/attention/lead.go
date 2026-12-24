// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"errors"
	"log/slog"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

const (
	sourceLeadResponse = "lead_response"
	categoryLeads      = "leads"
)

// WebsiteLeads reads the same scoped queue and personal review as Leads.
type WebsiteLeads interface {
	ListLeads(context.Context, contacts.ListLeadsInput) ([]crmcontracts.Lead, storekit.Page, error)
}

// WithWebsiteLeads supplies form submissions that have no handling task.
func (s *Service) WithWebsiteLeads(store WebsiteLeads) *Service {
	s.websiteLeads = store
	return s
}

// Mail already has a waiting row. A form post is a note, and without a
// handling plan there is no task to put in the queue. Home reads its own leads.
func (s *Service) websiteReplies(ctx context.Context, at time.Time) ([]ranked, bool, *crmcontracts.WorklistSourceUnavailable) {
	if s.websiteLeads == nil || s.homeAllRows || !auth.ReadGranted(ctx, "lead") {
		return nil, false, nil
	}
	if !auth.ReadGranted(ctx, "activity") {
		return nil, false, &crmcontracts.WorklistSourceUnavailable{Source: sourceLeadResponse, Reason: crmcontracts.WorklistSourceUnavailableReasonWithheld}
	}
	in := contacts.ListLeadsInput{UnplannedWebsiteReply: true, Limit: new(worklistMaxPage)}
	switch s.taskScope {
	case TasksMine:
		in.OwnerID = new(ids.From[ids.UserKind](readerOf(ctx)))
		in.OrOfferedToOwner = auth.Allows(ctx, "lead", principal.ActionUpdate)
	case TasksUnassigned:
		in.Unassigned = new(true)
	case TasksOwnedBy:
		in.OwnerID = new(ids.From[ids.UserKind](s.taskOwner))
	}
	var rows []ranked
	var more bool
	err := s.degradable(ctx, sourceLeadResponse, laneBudget, func(ctx context.Context) error {
		leads, page, err := s.websiteLeads.ListLeads(ctx, in)
		if err != nil {
			return err
		}
		more = page.HasMore
		for i, lead := range leads {
			if lead.ReplyDue != nil && *lead.ReplyDue {
				row := websiteReply(lead, at)
				if s.taskScope == TasksMine {
					row.leadPosition = i + 1
					row.offeredToReader = lead.OwnerId == nil
				}
				rows = append(rows, row)
			}
		}
		return nil
	})
	if err != nil {
		why := crmcontracts.WorklistSourceUnavailableReasonFailed
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			why = crmcontracts.WorklistSourceUnavailableReasonWithheld
		} else {
			slog.Log(ctx, laneFailureLevel(ctx), "website inquiries could not be checked", "error", err)
		}
		return nil, false, &crmcontracts.WorklistSourceUnavailable{Source: sourceLeadResponse, Reason: why}
	}
	return rows, more, nil
}

func websiteReply(lead crmcontracts.Lead, at time.Time) ranked {
	title := lead.FullName
	if title == nil || *title == "" {
		title = lead.CompanyName
	}
	item := crmcontracts.WorklistItem{
		Id: lead.Id.String(), Source: sourceLeadResponse, Category: categoryLeads,
		Level: levelWaiting, Consequence: crmcontracts.WorklistItemConsequenceBuyerWaits, Title: title, DueAt: lead.SlaDeadlineAt, Detail: lead.AssessmentReason,
		Subject: subjectOf(string(subjectLead), ids.UUID(lead.Id)),
		Because: []crmcontracts.WorklistReason{}, Actions: []crmcontracts.WorklistItemActions{crmcontracts.WorklistItemActions(actionOpen)},
	}
	stampDeadline(&item, item.DueAt, at)
	return ranked{item: item, ownerRef: ownerFromAssignee(lead.OwnerId), occurredAt: lead.CreatedAt, deadlineAt: deadlineOf(item.DueAt)}
}

func websiteInquiry(item crmcontracts.WorklistItem) bool {
	return item.Source == sourceLeadResponse || item.Source == sourceTask && item.Kind != nil && *item.Kind == provenance.WebsiteInquirySource
}

func leadEngagement(d homereview.Decision) *crmcontracts.LeadEngagement {
	value := crmcontracts.LeadEngagement(d.Engagement)
	if value.Valid() {
		return &value
	}
	return nil
}

// ApplyLeadAdvice keeps a pitch visible without asking its owner to reply.
func ApplyLeadAdvice(lead *crmcontracts.Lead, d homereview.Decision) {
	lead.LeadEngagement = leadEngagement(d)
	if reason := d.LeadReason(); reason != "" {
		lead.AssessmentReason = &reason
	}
	lead.LeadIntent, lead.SuggestDeal = LeadAdvice(d)
	if outsideSales(lead.LeadIntent) {
		lead.ReplyDue = new(false)
	}
	if lead.Email == nil || lead.QualifiedDealId != nil || !contacts.LeadStatus(lead.Status).Open() {
		lead.SuggestDeal = nil
	}
}

func leadDecisionExpired(lead contacts.HomeLead, asOf *time.Time) bool {
	return contacts.LeadNotice(crmcontracts.LeadAssessmentStatus(lead.AssessmentStatus)) ||
		asOf != nil && lead.LastCaptureAt != nil && lead.LastCaptureAt.After(*asOf)
}

func reviewDefersLead(lead contacts.HomeLead, d crmcontracts.HomeDecision, coverage crmcontracts.HomeReviewCoverage) bool {
	nonSales := outsideSales(d.LeadIntent)
	if coverage == crmcontracts.HomeReviewCoveragePending || lead.OwesReply && !nonSales {
		return false
	}
	return d.Action == crmcontracts.HomeDecisionActionSkip || d.Action == crmcontracts.HomeDecisionActionWait ||
		d.Action == crmcontracts.HomeDecisionActionRoutine && nonSales
}
