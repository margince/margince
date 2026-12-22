// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package messengeraccounts_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/contactenv"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/compose/messengeraccounts"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type authorityMessenger struct {
	messaging.Client
	sends  int
	onRead func() error
}

func (*authorityMessenger) Identity(context.Context) (messaging.Identity, error) {
	return messaging.Identity{Workspace: "TEAM", Member: messaging.Member{ID: "REP", Active: true}}, nil
}

func (*authorityMessenger) Conversation(context.Context, string) (messaging.Conversation, error) {
	return messaging.Conversation{ID: "ROOM", Kind: "group", AudienceKnown: true, Members: []messaging.Member{{ID: "REP", Active: true}, {ID: "OTHER", Active: true}}}, nil
}

func (c *authorityMessenger) Messages(context.Context, string, string, string) (messaging.Page, error) {
	if c.onRead != nil {
		if err := c.onRead(); err != nil {
			return messaging.Page{}, err
		}
	}
	return messaging.Page{Messages: []messaging.Message{{ID: "PRIVATE", Text: "Confidential conversation"}}}, nil
}

func (c *authorityMessenger) Send(context.Context, messaging.Send) (messaging.Receipt, error) {
	c.sends++
	return messaging.Receipt{ID: "MESSAGE", Conversation: "ROOM"}, nil
}

func TestMessengerRechecksLiveAuthorityBeforeSendingWithAnOldSession(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	e.GrantRole(t, e.AdminUser, "admin")
	e.GrantRole(t, e.Rep1, "rep")
	ctx := testworkspace.OnSeat(e.As(e.Rep1, nil, testworkspace.AccountRepPerms), principal.SeatFull)
	company := e.SeedCompany(t, "Account", &e.Rep1)
	connection := ids.NewV7()
	e.WsExec(t, `INSERT INTO channel_connection
		(id,provider,channel_id,channel_label,credential_ref,status,connected_by)
		VALUES ($1,'slack','TEAM','Demo','synthetic','connected',$2)`, connection, e.Rep1)
	e.WsExec(t, `INSERT INTO chat_link
		(connection_id,provider,channel_slug,channel_name,company_id,verbosity,linked_by)
		VALUES ($1,'slack','ROOM','Account',$2,'important',$3)`, connection, company, e.Rep1)
	client := &authorityMessenger{}
	vault := keyvault.NewMemory()
	store := chatlinks.NewStore(e.DB(), nil, nil, nil).WithMessenger(func() keyvault.Vault { return vault }, func(context.Context, chatlinks.MemberGrant, []byte) (messaging.Client, error) { return client, nil }).WithMemberAuthority(messengeraccounts.MemberAuthority(identity.RbacObjects{}))
	grant, err := store.ConnectMember(ctx, chatlinks.MemberGrant{Provider: "slack", Workspace: "TEAM", Member: "REP"}, []byte("synthetic-token"))
	if err != nil {
		t.Fatal(err)
	}
	room, err := client.Conversation(ctx, "ROOM")
	if err != nil {
		t.Fatal(err)
	}
	audience, err := messaging.AudienceKey(room)
	if err != nil {
		t.Fatal(err)
	}
	request := chatlinks.MessengerSend{RequestID: ids.NewV7(), GrantVersion: grant.Version, Conversation: "ROOM", Text: "Please check the wording.", AudienceKey: audience}
	first, err := store.SendMessenger(ctx, "company", company, "slack", request)
	if err != nil || first.State != "accepted" || client.sends != 1 {
		t.Fatalf("live sender: %+v %v sends=%d", first, err, client.sends)
	}
	admin := identity.Identity{UserID: ids.From[ids.UserKind](e.AdminUser), WorkspaceID: ids.From[ids.WorkspaceKind](e.WS), Roles: []string{"admin"}, SeatType: "full", Permissions: testworkspace.AdminPerms}
	members := identity.NewServiceFor(e.DB()).WithMemberGrantWithdrawal(chatlinks.WithdrawMemberGrantsTx)
	identity.NewHandlers(members).WithCaptureCredentialReaper(func(ctx context.Context, user ids.UserID) {
		if err := store.ReapWithdrawnMemberCredentials(ctx, user); err != nil {
			t.Error(err)
		}
	})
	credentialRef := e.WsScalar(t, "SELECT credential_ref FROM chat_member_grant WHERE user_id=@user", pgx.StrictNamedArgs{"user": e.Rep1})
	client.onRead = func() error {
		return members.DeactivateUser(e.Admin(), admin, identity.DeactivateUserInput{UserID: ids.From[ids.UserKind](e.Rep1)})
	}
	page, err := store.MessengerMessages(ctx, "company", company, "slack", "ROOM", "", "")
	if err == nil || len(page.Messages) != 0 {
		t.Fatalf("private result escaped after deactivation: %+v %v", page, err)
	}

	if _, _, err := store.OpenMember(ctx, "slack"); err == nil {
		t.Fatal("departed member reopened a private provider grant using an old session")
	}
	request.RequestID = ids.NewV7()
	if _, err := store.SendMessenger(ctx, "company", company, "slack", request); err == nil {
		t.Fatal("departed member sent using an old full-seat session")
	}
	if client.sends != 1 {
		t.Fatal("deactivated member reached the provider")
	}
	if _, err := store.ConnectMember(ctx, chatlinks.MemberGrant{Provider: "slack", Workspace: "TEAM", Member: "REP"}, []byte("synthetic-new-token")); err == nil {
		t.Fatal("departed member reconnected using an old session")
	}
	if _, err := vault.Get(ctx, ids.From[ids.WorkspaceKind](e.WS), keyvault.Ref(credentialRef)); !errors.Is(err, keyvault.ErrNotFound) {
		t.Fatalf("departed member secret survived: %v", err)
	}
	// The departure queued the credential in its own transaction, so a reap that never runs leaves it to the sweep.
	if queued := e.WsScalar(t, "SELECT EXISTS(SELECT 1 FROM vault_secret_retired WHERE ref=@ref)::text", pgx.StrictNamedArgs{"ref": credentialRef}); queued != "true" {
		t.Fatal("the departure did not queue the member's credential for the vault sweep")
	}
	assertReactivatedMemberNeedsNewGrant(ctx, t, e, members, admin, store)
}

