// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

func changedScheduledContext(ctx context.Context, tx pgx.Tx, in SendEmailInput, anchor ids.UUID, claimed claimedSend) (string, error) {
	if claimed.SentByHand {
		return HeldSentByHand, nil
	}
	replied, err := pursuitPausedByReply(ctx, tx, in, anchor, claimed.RepliesSince)
	if err != nil {
		return "", err
	}
	if replied {
		return HeldRecipientReplied, nil
	}
	return changedScheduledFollowup(ctx, tx, in, claimed.CreatedAt)
}

func changedScheduledFollowup(ctx context.Context, tx pgx.Tx, in SendEmailInput, created time.Time) (string, error) {
	if in.Context != commsauthz.CategoryRequestedFollowup || in.Evidence.ActivityID.IsZero() {
		return "", nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return "", err
	}
	source, err := readActivityContent(ctx, tx, ids.From[ids.ActivityKind](in.Evidence.ActivityID), storekit.LiveOnly)
	if err != nil {
		return "", err
	}
	if reason := changedFollowup(source, created); reason != "" {
		return reason, nil
	}
	return settledAfterScheduling(ctx, tx, in.Evidence.ActivityID, created)
}

// settledAfterScheduling answers HeldFollowupSettled when the request's
// settlement rests on an answer that arrived after the mail was scheduled.
func settledAfterScheduling(ctx context.Context, tx pgx.Tx, request ids.UUID, created time.Time) (string, error) {
	settlement, err := settlementImage(ctx, tx, request)
	if err != nil || settlement == nil {
		return "", err
	}
	verdict, known := settlement[settlementVerdictCol].(string)
	if !known || verdict != RequestSettled {
		return "", nil
	}
	through, known := settlement[settlementThroughCol].(string)
	if !known {
		return "", nil
	}
	answerID, err := ids.Parse(through)
	if err != nil {
		return "", err
	}
	answer, err := readActivityContent(ctx, tx, ids.From[ids.ActivityKind](answerID), storekit.LiveOnly)
	if err != nil {
		return "", err
	}
	if answer.CreatedAt.After(created) {
		return HeldFollowupSettled, nil
	}
	return "", nil
}

func changedFollowup(source commonapi.Activity, created time.Time) string {
	if !source.UpdatedAt.After(created) {
		return ""
	}
	if source.MeetingStatus != nil && *source.MeetingStatus == commonapi.ActivityMeetingStatusCanceled {
		return HeldMeetingCanceled
	}
	if source.Kind == commonapi.ActivityKindTask && source.IsDone != nil && *source.IsDone {
		return HeldFollowupSettled
	}
	return ""
}
