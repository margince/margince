// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatlinks

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type confirmationBot struct {
	*fakeChat
	chatwire.RootReader
}

type confirmationChats struct{ session Session }

func (c confirmationChats) Open(context.Context) (Session, error) { return c.session, nil }

type confirmationMember struct{ messaging.Client }

func (confirmationMember) Identity(context.Context) (messaging.Identity, error) {
	return messaging.Identity{Workspace: "team", Member: messaging.Member{ID: "REP", Active: true}}, nil
}

func (confirmationMember) Conversation(_ context.Context, channel string) (messaging.Conversation, error) {
	return messaging.Conversation{ID: channel, Access: "private"}, nil
}

func TestConfirmingTheSameDispactChannelPreservesSettingsAndHoldsPosts(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	ctx := e.seat(e.rep)
	request := LinkRequest{Mode: ModeExisting, Provider: ProviderDispact, Channel: "team-acme", Verbosity: VerbosityEverything, SummarizeHistory: new(false)}
	if _, err := e.store.Link(ctx, RecordDeal, e.deal, request); err != nil {
		t.Fatal(err)
	}
	e.enableOutbound(t)
	before, err := e.store.SetSyncOptions(ctx, RecordDeal, e.deal, SyncOptions{MessageDetail: new(MessageDetailFull)})
	if err != nil {
		t.Fatal(err)
	}
	room := e.chat.channels[request.Channel]
	room.Slug = ids.NewV7().String()
	e.chat.channels[request.Channel] = room
	e.store.chats = confirmationChats{Session{ConnectionID: before.Link.ConnectionID, TeamID: "team", Chat: confirmationBot{fakeChat: e.chat}}}
	vault := keyvault.NewMemory()
	e.store.WithMessenger(func() keyvault.Vault { return vault }, func(context.Context, MemberGrant, []byte) (messaging.Client, error) {
		return confirmationMember{}, nil
	})
	_, err = e.store.ConnectMember(ctx, MemberGrant{Provider: ProviderDispact, Workspace: "team", Member: "REP"}, []byte("fixture-token"))
	if err != nil {
		t.Fatal(err)
	}
	after, err := e.store.Link(ctx, RecordDeal, e.deal, request)
	if err != nil {
		t.Fatal(err)
	}
	link := after.Link
	if link.ID != before.Link.ID || link.ChannelSlug != room.Slug || !link.NativeIdentity || link.Status != StatusActive {
		t.Fatalf("confirmation did not update the identity in place: %+v", link)
	}
	if link.PostDisabled || !link.NeedsPostingReview() || link.Verbosity != VerbosityEverything || link.MessageDetail != MessageDetailFull {
		t.Fatalf("confirmation changed preferences or released posting: %+v", link)
	}
}
