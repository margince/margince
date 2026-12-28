// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"context"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (s *Store) confirmDispactLink(ctx context.Context, kind string, id ids.UUID, channel string) (State, error) {
	if s.jobs == nil {
		return State{}, ErrBotNotConnected
	}
	before, err := s.managedLinkAs(ctx, kind, id, memberOrItsAgent)
	if err != nil {
		return State{}, err
	}
	if before.Provider != ProviderDispact || !needsChannelConfirmation(before) || before.ChannelSlug != channel {
		return State{}, ErrRecordAlreadyLinked
	}
	room, grant, err := s.confirmedDispactRoom(ctx, before)
	if err != nil {
		return State{}, err
	}
	return s.bindConfirmedChannel(ctx, kind, id, before, room, grant)
}

func (s *Store) confirmedDispactRoom(ctx context.Context, before Link) (chatwire.Channel, MemberGrant, error) {
	session, err := OpenProvider(ctx, s.chats, before.Provider)
	if err != nil {
		return chatwire.Channel{}, MemberGrant{}, err
	}
	if session.ConnectionID != before.ConnectionID {
		return chatwire.Channel{}, MemberGrant{}, ErrChannelNotFound
	}
	if _, ok := session.Chat.(chatwire.RootReader); !ok {
		return chatwire.Channel{}, MemberGrant{}, ErrChannelIdentityNeedsReview
	}
	room, err := session.Chat.Channel(ctx, before.ChannelSlug)
	if err != nil {
		return chatwire.Channel{}, MemberGrant{}, ChatFailure(err)
	}
	if _, err := ids.Parse(room.Slug); err != nil || !room.IsPrivate || !room.BotIsMember || room.IsArchived {
		return chatwire.Channel{}, MemberGrant{}, ErrChannelIdentityNeedsReview
	}
	grant, personal, err := s.openMemberAs(ctx, before.Provider, memberOrItsAgent)
	if err != nil {
		return chatwire.Channel{}, MemberGrant{}, err
	}
	if grant.Workspace != session.TeamID {
		return chatwire.Channel{}, MemberGrant{}, messaging.ErrUnauthorized
	}
	seen, err := personal.Conversation(ctx, room.Slug)
	if err != nil {
		return chatwire.Channel{}, MemberGrant{}, err
	}
	if seen.ID != room.Slug || seen.Access != "private" {
		return chatwire.Channel{}, MemberGrant{}, ErrChannelIdentityNeedsReview
	}
	return room, grant, nil
}

func (s *Store) bindConfirmedChannel(ctx context.Context, kind string, id ids.UUID, before Link, room chatwire.Channel, grant MemberGrant) (State, error) {
	var state State
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		live, err := s.holdMemberTxAs(ctx, tx, memberOrItsAgent)
		if err != nil {
			return err
		}
		if err := requireRecordUpdate(live, kind); err != nil {
			return err
		}
		if err := auth.HoldWritableLive(live, tx, kind, id); err != nil {
			return err
		}
		if err := holdMemberConsentTx(live, tx, grant); err != nil {
			return err
		}
		current, err := heldLiveLinkOf(live, tx, kind, id)
		if err != nil {
			return err
		}
		if current.ID != before.ID || current.Version != before.Version {
			return apperrors.ErrVersionSkew
		}
		if err := requireLiveConnection(live, tx, before.ConnectionID); err != nil {
			return err
		}
		if err := s.persistConfirmedChannel(live, tx, kind, id, before, room); err != nil {
			return err
		}
		state, err = stateOf(live, tx, kind, id)
		return err
	})
	return state, err
}

func (s *Store) persistConfirmedChannel(ctx context.Context, tx pgx.Tx, kind string, id ids.UUID, before Link, room chatwire.Channel) error {
	if room.Slug != before.ChannelSlug {
		if err := holdChannelAssociation(ctx, tx, before.ConnectionID, room.Slug, before.RootID); err != nil {
			return err
		}
	}
	patch := storekit.NewPatch()
	patch.Set("channel_slug", before.ChannelSlug, room.Slug)
	patch.Set("channel_name", before.ChannelName, room.Name)
	patch.Set("status", before.Status, StatusActive)
	patch.Set("native_identity", before.NativeIdentity, true)
	patch.Set("last_post_error", before.postError, new(PostReviewRequired))
	if err := patch.ApplyWithVersion(ctx, tx, "chat_link", before.ID, before.Version); err != nil {
		return linkUniqueness(err)
	}
	after, err := liveLinkOf(ctx, tx, kind, id)
	if err != nil {
		return err
	}
	audit, err := storekit.Audit(ctx, tx, "update", chatLinkEntity, before.ID, auditImage(before), auditImage(after))
	if err != nil {
		return err
	}
	if err := storekit.EmitEvent(ctx, tx, audit, before.ID, eventsapi.InternalEventChatLinkStatusChanged{}); err != nil {
		return err
	}
	if after.ReadDisabled {
		return nil
	}
	return s.jobs.EnqueuePullTx(ctx, tx, after.ConnectionID)
}
