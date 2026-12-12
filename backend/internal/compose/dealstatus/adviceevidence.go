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
	"strings"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// proposalWindow bounds the mail files and the mails read for the sent proposals.
const proposalWindow = 25

// withAdviceEvidence adds the facts to a card. A read that fails leaves them
// out and logs why, because the card stands without them.
func (s *Service) withAdviceEvidence(ctx context.Context, dealID ids.DealID, card crmcontracts.DealStatusCard) crmcontracts.DealStatusCard {
	evidence, err := s.adviceEvidence(ctx, dealID)
	if err != nil {
		slog.WarnContext(ctx, "deal advice evidence could not be read", "deal_id", dealID.String(), "reason", err)
		return card
	}
	card.Evidence = evidence
	return card
}

func (s *Service) adviceEvidence(ctx context.Context, dealID ids.DealID) (*crmcontracts.DealAdviceEvidence, error) {
	var f facts
	err := database.WithSnapshot(ctx, s.pool, func(ctx context.Context) error {
		return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
			all, err := s.currentMoveFacts(ctx, tx, []ids.UUID{dealID.UUID})
			if err != nil {
				return err
			}
			found, visible := all[dealID.UUID]
			if !visible {
				return fmt.Errorf("the deal is not readable")
			}
			f = found
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	out := adviceEvidenceOf(f)
	proposals, err := s.sentProposals(ctx, dealID)
	if err != nil {
		return nil, err
	}
	if len(proposals) > 0 {
		out.Proposals = &proposals
	}
	return &out, nil
}

// adviceEvidenceOf keeps the facts apart: the review the product set, the
// steps a person set or agreed with the buyer, the meetings and the exchange.
func adviceEvidenceOf(f facts) crmcontracts.DealAdviceEvidence {
	var out crmcontracts.DealAdviceEvidence
	if review, ok := openReview(f); ok {
		task := adviceTask(review, crmcontracts.DealAdviceTaskOriginMargince)
		out.Review = &task
	}
	steps := make([]crmcontracts.DealAdviceTask, 0, len(f.openTasks))
	for _, task := range f.openTasks {
		origin := crmcontracts.DealAdviceTaskOriginOwn
		if task.SourceSystem == provenance.CommitmentTaskSource {
			origin = crmcontracts.DealAdviceTaskOriginBuyerAgreed
		}
		steps = append(steps, adviceTask(task, origin))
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
		if last.Direction != nil {
			direction := crmcontracts.DealAdviceExchangeDirection(*last.Direction)
			exchange.Direction = &direction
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

func adviceTask(task activities.OpenTask, origin crmcontracts.DealAdviceTaskOrigin) crmcontracts.DealAdviceTask {
	subject, hasTime := task.Subject, task.DueHasTime
	return crmcontracts.DealAdviceTask{
		TaskId: openapi_types.UUID(task.ID), Subject: &subject, DueAt: task.DueAt, DueHasTime: &hasTime, Origin: origin,
	}
}

// sentProposals lists the PDF files that went out with the seller's own mail
// on this deal. The deal's Files read applies the reader's audience to each
// file, so a file the reader may not see is not listed.
func (s *Service) sentProposals(ctx context.Context, dealID ids.DealID) ([]crmcontracts.DealAdviceProposal, error) {
	category := string(crmcontracts.AttachmentCategoryEmailAttachment)
	limit := proposalWindow
	docs, _, err := s.activities.ListDealDocuments(ctx, dealID.UUID, activities.DealDocumentFilters{Category: &category, Limit: &limit})
	if err != nil {
		return nil, fmt.Errorf("read the deal's mail files: %w", err)
	}
	if len(docs) == 0 {
		return nil, nil
	}
	entityType, mail := "deal", string(crmcontracts.ActivityKindEmail)
	rows, _, err := s.activities.ListActivities(ctx, activities.ListActivitiesInput{
		EntityType: &entityType, EntityID: &dealID.UUID, Kind: &mail, Limit: &limit, FactsOnly: true,
	})
	if err != nil {
		return nil, fmt.Errorf("read the deal's mail: %w", err)
	}
	outbound := map[openapi_types.UUID]bool{}
	for _, row := range rows {
		outbound[row.Id] = row.Direction != nil && *row.Direction == crmcontracts.ActivityDirectionOutbound
	}
	var out []crmcontracts.DealAdviceProposal
	for _, doc := range docs {
		origin := doc.Attachment.Origin
		if doc.Hidden || origin == nil || !outbound[origin.ActivityId] || !isProposalFile(doc.Attachment) {
			continue
		}
		out = append(out, crmcontracts.DealAdviceProposal{
			AttachmentId: doc.Attachment.Id, ActivityId: origin.ActivityId, Filename: doc.Attachment.Filename,
			SentAt: origin.OccurredAt, SentPrecision: origin.OccurredPrecision,
		})
	}
	return out, nil
}

// isProposalFile is a PDF, the form a proposal takes when it goes out by mail.
func isProposalFile(file crmcontracts.Attachment) bool {
	if file.ContentType != nil && strings.EqualFold(*file.ContentType, "application/pdf") {
		return true
	}
	return strings.HasSuffix(strings.ToLower(file.Filename), ".pdf")
}
