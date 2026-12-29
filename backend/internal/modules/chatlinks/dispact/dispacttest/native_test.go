// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dispacttest_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact/dispacttest"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
)

const room = "acme-renewal"

var admin = dispacttest.Member{ID: "U-ADMIN", Name: "Admin", Email: "admin@demo.test", Token: "pat_admin"}

func nativeChat(t *testing.T) *httptest.Server {
	t.Helper()
	chat := dispacttest.New("team")
	chat.AddChannel(room)
	posted := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	chat.Seed(room,
		dispacttest.Message{Seq: 1, UserName: "Maya", Text: "Can we hold 6 percent?", PostedAt: posted, ReplyCount: 1},
		dispacttest.Message{Seq: 2, ThreadSeq: 1, UserName: "Admin", Text: "Yes, until Friday.", PostedAt: posted.Add(time.Minute)},
		dispacttest.Message{Seq: 3, UserName: "Maya", Text: "Contract goes out Monday.", PostedAt: posted.Add(time.Hour)},
	)
	chat.Native(admin)
	server := httptest.NewServer(chat)
	t.Cleanup(server.Close)
	return server
}

func TestNativeModeReadsAsDispactsCanonicalAPI(t *testing.T) {
	server := nativeChat(t)
	ctx := context.Background()
	bot := dispact.New(server.Client(), server.URL, "gwapp_test")
	me, err := bot.Me(ctx)
	if err != nil || !dispact.CanonicalAvailable(me) {
		t.Fatalf("the bot is not read as canonical: %+v %v", me, err)
	}
	canonical := dispact.NewCanonical(bot)
	channel, err := canonical.Channel(ctx, room)
	if err != nil || channel.Slug != dispacttest.ChannelID(room) || !channel.IsPrivate || !channel.BotIsMember {
		t.Fatalf("channel by slug: %+v %v", channel, err)
	}
	audience, err := canonical.Audience(ctx, channel.Slug)
	if err != nil || !audience.AudienceKnown || !messaging.HasActiveMember(audience.Members, admin.ID) {
		t.Fatalf("audience: %+v %v", audience, err)
	}
	roots, err := canonical.Roots(ctx, channel.Slug, time.Time{}, "")
	if err != nil || len(roots.Roots) != 2 || roots.Roots[0].ID != dispacttest.MessageID(room, 1) {
		t.Fatalf("roots: %+v %v", roots, err)
	}
	thread, err := canonical.Thread(ctx, channel.Slug, dispacttest.MessageID(room, 1), "")
	if err != nil || len(thread.Messages) != 2 || thread.Messages[1].Text != "Yes, until Friday." {
		t.Fatalf("thread: %+v %v", thread, err)
	}
	located, err := canonical.LocateMessage(ctx, channel.Slug, dispacttest.TS(2))
	if err != nil || located.Message != dispacttest.MessageID(room, 2) || located.Root != dispacttest.MessageID(room, 1) {
		t.Fatalf("a reply by seq locates %+v %v, want its own id under its root", located, err)
	}
	for _, reference := range []string{"#" + channel.Name + ":2", "#" + room + ":2"} {
		if named, err := canonical.LocateMessage(ctx, channel.Slug, reference); err != nil || named != located {
			t.Errorf("%s locates %+v %v, want the reply %+v", reference, named, err, located)
		}
	}
	if _, err := canonical.LocateMessage(ctx, channel.Slug, "#"+dispacttest.ChannelID("another-room")+":2"); !errors.Is(err, messaging.ErrInvalid) {
		t.Errorf("a sequence in another channel: %v, want ErrInvalid", err)
	}
	if _, err := canonical.Post(ctx, channel.Slug, "Deal card", "card-1", ""); err != nil {
		t.Fatal(err)
	}
}

func TestNativeModeAnswersAPersonOnlyWithTheirOwnToken(t *testing.T) {
	server := nativeChat(t)
	ctx := context.Background()
	member := dispact.NewParticipant(server.Client(), server.URL, admin.Token, "team", "")
	identity, err := member.Identity(ctx)
	if err != nil || identity.Member.ID != admin.ID || identity.Workspace != "team" {
		t.Fatalf("identity: %+v %v", identity, err)
	}
	seen, err := dispact.NewParticipant(server.Client(), server.URL, admin.Token, "team", admin.ID).Conversation(ctx, dispacttest.ChannelID(room))
	if err != nil || seen.ID != dispacttest.ChannelID(room) || seen.Access != "private" || !seen.AudienceKnown {
		t.Fatalf("the member's view of the channel: %+v %v", seen, err)
	}
	stranger := dispact.NewParticipant(server.Client(), server.URL, "pat_nobody", "team", "")
	if _, err := stranger.Identity(ctx); !errors.Is(err, messaging.ErrUnauthorized) {
		t.Fatalf("an unknown token was answered: %v", err)
	}
}

func TestPlainModeStaysTheBotAPIWithoutNativeIDs(t *testing.T) {
	chat := dispacttest.New("team")
	chat.AddChannel(room)
	server := httptest.NewServer(chat)
	t.Cleanup(server.Close)
	bot := dispact.New(server.Client(), server.URL, "gwapp_test")
	me, err := bot.Me(context.Background())
	if err != nil || dispact.CanonicalAvailable(me) || len(me.Capabilities) != 0 {
		t.Fatalf("a plain bot reported native capabilities: %+v %v", me, err)
	}
	channels, err := bot.Channels(context.Background())
	if err != nil || !slices.ContainsFunc(channels, func(c dispact.Channel) bool { return c.NativeID == "id-"+room }) {
		t.Fatalf("plain listing changed: %+v %v", channels, err)
	}
}

