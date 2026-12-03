// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// checkChosenConversation asks the bot whether the chosen conversation is a thread of
// the linked channel, and returns the link version the write must still find.
func (s *Store) checkChosenConversation(ctx context.Context, kind string, id ids.UUID, options SyncOptions) (int64, error) {
	if options.Root == nil {
		return 0, nil
	}
	if actor, ok := principal.Actor(ctx); !ok || actor.Type != principal.PrincipalHuman {
		return 0, fmt.Errorf("choosing the conversation a link follows is a member's own: %w", apperrors.ErrPermissionDenied)
	}
	var link Link
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		ctx, err := s.FilingContextTx(ctx, tx)
		if err != nil {
			return err
		}
		if err := requireRecordUpdate(ctx, kind); err != nil {
			return err
		}
		if err := auth.EnsureWritableLive(ctx, tx, kind, id); err != nil {
			return err
		}
		link, err = liveLinkOf(ctx, tx, kind, id)
		return err
	})
	if err != nil {
		return 0, err
	}
	if err := options.validateTarget(link); err != nil {
		return 0, err
	}
	session, err := OpenProvider(ctx, s.chats, link.Provider)
	if err != nil {
		return 0, err
	}
	reader, ok := session.Chat.(chatwire.RootReader)
	switch {
	case !ok:
		return 0, ErrConversationsUnsupported
	case needsChannelConfirmation(link):
		return 0, ErrChannelIdentityNeedsReview
	case link.Status != StatusActive || session.ConnectionID != link.ConnectionID:
		return 0, ErrChannelNotFound
	}
	if _, err := reader.Thread(ctx, link.ChannelSlug, *options.Root, ""); err != nil {
		return 0, ChatFailure(err)
	}
	return link.Version, nil
}

// retireOtherRoots drops the ledger rows of the conversations a narrowed link
// no longer follows. Notes already filed from them stay on the record.
func retireOtherRoots(ctx context.Context, tx pgx.Tx, link Link) error {
	rows, err := tx.Query(ctx, `DELETE FROM chat_root WHERE link_id=@link AND root_id<>@root RETURNING `+rootColumns,
		pgx.StrictNamedArgs{linkKey: link.ID, rootKey: link.RootID})
	if err != nil {
		return err
	}
	retired, err := pgx.CollectRows(rows, scanRootState)
	if err != nil {
		return err
	}
	for _, root := range retired {
		if _, err := storekit.Audit(ctx, tx, "delete", "chat_root", root.ID, rootImage(root), nil); err != nil {
			return err
		}
	}
	return nil
}
