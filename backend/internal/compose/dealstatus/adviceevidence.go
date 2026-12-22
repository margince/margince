// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// The facts the advice and the deal overview state side by side. Each is read
// from the owning record under the reader's own scope. None is cached with the
// written card, so a task filed a minute ago shows at once.

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/dealscout"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// proposalWindow is how many sent proposals the card lists. The files are read
// proposalPageSize at a time.
const (
	proposalWindow   = 25
	proposalPageSize = 100
)

// Keep the evidence on the same authorised snapshot as the card. Its
// proposals come from a separate read and can fail independently.
func (s *Service) withAdviceEvidence(ctx context.Context, dealID ids.DealID, f facts, card crmcontracts.DealStatusCard) crmcontracts.DealStatusCard {
	evidence := adviceEvidenceOf(f, viewerOf(ctx))
	proposals, err := s.sentProposals(ctx, dealID)
	if err != nil {
		slog.WarnContext(ctx, "deal proposal evidence could not be read", "deal_id", dealID.String(), "reason", err)
	} else if len(proposals) > 0 {
		evidence.Proposals = &proposals
	}
	card.Evidence = &evidence
	return card
}

// adviceEvidenceOf keeps the facts apart: the review the product set, the
// steps a colleague set or agreed with the buyer, the meetings and the exchange.
func adviceEvidenceOf(f facts, viewer ids.UUID) crmcontracts.DealAdviceEvidence {
	var out crmcontracts.DealAdviceEvidence
	if review, ok := openReview(f); ok {
		task := adviceTask(review, crmcontracts.DealAdviceTaskOriginMargince, viewer)
		out.Review = &task
	}
	steps := make([]crmcontracts.DealAdviceTask, 0, len(f.openTasks))
	for _, task := range f.openTasks {
		origin := crmcontracts.DealAdviceTaskOriginOwn
		if task.SourceSystem == provenance.CommitmentTaskSource {
			origin = crmcontracts.DealAdviceTaskOriginBuyerAgreed
		}
		steps = append(steps, adviceTask(task, origin, viewer))
	}
	if len(steps) > 0 {
		out.NextSteps = &steps
	}
	if m := f.nextMeeting; m != nil {
		subject := m.Subject
		out.NextMeeting = &crmcontracts.DealAdviceMeeting{
			ActivityId: openapi_types.UUID(m.ID), Subject: &subject, At: m.StartsAt,
			AtPrecision: crmcontracts.OccurredPrecision(precisionOf(m.Precision)),
		}
	}
	if held := f.lastHeld; held != nil {
		filed := held.CreatedAt
		out.LastHeldMeeting = &crmcontracts.DealAdviceMeeting{
			ActivityId: held.Id, Subject: held.Subject, At: held.OccurredAt,
			AtPrecision: held.OccurredPrecision, FiledAt: &filed,
		}
	}
	if last := f.lastExchange; last != nil {
		exchange := crmcontracts.DealAdviceExchange{
			ActivityId: last.Id, Kind: string(last.Kind), At: last.OccurredAt, AtPrecision: last.OccurredPrecision,
		}
		if ours, known := activities.WroteItOurSide(*last); known {
			side := crmcontracts.DealAdviceExchangeWrittenByTheirs
			if ours {
				side = crmcontracts.DealAdviceExchangeWrittenByOurs
			}
			exchange.WrittenBy = &side
		}
		out.LastExchange = &exchange
	}
	return out
}

func precisionOf(stored string) string {
	if stored == "" {
		return string(crmcontracts.OccurredPrecisionOccurredPrecisionInstant)
	}
	return stored
}

// viewerOf is the user the evidence is read for, or the zero id.
func viewerOf(ctx context.Context) ids.UUID {
	if p, ok := principal.Actor(ctx); ok {
		return p.UserID
	}
	return ids.UUID{}
}

// adviceTask names who holds the task, so a step another seat set is never
// shown as the reader's own.
func adviceTask(task activities.OpenTask, origin crmcontracts.DealAdviceTaskOrigin, viewer ids.UUID) crmcontracts.DealAdviceTask {
	subject, hasTime := task.Subject, task.DueHasTime
	out := crmcontracts.DealAdviceTask{
		TaskId: openapi_types.UUID(task.ID), Subject: &subject, DueAt: task.DueAt, DueHasTime: &hasTime, DueIntent: task.DueIntent, Origin: origin,
	}
	if task.AssigneeID != nil {
		mine := *task.AssigneeID == viewer
		out.AssignedToYou = &mine
		if !mine && task.AssigneeName != "" {
			name := task.AssigneeName
			out.AssigneeName = &name
		}
	}
	return out
}

// sentProposals lists the files our side emailed that read as a proposal: marked
// Proposal/Offer, or still marked Email attachment with a name that says so.
// The query keeps only files of mails our side wrote, so no page of newer files
// can push a sent proposal out. Newest sent comes first.
func (s *Service) sentProposals(ctx context.Context, dealID ids.DealID) ([]crmcontracts.DealAdviceProposal, error) {
	var out []crmcontracts.DealAdviceProposal
	var cursor *string
	limit := proposalPageSize
	for {
		docs, page, err := s.activities.ListDealDocuments(ctx, dealID.UUID, activities.DealDocumentFilters{
			OfferName: dealscout.OfferDocumentSQL, Cursor: cursor, Limit: &limit,
		})
		if err != nil {
			return nil, fmt.Errorf("read the deal's offer files: %w", err)
		}
		for _, doc := range docs {
			if origin := doc.Attachment.Origin; origin != nil {
				out = append(out, crmcontracts.DealAdviceProposal{
					AttachmentId: doc.Attachment.Id, ActivityId: origin.ActivityId, Filename: doc.Attachment.Filename,
					SentAt: origin.OccurredAt, SentPrecision: origin.OccurredPrecision,
				})
			}
		}
		if !page.HasMore {
			break
		}
		cursor = &page.NextCursor
	}
	slices.SortStableFunc(out, func(a, b crmcontracts.DealAdviceProposal) int { return b.SentAt.Compare(a.SentAt) })
	if len(out) > proposalWindow {
		out = out[:proposalWindow]
	}
	return out, nil
}
