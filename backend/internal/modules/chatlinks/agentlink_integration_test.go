// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatlinks

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// slackChats is one connected Slack installation whose bot reads native threads,
// so every link proves the linking member's own access first.
type slackChats struct{ session Session }

func (c slackChats) Open(context.Context) (Session, error) { return c.session, nil }

func (c slackChats) OpenProvider(_ context.Context, provider string) (Session, error) {
	if provider != c.session.Provider {
		return Session{}, ErrBotNotConnected
	}
	return c.session, nil
}

// agentLinkEnv is a Slack installation where the rep may link and remove links.
func agentLinkEnv(t *testing.T) *linkEnv {
	t.Helper()
	e := setupSlackMemberLinks(t)
	var connection ids.UUID
	if err := e.owner.QueryRow(context.Background(), `SELECT id FROM channel_connection`).Scan(&connection); err != nil {
		t.Fatal(err)
	}
	e.store.chats = slackChats{Session{Provider: ProviderSlack, ConnectionID: connection, TeamID: "team", Chat: confirmationBot{fakeChat: e.chat}}}
	vault := keyvault.NewMemory()
	e.store.WithMessenger(func() keyvault.Vault { return vault }, func(context.Context, MemberGrant, []byte) (messaging.Client, error) {
		return confirmationMember{}, nil
	})
	return e
}

// editor is the rep's seat with the right to link a deal and to remove its link.
func (e *linkEnv) editor() context.Context {
	grant := principal.ObjectGrant{Read: true, Update: true, Delete: true}
	return e.seatWith(e.rep, principal.RowScopeOwn, map[string]principal.ObjectGrant{"deal": grant, "project": grant})
}

// agentOf is the member's own agent: a passport acting for them with their grants.
func agentOf(member context.Context, t *testing.T, scopes ...principal.Scope) context.Context {
	t.Helper()
	p := actorOf(member, t)
	p.Type, p.ID = principal.PrincipalAgent, "agent:"+ids.NewV7().String()
	p.PassportID, p.OnBehalfOf = ids.NewV7(), p.UserID
	if len(scopes) == 0 {
		scopes = []principal.Scope{principal.ScopeRead, principal.ScopeWrite, principal.ScopeSend}
	}
	p.Scopes = principal.NewScopeSet(scopes...)
	return principal.WithActor(member, p)
}

func actorOf(ctx context.Context, t *testing.T) principal.Principal {
	t.Helper()
	p, ok := principal.Actor(ctx)
	if !ok {
		t.Fatal("the seat carries no actor")
	}
	return p
}

// acmeSlackLink links the Acme team channel, which the rep can see.
func acmeSlackLink() LinkRequest {
	return LinkRequest{Provider: ProviderSlack, Mode: ModeExisting, Channel: "team-acme", SummarizeHistory: new(false)}
}

func TestAMembersAgentRelinksAPausedSlackChannelThroughTheMembersOwnAccount(t *testing.T) {
	t.Parallel()
	e := agentLinkEnv(t)
	member := e.editor()
	if _, err := e.store.ConnectMember(member, MemberGrant{Provider: ProviderSlack, Workspace: "team", Member: "REP"}, []byte("fixture-token")); err != nil {
		t.Fatal(err)
	}
	agent := agentOf(member, t)
	first, err := e.store.Link(agent, RecordDeal, e.deal, acmeSlackLink())
	if err != nil {
		t.Fatalf("the member's agent could not link a channel the member can see: %v", err)
	}
	e.exec(t, `UPDATE chat_link SET status=$1 WHERE id=$2`, StatusChannelGone, first.Link.ID)
	if err := e.store.Unlink(agent, RecordDeal, e.deal); err != nil {
		t.Fatalf("the agent could not remove the paused link: %v", err)
	}
	again, err := e.store.Link(agent, RecordDeal, e.deal, acmeSlackLink())
	if err != nil {
		t.Fatalf("the agent could not link the channel again after removing the paused link: %v", err)
	}
	if again.State != StateLinked || again.Link.ID == first.Link.ID || again.Link.Status != StatusActive {
		t.Fatalf("relink did not make a new active link: %+v", again.Link)
	}
	var linkedBy ids.UUID
	if err := e.owner.QueryRow(context.Background(), `SELECT linked_by FROM chat_link WHERE id=$1`, again.Link.ID).Scan(&linkedBy); err != nil || linkedBy != e.rep {
		t.Fatalf("the link must name the member the agent acts for, got %s (%v)", linkedBy, err)
	}
	var actorType string
	var onBehalfOf ids.UUID
	if err := e.owner.QueryRow(context.Background(), `SELECT actor_type, on_behalf_of FROM audit_log
		WHERE entity_type='chat_link' AND entity_id=$1 AND action='create'`, again.Link.ID).Scan(&actorType, &onBehalfOf); err != nil {
		t.Fatal(err)
	}
	if actorType != "agent" || onBehalfOf != e.rep {
		t.Fatalf("the audit must name the agent acting for the member, got %s for %s", actorType, onBehalfOf)
	}
}

