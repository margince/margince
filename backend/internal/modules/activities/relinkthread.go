// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RelinkThread applies one relink to every non-archived activity of anchor's
// correspondence (SameCorrespondenceSQL) that the caller may write. A row the
// caller cannot see or cannot write is LEFT, not refused. The caller never named
// it, so there is nothing to hide and no 403 to answer. The count says how many moved.
func (s *Store) RelinkThread(ctx context.Context, anchor ids.ActivityID, in RelinkActivityInput) (RelinkBatchResult, error) {
	in.answers = in.EntityType == linkEntityDeal
	if anchor.IsZero() {
		return RelinkBatchResult{}, httperr.Validation("activity_id", codeRequired,
			"activity_id names a message of the conversation to move; it cannot be blank")
	}
	if err := refuseBatchPin(in); err != nil {
		return RelinkBatchResult{}, err
	}
	column, err := admitRelink(ctx, in)
	if err != nil {
		return RelinkBatchResult{}, err
	}
	var out RelinkBatchResult
	err = s.txRetryingLockCycles(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if _, err := readActivity(ctx, tx, anchor, storekit.LiveOnly); err != nil {
			return err
		}
		domain, err := s.correspondenceDomainTx(ctx, tx, anchor.UUID)
		if err != nil {
			return err
		}
		members, err := liveConversationMembers(ctx, tx, anchor, domain, in.EntityType)
		if err != nil {
			return err
		}
		if len(members) > maxBulkRelink {
			return httperr.Validation("activity_id", "out_of_range", fmt.Sprintf(
				"this conversation has %d messages to move, more than %d in one move; move the messages one at a time instead",
				len(members), maxBulkRelink))
		}
		conversation := make([]ids.UUID, 0, len(members))
		for _, id := range members {
			conversation = append(conversation, id.UUID)
		}
		project, err := lockRelinkReach(ctx, tx, in, conversation...)
		if err != nil {
			return err
		}
		// ATTACH, as the single-row relink is: every activity this moves lands
		// on the target record, which its readers then see.
		if err := auth.EnsureAttachTarget(ctx, tx, in.EntityType, in.EntityID); err != nil {
			return err
		}
		if err := lockBeforeRows(ctx, tx, in, conversation...); err != nil {
			return err
		}
		out.Relinked, err = s.moveConversationMembers(ctx, tx, members, in, column, project)
		return err
	})
	return out, err
}

// moveConversationMembers relinks each member the caller may write and counts
// the rows written; a member it cannot see or write is skipped, never refused.
func (s *Store) moveConversationMembers(ctx context.Context, tx pgx.Tx, members []ids.ActivityID, in RelinkActivityInput, column string, project ids.UUID) (int, error) {
	moved := 0
	for _, id := range members {
		written, _, err := relinkActivityRow(ctx, tx, id, in, column)
		switch {
		case errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived), errors.Is(err, apperrors.ErrPermissionDenied):
			continue
		case err != nil:
			return moved, err
		case written:
			moved++
			if err := s.answerOnDealFiling(ctx, tx, id, in, project); err != nil {
				return moved, err
			}
		}
	}
	return moved, nil
}

// liveConversationMembers enumerates the anchor and the live rows of its
// correspondence in id order. Two concurrent moves of one conversation then lock
// rows in the same sequence. The per-row write check decides which of them move.
// A chat is one thread forever, so its message already filed on a record of
// entityType the anchor is not filed on stays there.
func liveConversationMembers(ctx context.Context, tx pgx.Tx, anchor ids.ActivityID, domain, entityType string) ([]ids.ActivityID, error) {
	rows, err := tx.Query(ctx, `SELECT a.id FROM activity a, activity anchor
		 WHERE anchor.id = $1 AND a.archived_at IS NULL AND a.restricted_at IS NULL
		   AND (a.id = anchor.id OR (`+SameCorrespondenceSQL("a", "anchor", "$2::text", "")+`
		   AND NOT (anchor.channel_provider IS NOT NULL AND `+filedElsewhereSQL("a", "anchor", "$3::text")+`)))
		 ORDER BY a.id`, anchor, domain, entityType)
	if err != nil {
		return nil, fmt.Errorf("enumerate conversation: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ids.ActivityID, error) {
		var id ids.ActivityID
		err := r.Scan(&id)
		return id, err
	})
}

// filedElsewhereSQL holds when row carries a link of entityType to a record
// anchor carries no link of that type to.
func filedElsewhereSQL(row, anchor, entityType string) string {
	return `EXISTS (SELECT 1 FROM activity_link other WHERE other.activity_id = ` + row + `.id AND other.entity_type = ` + entityType + `
		 AND NOT EXISTS (SELECT 1 FROM activity_link mine WHERE mine.activity_id = ` + anchor + `.id AND mine.entity_type = ` + entityType + `
		   AND ` + linkIDCoalesceQualified("mine") + ` = ` + linkIDCoalesceQualified("other") + `))`
}