func assertReactivatedMemberNeedsNewGrant(ctx context.Context, t *testing.T, e *contactenv.Env, members *identity.Service, admin identity.Identity, store *chatlinks.Store) {
	t.Helper()
	if err := members.ReactivateUser(e.Admin(), admin, ids.From[ids.UserKind](e.Rep1)); err != nil {
		t.Fatal(err)
	}
	reset, _, err := members.IssuePasswordLink(e.Admin(), admin, ids.From[ids.UserKind](e.Rep1))
	if err != nil {
		t.Fatal(err)
	}
	if err := members.RedeemPasswordReset(ctx, reset, "SyntheticUnique7!Credential"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.OpenMember(ctx, "slack"); !errors.Is(err, messaging.ErrUnauthorized) {
		t.Fatalf("reactivated member restored an old private grant: %v", err)
	}
}

func TestAMembersAgentGetsTheMembersLiveGrantsAndKeepsItsPassportScopes(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	e.GrantRole(t, e.Rep1, "rep")
	stale := principal.Principal{
		Type: principal.PrincipalAgent, ID: "agent:linker", UserID: e.Rep1, OnBehalfOf: e.Rep1, PassportID: ids.NewV7(),
		Scopes: principal.NewScopeSet(principal.ScopeRead, principal.ScopeSend),
	}
	live, err := memberAuthorityOf(e, stale)
	if err != nil {
		t.Fatalf("the member's own agent was refused the member's authority: %v", err)
	}
	got, ok := principal.Actor(live)
	if !ok {
		t.Fatal("the member's authority carries no actor")
	}
	if got.Type != principal.PrincipalAgent || got.PassportID != stale.PassportID || !got.Scopes.Has(principal.ScopeSend) || got.Scopes.Has(principal.ScopeWrite) {
		t.Fatalf("the agent lost its own identity or passport scopes: %+v", got)
	}
	if got.SeatType == "" || len(got.Permissions.RoleKeys) == 0 {
		t.Fatalf("the agent did not get the member's live seat and grants: %+v", got)
	}
	automatic := stale
	automatic.PassportID = ids.Nil
	if _, err := memberAuthorityOf(e, automatic); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("work acting for no passport got a member's authority: %v", err)
	}
}

func memberAuthorityOf(e *contactenv.Env, caller principal.Principal) (context.Context, error) {
	var live context.Context
	ctx := principal.WithActor(context.Background(), caller)
	err := e.DB().Tx(ctx, func(tx pgx.Tx) error {
		var err error
		live, err = messengeraccounts.MemberAuthority(identity.RbacObjects{})(ctx, tx)
		return err
	})
	return live, err
}
