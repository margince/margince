// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (s *Store) recordMessengerLink(ctx context.Context, kind string, id ids.UUID) (Link, error) {
	if _, err := memberActor(ctx); err != nil {
		return Link{}, err
	}
	if _, err := recordColumn(kind); err != nil {
		return Link{}, err
	}
	if err := requireRecordRead(ctx, kind); err != nil {
		return Link{}, err
	}
	var link Link
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		live, err := s.readMemberTx(ctx, tx)
		if err != nil {
			return err
		}
		if err := requireRecordRead(live, kind); err != nil {
			return err
		}
		if err := auth.EnsureVisibleExisting(live, tx, kind, id); err != nil {
			return err
		}
		link, err = liveLinkOf(live, tx, kind, id)
		return err
	})
	return link, err
}

func needsChannelConfirmation(link Link) bool {
	return link.Status == StatusIdentityNeedsReview || link.Provider == ProviderDispact && link.Status == StatusActive && !link.NativeIdentity
}

func confirmMessengerChannel(link Link, provider, channel string) error {
	if needsChannelConfirmation(link) {
		return ErrChannelIdentityNeedsReview
	}
	if link.Status != StatusActive {
		return messaging.ErrUnavailable
	}
	if link.Provider != provider || link.ChannelSlug != channel {
		return apperrors.ErrNotFound
	}
	return nil
}

func confirmMessengerThread(link Link, provider, channel, root string) error {
	if err := confirmMessengerChannel(link, provider, channel); err != nil {
		return err
	}
	if link.RootID != "" && link.RootID != root {
		return apperrors.ErrNotFound
	}
	return nil
}

func (s *Store) recheckMessengerChannel(ctx context.Context, kind string, id ids.UUID, before Link) error {
	after, err := s.recordMessengerLink(ctx, kind, id)
	if err != nil {
		return err
	}
	if after.ID != before.ID || after.RootID != before.RootID {
		return apperrors.ErrConflict
	}
	return confirmMessengerChannel(after, before.Provider, before.ChannelSlug)
}
