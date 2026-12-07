// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatlinks

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact/dispacttest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

func channelCount(t *testing.T, chat *dispact.Client) int {
	t.Helper()
	channels, err := chat.Channels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return len(channels)
}

func TestANameALinkOnAProjectTheCallerMayNotReadIsRefusedNotCopied(t *testing.T) {
	t.Parallel()
	e, chat, _ := dispactEnv(t)
	e.exec(t, `UPDATE project SET name = 'Acme renewal' WHERE id = $1`, e.project)
	if _, err := e.store.Link(e.seat(e.rep), RecordProject, e.project, LinkRequest{Mode: ModeCreate}); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, e.second, e.other)
	e.store.viewers = func(_ context.Context, _ pgx.Tx, _ string, _ ids.UUID, members []ids.UUID) ([]Viewer, error) {
		return []Viewer{{ID: e.other, Email: "rep-" + e.other.String() + "@chat.test"}}, nil
	}
	before := channelCount(t, chat)
	dealOnly := e.seatWith(e.other, principal.RowScopeOwn, map[string]principal.ObjectGrant{RecordDeal: {Read: true, Update: true}})
	_, err := e.store.Link(dealOnly, RecordDeal, e.second, LinkRequest{Mode: ModeCreate})
	if !errors.Is(err, ErrChannelNameTaken) {
		t.Fatalf("create under a name a project the caller may not read holds = %v, want ErrChannelNameTaken", err)
	}
	if got := channelCount(t, chat); got != before {
		t.Errorf("the chat has %d channels, want the %d it had", got, before)
	}
}

func TestANameALinkedChannelWasRenamedAwayFromIsRefusedNotCopied(t *testing.T) {
	t.Parallel()
	e, chat, fake := dispactEnv(t)
	first, err := e.store.Link(e.seat(e.rep), RecordDeal, e.deal, LinkRequest{Mode: ModeCreate})
	if err != nil {
		t.Fatal(err)
	}
	fake.AddChannelNamed(first.Link.ChannelSlug, "Renamed in the chat")
	fake.AddChannelNamed("by-hand", "Acme renewal")
	before := channelCount(t, chat)
	_, err = e.store.Link(e.seat(e.rep), RecordDeal, e.second, LinkRequest{Mode: ModeCreate})
	if !errors.Is(err, ErrChannelNameTaken) {
		t.Fatalf("create under a name only a renamed link remembers = %v, want ErrChannelNameTaken", err)
	}
	if got := channelCount(t, chat); got != before {
		t.Errorf("the chat has %d channels, want the %d it had", got, before)
	}
}

func TestANameALinkHoldsInOtherCaseStillGetsItsOwnChannel(t *testing.T) {
	t.Parallel()
	e, _, _ := dispactEnv(t)
	if _, err := e.store.Link(e.seat(e.rep), RecordDeal, e.deal, LinkRequest{Mode: ModeCreate}); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE deal SET name = 'ACME RENEWAL' WHERE id = $1`, e.second)
	if _, err := e.store.Link(e.seat(e.rep), RecordDeal, e.second, LinkRequest{Mode: ModeCreate}); err != nil {
		t.Fatalf("a name a link holds in other case = %v, want a channel", err)
	}
}

func TestANameALinkOnAnotherConnectionHoldsIsRefused(t *testing.T) {
	t.Parallel()
	e, _, _ := dispactEnv(t)
	if _, err := e.store.Link(e.seat(e.rep), RecordDeal, e.deal, LinkRequest{Mode: ModeCreate}); err != nil {
		t.Fatal(err)
	}
	elsewhere := ids.NewV7()
	e.exec(t, `INSERT INTO channel_connection (id, provider, channel_id, channel_label, address, credential_ref, status, connected_by, archived_at)
		VALUES ($1, 'dispact', 'other-team', 'Other', 'https://other.test', 'ref', 'disconnected', $2, now())`, elsewhere, e.rep)
	e.exec(t, `UPDATE chat_link SET connection_id = $1`, elsewhere)
	_, err := e.store.Link(e.seat(e.rep), RecordDeal, e.second, LinkRequest{Mode: ModeCreate})
	if !errors.Is(err, ErrChannelNameTaken) {
		t.Fatalf("create under a name a link on another connection holds = %v, want ErrChannelNameTaken", err)
	}
}
