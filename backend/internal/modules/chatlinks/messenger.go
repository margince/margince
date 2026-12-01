// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// MessengerContext combines fresh conversation authority with the local send state.
type MessengerContext struct {
	Unresolved   *MessengerAttempt
	Grant        MemberGrant
	Sender       messaging.Member
	Conversation messaging.Conversation
	AudienceKey  string
}

func (s *Store) admitMessengerRecord(ctx context.Context, kind string, id ids.UUID) error {
	if _, err := memberActor(ctx); err != nil {
		return err
	}
	if _, err := recordColumn(kind); err != nil {
		return err
	}
	if err := requireRecordRead(ctx, kind); err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		ctx, err := s.readMemberTx(ctx, tx)
		if err != nil {
			return err
		}
		if err := requireRecordRead(ctx, kind); err != nil {
			return err
		}
		return auth.EnsureVisibleExisting(ctx, tx, kind, id)
	})
}

// MessengerConversation rechecks native audience under the caller's personal grant.
func (s *Store) MessengerConversation(ctx context.Context, kind string, id ids.UUID, provider, conversation string) (MessengerContext, error) {
	link, err := s.recordMessengerLink(ctx, kind, id)
	if err != nil {
		return MessengerContext{}, err
	}
	if err := confirmMessengerChannel(link, provider, conversation); err != nil {
		return MessengerContext{}, err
	}
	grant, client, err := s.OpenMember(ctx, provider)
	if err != nil {
		return MessengerContext{}, err
	}
	room, err := client.Conversation(ctx, conversation)
	if err != nil {
		return MessengerContext{}, err
	}
	if room.ID != link.ChannelSlug {
		return MessengerContext{}, apperrors.ErrNotFound
	}
	if err := s.recheckMessengerChannel(ctx, kind, id, link); err != nil {
		return MessengerContext{}, err
	}

	return s.messengerContext(ctx, kind, id, grant, room)
}

func (s *Store) messengerContext(ctx context.Context, kind string, id ids.UUID, grant MemberGrant, room messaging.Conversation) (MessengerContext, error) {
	if err := s.admitMessengerRecord(ctx, kind, id); err != nil {
		return MessengerContext{}, err
	}
	var unresolved *MessengerAttempt
	if err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		ctx, err := s.readMemberTx(ctx, tx)
		if err != nil {
			return err
		}
		if err := auth.EnsureVisibleExisting(ctx, tx, kind, id); err != nil {
			return err
		}
		unresolved, err = unresolvedMessengerTx(ctx, tx, grant, room.ID)
		return err
	}); err != nil {
		return MessengerContext{}, err
	}
	key, err := messaging.AudienceKey(room)
	if err != nil {
		return MessengerContext{}, err
	}
	return MessengerContext{Unresolved: unresolved, Grant: grant, Sender: messaging.Member{ID: grant.Member, Name: grant.Name, Active: true}, Conversation: room, AudienceKey: key}, nil
}

// MessengerMembers lists the people in the linked conversation.
func (s *Store) MessengerMembers(ctx context.Context, kind string, id ids.UUID, provider, query, cursor string) ([]messaging.Member, string, error) {
	link, err := s.recordMessengerLink(ctx, kind, id)
	if err != nil {
		return nil, "", err
	}
	room, err := s.MessengerConversation(ctx, kind, id, provider, link.ChannelSlug)
	if err != nil {
		return nil, "", err
	}
	if err := s.recheckMessengerChannel(ctx, kind, id, link); err != nil {
		return nil, "", err
	}
	if cursor != "" {
		return nil, "", apperrors.ErrInvalidArgument
	}
	members := slices.DeleteFunc(slices.Clone(room.Conversation.Members), func(person messaging.Member) bool {
		return !strings.Contains(strings.ToLower(person.Name), strings.ToLower(query))
	})
	return members, "", nil
}

// MessengerChannels lists the one channel linked to the record.
func (s *Store) MessengerChannels(ctx context.Context, kind string, id ids.UUID, provider, cursor string) ([]messaging.Conversation, string, error) {
	link, err := s.recordMessengerLink(ctx, kind, id)
	if err != nil {
		return nil, "", err
	}
	if cursor != "" {
		return nil, "", apperrors.ErrInvalidArgument
	}
	room, err := s.MessengerConversation(ctx, kind, id, provider, link.ChannelSlug)
	if err != nil {
		return nil, "", err
	}
	if err := s.recheckMessengerChannel(ctx, kind, id, link); err != nil {
		return nil, "", err
	}
	return []messaging.Conversation{room.Conversation}, "", nil
}

// MessengerMessages checks the record's link before and after reading the provider.
func (s *Store) MessengerMessages(ctx context.Context, kind string, id ids.UUID, provider, conversation, root, cursor string) (messaging.Page, error) {
	link, err := s.recordMessengerLink(ctx, kind, id)
	if err != nil {
		return messaging.Page{}, err
	}
	if err := confirmMessengerThread(link, provider, conversation, root); err != nil {
		return messaging.Page{}, err
	}
	_, client, err := s.OpenMember(ctx, provider)
	if err != nil {
		return messaging.Page{}, err
	}
	page, err := client.Messages(ctx, conversation, root, cursor)
	if err != nil {
		return messaging.Page{}, err
	}
	if err := s.recheckMessengerChannel(ctx, kind, id, link); err != nil {
		return messaging.Page{}, err
	}
	return page, nil
}
