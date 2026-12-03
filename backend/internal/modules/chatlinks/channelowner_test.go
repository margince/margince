// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact/dispacttest"
)

var ownerIn = chatwire.MemberResult{Added: []string{"owner@chat.test"}}

// ownerChat is a Dispact with channel acme, and a client for its bot.
func ownerChat(t *testing.T) (*dispacttest.Server, *dispact.Client) {
	t.Helper()
	chat := dispacttest.New("team")
	chat.AddChannel("acme")
	srv := httptest.NewServer(chat)
	t.Cleanup(srv.Close)
	return chat, dispact.New(srv.Client(), srv.URL, "gwapp_test")
}

func join(t *testing.T, client *dispact.Client, email string) {
	t.Helper()
	if _, err := client.AddMembers(context.Background(), "acme", []string{email}); err != nil {
		t.Fatal(err)
	}
}

func TestTheRecordOwnerIsMadeAChannelOwner(t *testing.T) {
	chat, client := ownerChat(t)
	join(t, client, "owner@chat.test")

	got := appointOwner(context.Background(), client, "acme", "owner@chat.test", ownerIn)
	if owners := chat.Owners(); got != OwnerAppointed || !slices.Equal(owners, []string{"owner@chat.test"}) {
		t.Fatalf("appointed = %q with owners %v, want the owner appointed", got, owners)
	}
}

func TestAnOwnerWhoNeverJoinedIsNotPromoted(t *testing.T) {
	chat, client := ownerChat(t)

	if got := appointOwner(context.Background(), client, "acme", "owner@chat.test", ownerIn); got != OwnerRefused || len(chat.Owners()) != 0 {
		t.Fatalf("appointed = %q with owners %v, want a non-member refused", got, chat.Owners())
	}
}

func TestAnOwnerTheChatRefusesLeavesTheChannelWithTheBotAsOwner(t *testing.T) {
	chat, client := ownerChat(t)
	join(t, client, "owner@chat.test")
	chat.RefuseOwner("owner@chat.test", "promote_failed")

	if got := appointOwner(context.Background(), client, "acme", "owner@chat.test", ownerIn); got != OwnerRefused {
		t.Errorf("a refused promotion = %q, want refused", got)
	}
	chat.Allow("owner@chat.test")
	notIn := chatwire.MemberResult{NotInAudience: []string{"owner@chat.test"}}
	if got := appointOwner(context.Background(), client, "acme", "owner@chat.test", notIn); got != OwnerRefused || len(chat.Owners()) != 0 {
		t.Errorf("an owner the invite left out = %q with owners %v, want refused without asking the chat", got, chat.Owners())
	}
}

func TestAnOwnerAppointmentTheChatCannotAnswerDoesNotFailTheLink(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)

	got := appointOwner(context.Background(), dispact.New(srv.Client(), srv.URL, "gwapp_test"), "acme", "owner@chat.test", ownerIn)
	if got != OwnerRefused {
		t.Fatalf("an unreachable chat = %q, want refused", got)
	}
}

func TestADispactWithoutTheOwnersRouteSkipsTheAppointment(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)

	got := appointOwner(context.Background(), dispact.New(srv.Client(), srv.URL, "gwapp_test"), "acme", "owner@chat.test", ownerIn)
	if got != OwnerSkipped {
		t.Fatalf("a Dispact with no owners route = %q, want skipped", got)
	}
}

// chatWithoutOwners is a chat that has no channel owners to appoint, as Slack
// and Teams are to Margince.
type chatWithoutOwners struct{ Chat }

func TestNoOwnerIsAppointedWithoutAnOwnerOrAChatThatHasOwners(t *testing.T) {
	if got := appointOwner(context.Background(), chatWithoutOwners{}, "acme", "owner@chat.test", ownerIn); got != OwnerSkipped {
		t.Errorf("a chat without owners = %q, want skipped", got)
	}
	if got := appointOwner(context.Background(), fakeChatClient(t), "acme", "", ownerIn); got != OwnerSkipped {
		t.Errorf("a record with no owner = %q, want skipped", got)
	}
}

func TestTheInvitesReachTheWireWithTheOwnersOutcome(t *testing.T) {
	out := wireState(State{State: StateLinked, Invites: &Invites{Owner: OwnerRefused, Invited: 1, NotInAudience: 1}})
	if out.Invites == nil || out.Invites.Owner != "refused" || out.Invites.NotInAudience != 1 || out.Invites.SkippedOverCap != 0 {
		t.Fatalf("invites on the wire = %+v, want the owner refused and one outside the audience", out.Invites)
	}
}
