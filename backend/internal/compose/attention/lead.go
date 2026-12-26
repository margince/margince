// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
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
	ListLeads(context.Context, contacts.ListLeadsInput) ([]commonapi.Lead, storekit.Page, error)
}

// WithWebsiteLeads supplies form submissions that have no handling task.
func (s *Service) WithWebsiteLeads(store WebsiteLeads) *Service {
	s.websiteLeads = store
	return s
}

// Mail already has a waiting row. A form post is a note, and without a
// handling plan there is no task to put in the queue. Home reads its own leads.
func (s *Service) websiteReplies(ctx context.Context, at time.Time) ([]ranked, bool, *briefapi.WorklistSourceUnavailable) {
	if s.websiteLeads == nil || s.homeAllRows || !auth.ReadGranted(ctx, "lead") {
		return nil, false, nil
	}
	if !auth.ReadGranted(ctx, "activity") {
		return nil, false, &briefapi.WorklistSourceUnavailable{Source: sourceLeadResponse, Reason: briefapi.WorklistSourceUnavailableReasonWithheld}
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
		why := briefapi.WorklistSourceUnavailableReasonFailed
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			why = briefapi.WorklistSourceUnavailableReasonWithheld
		} else {
			slog.Log(ctx, laneFailureLevel(ctx), "website inquiries could not be checked", "error", err)
		}
		return nil, false, &briefapi.WorklistSourceUnavailable{Source: sourceLeadResponse, Reason: why}
	}
	return rows, more, nil
}

func websiteReply(lead commonapi.Lead, at time.Time) ranked {
	title := lead.FullName
	if title == nil || *title == "" {
		title = lead.CompanyName
	}
	item := briefapi.WorklistItem{
		Id: lead.Id.String(), Source: sourceLeadResponse, Category: categoryLeads,
		Level: levelWaiting, Consequence: briefapi.WorklistItemConsequenceBuyerWaits, Title: title, DueAt: lead.SlaDeadlineAt, Detail: lead.AssessmentReason,
		Subject: subjectOf(string(subjectLead), ids.UUID(lead.Id)),
		Because: []briefapi.WorklistReason{}, Actions: []briefapi.WorklistItemActions{briefapi.WorklistItemActions(actionOpen)},
	}
	stampDeadline(&item, item.DueAt, at)
	return ranked{item: item, ownerRef: ownerFromAssignee(lead.OwnerId), occurredAt: lead.CreatedAt, deadlineAt: deadlineOf(item.DueAt)}
}

func websiteInquiry(item briefapi.WorklistItem) bool {
	return item.Source == sourceLeadResponse || item.Source == sourceTask && item.Kind != nil && *item.Kind == provenance.WebsiteInquirySource
}

func leadEngagement(d homereview.Decision) *commonapi.LeadEngagement {
	value := commonapi.LeadEngagement(d.Engagement)
	if value.Valid() {
		return &value
	}
	return nil
}

// Keep the history for validation. On a card it often repeats the reason verbatim.
func leadAdviceText(d homereview.Decision) string {
	if strings.TrimSpace(d.NextStep) == "" || strings.TrimSpace(d.Why) == "" {
		return d.LeadReason()
	}
	if strings.EqualFold(strings.TrimSpace(d.Why), strings.TrimSpace(d.NextStep)) {
		return strings.TrimSpace(d.NextStep)
	}
	d.Happened = ""
	return d.LeadReason()
}

// ApplyLeadAdvice keeps a pitch visible without asking its owner to reply.
func ApplyLeadAdvice(lead *commonapi.Lead, d homereview.Decision) {
	if d.PriorityOnly {
		return
	}
	lead.LeadEngagement = leadEngagement(d)
	if reason := leadAdviceText(d); reason != "" {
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
	return contacts.LeadNotice(commonapi.LeadAssessmentStatus(lead.AssessmentStatus)) ||
		asOf != nil && lead.LastCaptureAt != nil && lead.LastCaptureAt.After(*asOf)
}

func reviewDefersLead(lead contacts.HomeLead, d briefapi.HomeDecision, coverage briefapi.HomeReviewCoverage) bool {
	nonSales := outsideSales(d.LeadIntent)
	if coverage == briefapi.HomeReviewCoveragePending || lead.OwesReply && !nonSales {
		return false
	}
	return d.Action == briefapi.HomeDecisionActionSkip || d.Action == briefapi.HomeDecisionActionWait ||
		d.Action == briefapi.HomeDecisionActionRoutine && nonSales
}
