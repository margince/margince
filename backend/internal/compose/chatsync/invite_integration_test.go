// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatsync

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// seedRoles lays down the shipped roles and gives each member one of them.
func (e *flushEnv) seedRoles(t *testing.T, roles map[ids.UUID]string) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := identity.SeedSystemRoles(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	e.assignRoles(t, roles)
}

// assignRoles gives each user the system role named, once seedRoles has seeded them.
func (e *flushEnv) assignRoles(t *testing.T, roles map[ids.UUID]string) {
	t.Helper()
	for user, key := range roles {
		e.exec(t, `INSERT INTO role_assignment (role_id, user_id) SELECT id, $1 FROM role WHERE key = $2 AND is_system`, user, key)
	}
}

// inviteEnv seeds a deal owned by rep, a manager who links it, and a teammate
// and an outsider who are never invited.
func inviteEnv(t *testing.T) (*flushEnv, ids.UUID, context.Context) {
	t.Helper()
	e := setupFlush(t)
	e.exec(t, `DELETE FROM chat_link`)
	linker, teammate, outsider := ids.NewV7(), ids.NewV7(), ids.NewV7()
	e.exec(t, `INSERT INTO app_user (id, email, display_name) VALUES ($1, 'linker@chat.test', 'Lin Linker')`, linker)
	e.exec(t, `INSERT INTO app_user (id, email, display_name) VALUES ($1, 'teammate@chat.test', 'Tam Teammate')`, teammate)
	e.exec(t, `INSERT INTO app_user (id, email, display_name) VALUES ($1, 'outsider@chat.test', 'Otto Outsider')`, outsider)
	e.seedRoles(t, map[ids.UUID]string{e.rep: "rep", linker: "management", teammate: "management"})
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + linker.String(), UserID: linker,
		Permissions: principal.Permissions{
			RowScope: principal.RowScopeAll,
			Objects:  map[string]principal.ObjectGrant{"deal": {Read: true, Update: true}},
		},
	})
	return e, linker, principal.WithCorrelationID(ctx, ids.NewV7())
}

func (e *flushEnv) createChannel(ctx context.Context) (chatlinks.State, error) {
	return e.store.Link(ctx, chatlinks.RecordDeal, e.deal, chatlinks.LinkRequest{Mode: chatlinks.ModeCreate})
}

