// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// The facts the advice and the deal overview state side by side. Each is read
// from the owning record under the reader's own scope. None is cached with the
// written card, so a task filed a minute ago shows at once.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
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
				return errors.New("the deal is not readable")
			}
			f = found
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	out := adviceEvidenceOf(f, viewerOf(ctx))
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

// sentProposals lists the files filed as an offer that went out on the
// seller's own mail. The category is the seller's own statement that the file
// is a proposal, so an ordinary outbound PDF such as an invoice is not one.
// The deal's Files read applies the reader's audience to each file. Newest
// sent comes first.
func (s *Service) sentProposals(ctx context.Context, dealID ids.DealID) ([]crmcontracts.DealAdviceProposal, error) {
	category := string(crmcontracts.AttachmentCategoryOffer)
	limit := proposalWindow
	docs, _, err := s.activities.ListDealDocuments(ctx, dealID.UUID, activities.DealDocumentFilters{Category: &category, Limit: &limit})
	if err != nil {
		return nil, fmt.Errorf("read the deal's offer files: %w", err)
	}
	if len(docs) == 0 {
		return nil, nil
	}
	entityType, mail := linkDeal, string(crmcontracts.ActivityKindEmail)
	rows, _, err := s.activities.ListActivities(ctx, activities.ListActivitiesInput{
		EntityType: &entityType, EntityID: &dealID.UUID, Kind: &mail, Limit: &limit, FactsOnly: true,
	})
	if err != nil {
		return nil, fmt.Errorf("read the deal's mail: %w", err)
	}
	outbound := map[openapi_types.UUID]bool{}
	for _, row := range rows {
		ours, known := activities.WroteItOurSide(row)
		outbound[row.Id] = ours && known
	}
	var out []crmcontracts.DealAdviceProposal
	for _, doc := range docs {
		origin := doc.Attachment.Origin
		if doc.Hidden || origin == nil || !outbound[origin.ActivityId] {
			continue
		}
		out = append(out, crmcontracts.DealAdviceProposal{
			AttachmentId: doc.Attachment.Id, ActivityId: origin.ActivityId, Filename: doc.Attachment.Filename,
			SentAt: origin.OccurredAt, SentPrecision: origin.OccurredPrecision,
		})
	}
	slices.SortStableFunc(out, func(a, b crmcontracts.DealAdviceProposal) int { return b.SentAt.Compare(a.SentAt) })
	return out, nil
}
