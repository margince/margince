// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ReviewSchedule applies only to the signed-in reader. A separate manual refresh
// or a change in the underlying evidence still follows the ordinary review policy.
type ReviewSchedule struct {
	sellerday.ReviewTime
	Revision  ids.UUID
	reader    ids.UUID
	requested string
}

// PreviewReviewTime reports a possible check without scheduling work.
func (s HomeLayouts) PreviewReviewTime(ctx context.Context, at time.Time, request string) (ReviewSchedule, error) {
	return s.reviewSchedule(ctx, at, request, nil)
}

// ConfirmReviewTime rejects changes to the reader’s policy or daily slot.
func (s HomeLayouts) ConfirmReviewTime(ctx context.Context, at time.Time, expected ReviewSchedule) (ReviewSchedule, error) {
	return s.reviewSchedule(ctx, at, expected.requested, &expected)
}

func (s HomeLayouts) reviewSchedule(ctx context.Context, at time.Time, request string, expected *ReviewSchedule) (ReviewSchedule, error) {
	var preview ReviewSchedule
	err := s.withReader(ctx, func(live context.Context, tx pgx.Tx, user ids.UUID) error {
		impact, err := sellerday.ReviewTimeTx(live, tx, at, request)
		if err != nil {
			return err
		}
		revision, saved, err := loadOverrides(live, tx, user)
		if err != nil {
			return err
		}
		if impact.Before == "unavailable" && request != "" {
			return apperrors.ErrConflict
		}
		preview = ReviewSchedule{ReviewTime: impact, Revision: revision, reader: user, requested: request}
		if expected == nil {
			return nil
		}
		checked := *expected
		checked.Next = preview.Next
		if checked != preview {
			return apperrors.ErrConflict
		}
		if request == "" {
			delete(saved, sellerday.ReviewTimeKey)
		} else {
			raw, err := json.Marshal(savedHomeValue{Version: 1, Value: request})
			if err != nil {
				return err
			}
			saved[sellerday.ReviewTimeKey] = raw
		}
		preview.Revision, err = storeOverrides(live, tx, user, revision, saved)
		return err
	})
	if err != nil {
		return ReviewSchedule{}, err
	}
	return preview, nil
}