// A new channel is opened to the deal's owner and the member linking it, and
// nobody else who may see the deal. The owner is made a channel owner.
func TestANewChannelInvitesTheOwnerAndTheLinkerAndMakesTheOwnerAChannelOwner(t *testing.T) {
	t.Parallel()
	e, _, ctx := inviteEnv(t)

	state, err := e.createChannel(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := e.chat.Invited(); !slices.Equal(got, []string{"rep@chat.test", "linker@chat.test"}) {
		t.Fatalf("invited %v, want the owner and the linker only", got)
	}
	if got := e.chat.Owners(); !slices.Equal(got, []string{"rep@chat.test"}) {
		t.Errorf("owners %v, want the deal's owner", got)
	}
	if got := state.Invites; got == nil || got.Invited != 2 || got.Owner != chatlinks.OwnerAppointed {
		t.Fatalf("invites = %+v, want 2 invited and the owner appointed", got)
	}
}

// When the chat leaves the member linking out, nothing is linked. The refusal
// carries the chat's reason, so the member knows what to ask for.
func TestTheLinkerOutsideTheAppAudienceIsRefusedAndNothingIsLinked(t *testing.T) {
	t.Parallel()
	for reason, want := range map[string]error{
		"not_in_audience": chatlinks.ErrLinkerNotInAudience,
		"user_not_found":  chatlinks.ErrLinkerNotInChat,
		"missing_scope":   chatlinks.ErrLinkerNotAdded,
	} {
		t.Run(reason, func(t *testing.T) {
			e, _, ctx := inviteEnv(t)
			e.chat.Refuse("linker@chat.test", reason)

			if _, err := e.createChannel(ctx); !errors.Is(err, want) {
				t.Fatalf("create = %v, want %v", err, want)
			}
			if got := e.chat.Owners(); len(got) != 0 {
				t.Errorf("owners %v after a refused create, want none", got)
			}
			var links int
			if err := e.owner.QueryRow(context.Background(), `SELECT count(*) FROM chat_link`).Scan(&links); err != nil || links != 0 {
				t.Fatalf("%d links (%v) after a refused create, want none", links, err)
			}
		})
	}
}

// An owner the chat leaves out does not stop the link: it is counted by its
// reason, and is not made a channel owner.
func TestAnOwnerOutsideTheAppAudienceIsCountedAndTheChannelStillLinks(t *testing.T) {
	t.Parallel()
	e, _, ctx := inviteEnv(t)
	e.chat.Refuse("rep@chat.test", "not_in_audience")

	state, err := e.createChannel(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := state.Invites; got == nil || got.Invited != 1 || got.NotInAudience != 1 || got.Owner != chatlinks.OwnerRefused {
		t.Fatalf("invites = %+v, want the linker in, the owner outside the audience and not appointed", got)
	}
	if got := e.chat.Owners(); len(got) != 0 {
		t.Errorf("owners %v, want none", got)
	}
}

// The member who owns the deal and links it is invited once and made owner.
func TestTheOwnerLinkingTheirOwnDealIsInvitedOnce(t *testing.T) {
	t.Parallel()
	e, _, _ := inviteEnv(t)
	ctx := principal.WithCorrelationID(principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{
			RowScope: principal.RowScopeOwn,
			Objects:  map[string]principal.ObjectGrant{"deal": {Read: true, Update: true}},
		},
	}), ids.NewV7())

	state, err := e.createChannel(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := e.chat.Invited(); !slices.Equal(got, []string{"rep@chat.test"}) || state.Invites.Owner != chatlinks.OwnerAppointed {
		t.Fatalf("invited %v with owner %q, want the owner once and appointed", got, state.Invites.Owner)
	}
}

// A member refused once creates the channel again after an admin lets the app
// reach them. The retry takes the channel made the first time, where the owner
// already is.
func TestARetryAfterTheAudienceIsWidenedTakesTheSameChannel(t *testing.T) {
	t.Parallel()
	e, _, ctx := inviteEnv(t)
	e.chat.Refuse("linker@chat.test", "not_in_audience")
	if _, err := e.createChannel(ctx); !errors.Is(err, chatlinks.ErrLinkerNotInAudience) {
		t.Fatalf("first create = %v, want the audience refusal", err)
	}
	e.chat.Allow("linker@chat.test")

	state, err := e.createChannel(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if e.chat.Created() != 1 || state.Invites.Invited != 2 || state.Invites.Owner != chatlinks.OwnerAppointed {
		t.Fatalf("%d channels made, invites %+v; want the first channel, both members in and the owner appointed", e.chat.Created(), state.Invites)
	}
	if got := e.chat.Invited(); !slices.Equal(got, []string{"rep@chat.test", "linker@chat.test"}) {
		t.Errorf("invited %v, want the owner once and then the linker", got)
	}
}

// A member who may not open the deal is refused before any channel is made.
func TestALinkerWhoMayNotOpenTheDealIsRefusedBeforeAChannelIsMade(t *testing.T) {
	t.Parallel()
	e, _, _ := inviteEnv(t)
	outsider := ids.NewV7()
	e.exec(t, `INSERT INTO app_user (id, email, display_name) VALUES ($1, 'stranger@chat.test', 'Sam Stranger')`, outsider)
	ctx := principal.WithCorrelationID(principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + outsider.String(), UserID: outsider,
		Permissions: principal.Permissions{
			RowScope: principal.RowScopeAll,
			Objects:  map[string]principal.ObjectGrant{"deal": {Read: true, Update: true}},
		},
	}), ids.NewV7())

	if _, err := e.createChannel(ctx); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("create = %v, want the linker refused for record access, not a chat account", err)
	}
	if e.chat.Created() != 0 || len(e.chat.Invited()) != 0 {
		t.Fatalf("%d channels made and %v invited, want none", e.chat.Created(), e.chat.Invited())
	}
}

// An agent working on a member's passport opens the channel to that member.
func TestAnAgentCreatesTheChannelForTheMemberItActsFor(t *testing.T) {
	t.Parallel()
	e, linker, _ := inviteEnv(t)
	ctx := principal.WithCorrelationID(principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalAgent, ID: "agent:" + linker.String(), UserID: linker, OnBehalfOf: linker, PassportID: ids.NewV7(),
		Scopes: principal.NewScopeSet(principal.ScopeRead, principal.ScopeWrite, principal.ScopeSend),
		Permissions: principal.Permissions{
			RowScope: principal.RowScopeAll,
			Objects:  map[string]principal.ObjectGrant{"deal": {Read: true, Update: true}},
		},
	}), ids.NewV7())

	if _, err := e.createChannel(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.chat.Invited(); !slices.Equal(got, []string{"rep@chat.test", "linker@chat.test"}) {
		t.Fatalf("invited %v, want the owner and the member the agent acts for", got)
	}
}

// The chat adds the owner but will not make them an owner: the channel links,
// and the answer says so.
func TestAnOwnerTheChatWillNotPromoteLeavesTheChannelLinked(t *testing.T) {
	t.Parallel()
	e, _, ctx := inviteEnv(t)
	e.chat.RefuseOwner("rep@chat.test", "promote_failed")

	state, err := e.createChannel(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if state.Invites.Invited != 2 || state.Invites.Owner != chatlinks.OwnerRefused || len(e.chat.Owners()) != 0 {
		t.Fatalf("invites %+v with owners %v, want both members in and the owner not appointed", state.Invites, e.chat.Owners())
	}
}