func TestNativeModeRefusesWhatItDoesNotHold(t *testing.T) {
	server := nativeChat(t)
	ctx := context.Background()
	canonical := dispact.NewCanonical(dispact.New(server.Client(), server.URL, "gwapp_test"))
	channel := dispacttest.ChannelID(room)
	located, err := canonical.LocateMessage(ctx, channel, dispacttest.MessageID(room, 3))
	if err != nil || located.Message != dispacttest.MessageID(room, 3) || located.Root != located.Message {
		t.Fatalf("a root found by its own id: %+v %v", located, err)
	}
	if _, err := canonical.LocateMessage(ctx, channel, dispacttest.MessageID(room, 9)); err == nil {
		t.Error("a message the channel never held was located")
	}
	if _, err := canonical.Thread(ctx, channel, dispacttest.MessageID(room, 9), ""); err == nil {
		t.Error("a thread the channel never held was read")
	}
	if _, err := canonical.Channel(ctx, dispacttest.ChannelID("nowhere")); err == nil {
		t.Error("a channel id nobody gave was found")
	}
	for path, want := range map[string]int{"/api/users/nobody": http.StatusNotFound, "/api/dms": http.StatusNotFound, "/api/channels/nowhere": http.StatusNotFound} {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+admin.Token)
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if response.StatusCode != want {
			t.Errorf("%s answered %d, want %d", path, response.StatusCode, want)
		}
	}
}

func TestNativeModeFindsAChannelKnownOnlyByItsHistory(t *testing.T) {
	chat := dispacttest.New("team")
	chat.SeedEveryChannel(dispacttest.Message{Seq: 1, UserName: "Maya", Text: "Shared talk", PostedAt: time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)})
	chat.Seed("seeded-only", dispacttest.Message{Seq: 2, UserName: "Maya", Text: "Own talk", PostedAt: time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)})
	chat.Native(admin)
	server := httptest.NewServer(chat)
	t.Cleanup(server.Close)
	ctx := context.Background()
	canonical := dispact.NewCanonical(dispact.New(server.Client(), server.URL, "gwapp_test"))
	if channel, err := canonical.Channel(ctx, dispacttest.ChannelID("seeded-only")); err != nil || channel.Name != "seeded-only" {
		t.Fatalf("a channel known by its history: %+v %v", channel, err)
	}
	page, err := canonical.History(ctx, dispacttest.ChannelID("never-seeded"), 0, 10)
	if err != nil || len(page.Messages) != 1 || page.Messages[0].Text != "Shared talk" {
		t.Fatalf("a channel with no history of its own reads the shared one: %+v %v", page, err)
	}
}

func TestPlainModeHistoryCarriesNoNativeIDs(t *testing.T) {
	chat := dispacttest.New("team")
	chat.AddChannel(room)
	chat.Seed(room, dispacttest.Message{Seq: 1, UserName: "Maya", Text: "Hi", PostedAt: time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)})
	server := httptest.NewServer(chat)
	t.Cleanup(server.Close)
	page, err := dispact.New(server.Client(), server.URL, "gwapp_test").History(context.Background(), room, 0, 10)
	if err != nil || len(page.Messages) != 1 || page.Messages[0].NativeID != "" {
		t.Fatalf("plain history: %+v %v", page, err)
	}
}

func TestNativeModeLeavesTheBotOffARosterItIsNotOn(t *testing.T) {
	chat := dispacttest.New("team")
	chat.AddChannelWithoutBot("board-room")
	chat.Native(admin)
	server := httptest.NewServer(chat)
	t.Cleanup(server.Close)
	canonical := dispact.NewCanonical(dispact.New(server.Client(), server.URL, "gwapp_test"))
	if _, err := canonical.Audience(context.Background(), dispacttest.ChannelID("board-room")); err == nil {
		t.Fatal("a channel the bot is not in answered an audience")
	}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL+"/api/bot/channels/id:"+dispacttest.ChannelID("board-room")+"/members", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer gwapp_test")
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	})
	var page struct {
		Members []struct {
			ID string `json:"id"`
		} `json:"members"`
	}
	if err := json.NewDecoder(response.Body).Decode(&page); err != nil {
		t.Fatal(err)
	}
	if len(page.Members) != 1 || page.Members[0].ID != admin.ID {
		t.Fatalf("the roster of a channel without the bot: %+v", page.Members)
	}
}

func TestNativeModeCreatesAChannelUnderTheIDItListsItBy(t *testing.T) {
	server := nativeChat(t)
	for _, attempt := range []string{"first", "retried"} {
		body := strings.NewReader(`{"name":"Board Room","is_private":true,"external_key":"deal-1"}`)
		request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, server.URL+"/api/bot/channels", body)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer gwapp_test")
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		var created struct {
			Channel   string `json:"channel"`
			ChannelID string `json:"channel_id"`
		}
		decodeErr := json.NewDecoder(response.Body).Decode(&created)
		if err := errors.Join(decodeErr, response.Body.Close()); err != nil {
			t.Fatal(err)
		}
		if created.Channel == "" || created.ChannelID != dispacttest.ChannelID(created.Channel) {
			t.Fatalf("the %s create answered %+v, want the id the channel is listed by", attempt, created)
		}
	}
}
