// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// WithHeldAnswers names, on each open question to its holder about who may
// read a conversation, the answers the caller may give. Sharing and keeping
// private are the thread's own audience, which only a mailbox that imported the
// conversation can decide, so the colleague who works a shared mailbox is
// offered the decline alone. Everyone but the holder is offered none.
func WithHeldAnswers(ctx context.Context, tx pgx.Tx, page []crmcontracts.Activity) error {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() || actor.UserID == ids.Nil {
		return nil
	}
	for i := range page {
		row := &page[i]
		if row.SourceSystem == nil || *row.SourceSystem != HolderReviewTaskSource || (row.IsDone != nil && *row.IsDone) ||
			row.SourceActivityId == nil || row.AssigneeId == nil || ids.UUID(*row.AssigneeId) != actor.UserID {
			continue
		}
		answers, err := heldAnswersOf(ctx, tx, *row, actor)
		if err != nil {
			return err
		}
		row.HeldConversationAnswers = &answers
	}
	return nil
}

func heldAnswersOf(ctx context.Context, tx pgx.Tx, row crmcontracts.Activity, actor principal.Principal) ([]crmcontracts.ActivityHeldConversationAnswers, error) {
	answers := []crmcontracts.ActivityHeldConversationAnswers{}
	source := ids.UUID(*row.SourceActivityId)
	_, imported, err := ConversationAnchorTx(ctx, tx, source, actor.UserID)
	if err != nil {
		return nil, err
	}
	if imported && actor.SeatType.CanMutate() && auth.Allows(ctx, "activity", principal.ActionUpdate) {
		answers = append(answers, crmcontracts.ActivityHeldConversationAnswersShare, crmcontracts.ActivityHeldConversationAnswersKeepPrivate)
	}
	deal, found := heldDeal(row)
	if !found || !auth.Allows(ctx, "activity", principal.ActionUpdate) {
		return answers, nil
	}
	switch err := auth.EnsureChangeable(ctx, tx, linkEntityDeal, deal); {
	case err == nil:
		answers = append(answers, crmcontracts.ActivityHeldConversationAnswersNotAboutDeal)
	case !errors.Is(err, apperrors.ErrPermissionDenied) && !errors.Is(err, apperrors.ErrNotFound):
		return nil, err
	}
	return answers, nil
}

func heldDeal(row crmcontracts.Activity) (ids.UUID, bool) {
	if row.Links == nil {
		return ids.Nil, false
	}
	for _, link := range *row.Links {
		if link.EntityType == crmcontracts.ActivityLinkEntityTypeDeal {
			return ids.UUID(link.EntityId), true
		}
	}
	return ids.Nil, false
}
