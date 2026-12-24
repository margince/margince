// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// WithHeldAnswers names the answers the caller may give to each open question
// to its holder about who may read a conversation. Sharing and keeping private
// set the thread's own audience. Only a mailbox that imported the conversation
// can decide that, so a shared mailbox's colleague is offered the decline alone.
// Everyone but the holder is offered none.
func WithHeldAnswers(ctx context.Context, tx pgx.Tx, page []commonapi.Activity) error {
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

func heldAnswersOf(ctx context.Context, tx pgx.Tx, row commonapi.Activity, actor principal.Principal) ([]commonapi.ActivityHeldConversationAnswers, error) {
	answers := []commonapi.ActivityHeldConversationAnswers{}
	source := ids.UUID(*row.SourceActivityId)
	_, imported, err := ConversationAnchorTx(ctx, tx, source, actor.UserID)
	if err != nil {
		return nil, err
	}
	if imported && actor.SeatType.CanMutate() && auth.Allows(ctx, "activity", principal.ActionUpdate) {
		answers = append(answers, commonapi.ActivityHeldConversationAnswersShare, commonapi.ActivityHeldConversationAnswersKeepPrivate)
	}
	deal, found := heldDeal(row)
	if !found || !auth.Allows(ctx, "activity", principal.ActionUpdate) {
		return answers, nil
	}
	switch err := auth.EnsureChangeable(ctx, tx, linkEntityDeal, deal); {
	case err == nil:
		answers = append(answers, commonapi.ActivityHeldConversationAnswersNotAboutDeal)
	case !errors.Is(err, apperrors.ErrPermissionDenied) && !errors.Is(err, apperrors.ErrNotFound):
		return nil, err
	}
	return answers, nil
}

func heldDeal(row commonapi.Activity) (ids.UUID, bool) {
	if row.Links == nil {
		return ids.Nil, false
	}
	for _, link := range *row.Links {
		if link.EntityType == commonapi.ActivityLinkEntityTypeDeal {
			return ids.UUID(link.EntityId), true
		}
	}
	return ids.Nil, false
}
