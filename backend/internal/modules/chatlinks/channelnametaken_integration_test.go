// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatlinks

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact/dispacttest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// dispactEnv links against the in-memory Dispact server, which refuses a taken
// name the way the chat does.
func dispactEnv(t *testing.T) (*linkEnv, *dispact.Client, *dispacttest.Server) {
	t.Helper()
	e := setupLinks(t)
	fake := dispacttest.New("team")
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	chat := dispact.New(srv.Client(), srv.URL, "gwapp_test")
	var connection ids.UUID
	if err := e.owner.QueryRow(context.Background(), `SELECT id FROM channel_connection`).Scan(&connection); err != nil {
		t.Fatal(err)
	}
	e.store.chats = slackChats{Session{Provider: ProviderDispact, ConnectionID: connection, TeamID: "team", Chat: chat}}
	return e, chat, fake
}

func TestANameATeamChannelHoldsRefusesTheCreateAndWritesNothing(t *testing.T) {
	e, chat, fake := dispactEnv(t)
	fake.AddChannelNamed("acme-by-hand", "Acme renewal")
	_, err := e.store.Link(e.seat(e.rep), RecordDeal, e.deal, LinkRequest{Mode: ModeCreate})
	if !errors.Is(err, ErrChannelNameTaken) {
		t.Fatalf("create under a team channel's name = %v, want ErrChannelNameTaken", err)
	}
	if channels, listErr := chat.Channels(context.Background()); listErr != nil || len(channels) != 1 {
		t.Errorf("the chat has %d channels, %v; want only the team's", len(channels), listErr)
	}
	if n := e.count(t, `SELECT count(*) FROM chat_link`); n != 0 {
		t.Errorf("chat_link rows = %d, want 0", n)
	}
}

func TestANameAnotherDealsLinkHoldsStillGetsItsOwnChannel(t *testing.T) {
	e, _, _ := dispactEnv(t)
	first, err := e.store.Link(e.seat(e.rep), RecordDeal, e.deal, LinkRequest{Mode: ModeCreate})
	if err != nil {
		t.Fatal(err)
	}
	second, err := e.store.Link(e.seat(e.rep), RecordDeal, e.second, LinkRequest{Mode: ModeCreate})
	if err != nil {
		t.Fatalf("second deal with the same name = %v, want a channel", err)
	}
	if want := "Acme renewal " + idSuffix(e.second); second.Link.ChannelName != want || second.Link.ChannelSlug == first.Link.ChannelSlug {
		t.Errorf("second channel = %q (%s), want %q apart from the first", second.Link.ChannelName, second.Link.ChannelSlug, want)
	}
}

func TestANameAnArchivedLinkHoldsStillGetsItsOwnChannel(t *testing.T) {
	e, _, _ := dispactEnv(t)
	if _, err := e.store.Link(e.seat(e.rep), RecordDeal, e.deal, LinkRequest{Mode: ModeCreate}); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE chat_link SET archived_at = now() WHERE deal_id = $1`, e.deal)
	if _, err := e.store.Link(e.seat(e.rep), RecordDeal, e.second, LinkRequest{Mode: ModeCreate}); err != nil {
		t.Fatalf("a name an archived link holds = %v, want a channel", err)
	}
}

func TestANameRefusedForItsRulesGetsTheKindSuffixName(t *testing.T) {
	e, _, _ := dispactEnv(t)
	e.exec(t, `UPDATE deal SET name = 'dm: Acme' WHERE id = $1`, e.deal)
	state, err := e.store.Link(e.seat(e.rep), RecordDeal, e.deal, LinkRequest{Mode: ModeCreate})
	if err != nil {
		t.Fatal(err)
	}
	if want := "deal-" + idSuffix(e.deal); state.Link.ChannelName != want {
		t.Errorf("channel = %q, want %q", state.Link.ChannelName, want)
	}
}