func TestTheAgentMayProveChannelAccessButNeverOpensTheMembersPersonalMessages(t *testing.T) {
	t.Parallel()
	e := agentLinkEnv(t)
	member := e.editor()
	if _, err := e.store.ConnectMember(member, MemberGrant{Provider: ProviderSlack, Workspace: "team", Member: "REP"}, []byte("fixture-token")); err != nil {
		t.Fatal(err)
	}
	agent := agentOf(member, t)
	if _, _, err := e.store.OpenMember(agent, ProviderSlack); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an agent opened the member's personal client: %v", err)
	}
	if _, err := e.store.MemberGrant(agent, ProviderSlack); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an agent read the member's personal grant: %v", err)
	}
	if _, err := e.store.ConnectMember(agent, MemberGrant{Provider: ProviderSlack, Workspace: "team", Member: "REP"}, []byte("agent-token")); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an agent connected a personal account: %v", err)
	}
	if _, err := e.store.ManagedLink(agent, RecordDeal, e.deal); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an agent opened the member's delivery review: %v", err)
	}
}

func TestAnAgentWhosePassportMayNotSendCannotLink(t *testing.T) {
	t.Parallel()
	e := agentLinkEnv(t)
	member := e.editor()
	if _, err := e.store.ConnectMember(member, MemberGrant{Provider: ProviderSlack, Workspace: "team", Member: "REP"}, []byte("fixture-token")); err != nil {
		t.Fatal(err)
	}
	writer := agentOf(member, t, principal.ScopeRead, principal.ScopeWrite)
	if _, err := e.store.Link(writer, RecordDeal, e.deal, acmeSlackLink()); !errors.Is(err, apperrors.ErrScopeExceeded) {
		t.Fatalf("a passport without send linked through the member's account: %v", err)
	}
}

func TestAnAgentIsRefusedTheLinkItsMemberCouldNotMake(t *testing.T) {
	t.Parallel()
	e := agentLinkEnv(t)
	member := e.editor()
	_, humanErr := e.store.Link(member, RecordDeal, e.deal, acmeSlackLink())
	_, agentErr := e.store.Link(agentOf(member, t), RecordDeal, e.deal, acmeSlackLink())
	if !errors.Is(humanErr, messaging.ErrUnauthorized) || !errors.Is(agentErr, messaging.ErrUnauthorized) {
		t.Fatalf("without the member's own account both must be refused alike: member %v, agent %v", humanErr, agentErr)
	}
}

func TestWorkThatActsForNoMemberCannotLinkThroughAPersonalAccount(t *testing.T) {
	t.Parallel()
	e := agentLinkEnv(t)
	member := e.editor()
	if _, err := e.store.ConnectMember(member, MemberGrant{Provider: ProviderSlack, Workspace: "team", Member: "REP"}, []byte("fixture-token")); err != nil {
		t.Fatal(err)
	}
	p := actorOf(member, t)
	p.Type, p.ID, p.OnBehalfOf = principal.PrincipalAgent, "agent:automatic", p.UserID
	automatic := principal.WithActor(member, p)
	if _, err := e.store.Link(automatic, RecordDeal, e.deal, acmeSlackLink()); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("passportless work linked through a member's personal account: %v", err)
	}
}

func TestAMembersAgentConfirmsTheSameDispactChannelWithTheMembersAccount(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	member := e.seat(e.rep)
	request := LinkRequest{Mode: ModeExisting, Provider: ProviderDispact, Channel: "team-acme", SummarizeHistory: new(false)}
	before, err := e.store.Link(member, RecordDeal, e.deal, request)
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
	if _, err := e.store.ConnectMember(member, MemberGrant{Provider: ProviderDispact, Workspace: "team", Member: "REP"}, []byte("fixture-token")); err != nil {
		t.Fatal(err)
	}
	after, err := e.store.Link(agentOf(member, t), RecordDeal, e.deal, request)
	if err != nil {
		t.Fatalf("the member's agent could not confirm the channel the member can see: %v", err)
	}
	if after.Link.ID != before.Link.ID || after.Link.ChannelSlug != room.Slug || !after.Link.NativeIdentity {
		t.Fatalf("the agent's confirmation did not update the link in place: %+v", after.Link)
	}
}
