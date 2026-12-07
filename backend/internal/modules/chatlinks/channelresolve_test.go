// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact/dispacttest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	roomSlug = "deal-example-one"
	roomName = "Deal Example One"
)

// identityChat is a Slack or Teams bot as the link engine sees it.
// It reads a channel only by identity, never by display name.
// Its list holds the channels the bot is in.
type identityChat struct {
	Chat
	list []chatwire.Channel
}

func (identityChat) Me(context.Context) (chatwire.Bot, error) {
	return chatwire.Bot{TeamID: "T"}, nil
}

func (c identityChat) Channels(context.Context) ([]chatwire.Channel, error) { return c.list, nil }

func (c identityChat) Channel(_ context.Context, id string) (chatwire.Channel, error) {
	for _, ch := range c.list {
		if ch.Slug == id {
			return ch, nil
		}
	}
	return chatwire.Channel{}, dispact.ErrChannelGone
}

func privateRoom(slug, name string) chatwire.Channel {
	posting := true
	return chatwire.Channel{Slug: slug, Name: name, IsPrivate: true, BotIsMember: true, PostingAllowed: &posting}
}

func linkExisting(t *testing.T, chat Chat, provider, typed string) (chatwire.Channel, error) {
	t.Helper()
	req := LinkRequest{Provider: provider, Mode: ModeExisting, Channel: typed}
	yes := true
	req.SummarizeHistory = &yes
	if err := validateLink(&req); err != nil {
		t.Fatalf("validateLink(%q) = %v", typed, err)
	}
	return resolveChannel(context.Background(), chat, nil, RecordDeal, ids.NewV7(), "Example deal", req)
}

type chatCase struct {
	name     string
	provider string
	chat     func(t *testing.T) Chat
	slug     string
	link     string
	typed    string
}

func dispactChat(native bool, build func(*dispacttest.Server)) func(t *testing.T) Chat {
	return func(t *testing.T) Chat {
		t.Helper()
		fake := dispacttest.New("team")
		build(fake)
		if native {
			fake.Native()
		}
		srv := httptest.NewServer(fake)
		t.Cleanup(srv.Close)
		client := dispact.New(srv.Client(), srv.URL, "gwapp_test")
		if native {
			return dispact.NewCanonical(client)
		}
		return client
	}
}

func listChat(channels ...chatwire.Channel) func(t *testing.T) Chat {
	return func(*testing.T) Chat { return identityChat{list: channels} }
}

func resolverCases() []chatCase {
	oneRoom := func(s *dispacttest.Server) { s.AddChannelNamed(roomSlug, roomName) }
	return []chatCase{
		{"dispact legacy", ProviderDispact, dispactChat(false, oneRoom), roomSlug, "https://chat.example.test/channels/" + roomSlug, roomName},
		{"dispact native", ProviderDispact, dispactChat(true, oneRoom), dispacttest.ChannelID(roomSlug), "https://chat.example.test/channels/id:" + dispacttest.ChannelID(roomSlug), roomName},
		{"slack", ProviderSlack, listChat(privateRoom("C0123ABC", roomName)), "C0123ABC", "https://slack.com/app_redirect?team=T1&channel=C0123ABC", roomName},
		{"slack web client", ProviderSlack, listChat(privateRoom("C0123ABC", roomName)), "C0123ABC", "https://app.slack.com/client/T01ABC/C0123ABC", roomName},
		{"teams", ProviderTeams, listChat(privateRoom("TEAM/19:abc@thread.tacv2", roomName)), "TEAM/19:abc@thread.tacv2", "https://teams.microsoft.com/l/channel/19:abc@thread.tacv2/Room?groupId=TEAM&tenantId=T", roomName},
	}
}

func TestATypedChannelNameOrLinkLinksTheChannelItNames(t *testing.T) {
	for _, tc := range resolverCases() {
		t.Run(tc.name, func(t *testing.T) {
			chat := tc.chat(t)
			for _, typed := range []string{tc.typed, "#" + tc.typed, "#" + strings.ToUpper(tc.typed), tc.slug, tc.link} {
				ch, err := linkExisting(t, chat, tc.provider, typed)
				if err != nil || ch.Slug != tc.slug {
					t.Errorf("typing %q linked %q, %v; want %q", typed, ch.Slug, err, tc.slug)
				}
			}
		})
	}
}

func TestATypedNameNoChannelHasIsNotFound(t *testing.T) {
	for _, tc := range resolverCases() {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := linkExisting(t, tc.chat(t), tc.provider, "no such room"); !errors.Is(err, ErrChannelNotFound) {
				t.Fatalf("an unknown name = %v, want ErrChannelNotFound", err)
			}
		})
	}
}

func TestATypedNameTwoChannelsShareAsksTheMemberToPick(t *testing.T) {
	twins := func(s *dispacttest.Server) {
		s.AddChannelNamed("twin-a", "Twin Room")
		s.AddChannelNamed("twin-b", "Twin Room")
	}
	for provider, chat := range map[string]Chat{
		"dispact legacy": dispactChat(false, twins)(t),
		"dispact native": dispactChat(true, twins)(t),
		ProviderSlack:    identityChat{list: []chatwire.Channel{privateRoom("C1", "Twin Room"), privateRoom("C2", "Twin Room")}},
		ProviderTeams:    identityChat{list: []chatwire.Channel{privateRoom("TEAM/a", "Twin Room"), privateRoom("TEAM/b", "Twin Room")}},
	} {
		if _, err := linkExisting(t, chat, providerOf(provider), "#twin room"); !errors.Is(err, ErrChannelAmbiguous) {
			t.Errorf("%s: a shared name = %v, want ErrChannelAmbiguous", provider, err)
		}
	}
}

func TestAPublicChannelStaysRefusedWhenTypedByName(t *testing.T) {
	public := func(s *dispacttest.Server) { s.AddPublicChannel("open-room") }
	for _, native := range []bool{false, true} {
		if _, err := linkExisting(t, dispactChat(native, public)(t), ProviderDispact, "Open-Room"); !errors.Is(err, ErrChannelNotPrivate) {
			t.Errorf("native=%v: a public channel = %v, want ErrChannelNotPrivate", native, err)
		}
	}
}

func TestAPublicChannelDoesNotMakeAPrivateChannelsNameAmbiguous(t *testing.T) {
	public := chatwire.Channel{Slug: "C9", Name: "Shared Name", BotIsMember: true}
	chat := identityChat{list: []chatwire.Channel{public, privateRoom("C8", "Shared Name")}}
	ch, err := linkExisting(t, chat, ProviderSlack, "shared name")
	if err != nil || ch.Slug != "C8" {
		t.Fatalf("linked %q, %v; want the private channel", ch.Slug, err)
	}
}

func TestTwoPublicChannelsSharingANameAreRefusedAsPublic(t *testing.T) {
	twin := func(slug string) chatwire.Channel {
		return chatwire.Channel{Slug: slug, Name: "Twin", BotIsMember: true}
	}
	chat := identityChat{list: []chatwire.Channel{twin("C1"), twin("C2")}}
	if _, err := linkExisting(t, chat, ProviderSlack, "twin"); !errors.Is(err, ErrChannelNotPrivate) {
		t.Fatalf("two public twins = %v, want ErrChannelNotPrivate", err)
	}
}

// unlistedChat is a bot whose channel list must not be read.
type unlistedChat struct {
	identityChat
	t *testing.T
}

func (c unlistedChat) Channels(context.Context) ([]chatwire.Channel, error) {
	c.t.Error("a parsed channel link read the channel list")
	return nil, errors.New("channel list unavailable")
}

func TestAChannelLinkLinksWithoutReadingTheChannelList(t *testing.T) {
	chat := unlistedChat{identityChat{list: []chatwire.Channel{privateRoom("C0123ABC", roomName), privateRoom("TEAM/19:abc", roomName)}}, t}
	for _, tc := range []struct{ provider, link, want string }{
		{ProviderSlack, "https://acme.slack.com/archives/C0123ABC", "C0123ABC"},
		{ProviderSlack, "https://acme.slack.com/archives/c0123abc", "C0123ABC"},
		{ProviderTeams, "https://teams.microsoft.com/l/channel/19%3Aabc/Room?groupId=TEAM", "TEAM/19:abc"},
	} {
		if ch, err := linkExisting(t, chat, tc.provider, tc.link); err != nil || ch.Slug != tc.want {
			t.Errorf("%s = %q, %v; want linked as %q", tc.link, ch.Slug, err, tc.want)
		}
	}
}

func providerOf(label string) string {
	if strings.HasPrefix(label, "dispact") {
		return ProviderDispact
	}
	return label
}

func TestACraftedChannelLinkIsNotTakenForAChannel(t *testing.T) {
	chat := identityChat{list: []chatwire.Channel{privateRoom("C0123ABC", roomName), privateRoom("TEAM/19:abc", roomName)}}
	for _, tc := range []struct {
		provider, link string
		want           string
		err            error
	}{
		{ProviderSlack, "https://acme.slack.com/archives/C0123ABC/p1700", "C0123ABC", nil},
		{ProviderSlack, "https://app.slack.com/archives/C0123ABC", "C0123ABC", nil},
		{ProviderSlack, "https://app.slack.com/client/T01ABC/C0123ABC", "C0123ABC", nil},
		{ProviderSlack, "https://app.slack.com/client/T01ABC/C0123ABC/thread/C0123ABC-1700", "C0123ABC", nil},
		{ProviderSlack, "https://app.slack.com/client/T01ABC/C0123ABC?channel=C9999", "", ErrChannelNotFound},
		{ProviderSlack, "https://acme.slack.com/client/T01ABC/C0123ABC", "https://acme.slack.com/client/T01ABC/C0123ABC", nil},
		{ProviderSlack, "https://app.slack.com/client/T01ABC", "https://app.slack.com/client/T01ABC", nil},
		{ProviderSlack, "https://acme.slack.com/archives/C0123ABC?channel=C9999", "", ErrChannelNotFound},
		{ProviderSlack, "http://acme.slack.com/archives/C0123ABC", "http://acme.slack.com/archives/C0123ABC", nil},
		{ProviderSlack, "https://evil.example/archives/C0123ABC", "https://evil.example/archives/C0123ABC", nil},
		{ProviderSlack, "https://notslack.com/archives/C0123ABC", "https://notslack.com/archives/C0123ABC", nil},
		{ProviderTeams, "https://teams.microsoft.com/l/channel/19%3Aabc/Room?groupId=TEAM&tenantId=T", "TEAM/19:abc", nil},
		{ProviderTeams, "https://teams.microsoft.com/l/channel/19%3Aabc/Room?groupId=TEAM", "TEAM/19:abc", nil},
		{ProviderTeams, "https://Teams.Microsoft.com/l/channel/19%3Aabc/Room?groupId=TEAM", "TEAM/19:abc", nil},
		{ProviderTeams, "https://teams.microsoft.com/l/channel/19%3Aabc/Room?groupId=TEAM&tenantId=OTHER", "", ErrChannelNotFound},
		{ProviderTeams, "https://evil.example/l/channel/19%3Aabc/Room?groupId=TEAM", "https://evil.example/l/channel/19%3Aabc/Room?groupId=TEAM", nil},
		{ProviderTeams, "https://teams.microsoft.com/l/message/19%3Aabc/Room?groupId=TEAM", "https://teams.microsoft.com/l/message/19%3Aabc/Room?groupId=TEAM", nil},
		{ProviderTeams, "https://teams.microsoft.com/l/channel/19%3Aabc/Room", "https://teams.microsoft.com/l/channel/19%3Aabc/Room", nil},
	} {
		got, _, err := identityOf(context.Background(), chat, tc.provider, tc.link)
		if !errors.Is(err, tc.err) || got != tc.want {
			t.Errorf("identityOf(%s, %q) = %q, %v; want %q, %v", tc.provider, tc.link, got, err, tc.want, tc.err)
		}
	}
}

// readChat is a Dispact bot whose list names channels by slug and whose read
// gives the display name.
type readChat struct {
	Chat
	list    []chatwire.Channel
	names   map[string]string
	failing string
	reads   atomic.Int32
}

func (c *readChat) Channels(context.Context) ([]chatwire.Channel, error) { return c.list, nil }

func (c *readChat) Channel(_ context.Context, slug string) (chatwire.Channel, error) {
	if _, known := c.names[slug]; !known {
		return chatwire.Channel{}, dispact.ErrChannelGone
	}
	c.reads.Add(1)
	if slug == c.failing {
		return chatwire.Channel{}, errors.New("connection reset")
	}
	return chatwire.Channel{Slug: slug, Name: c.names[slug], IsPrivate: true, BotIsMember: true}, nil
}

func dispactList(n int) ([]chatwire.Channel, map[string]string) {
	var list []chatwire.Channel
	names := map[string]string{}
	for i := range n {
		slug := fmt.Sprintf("room-%d", i)
		list = append(list, chatwire.Channel{Slug: slug, Name: slug, IsPrivate: true, BotIsMember: true})
		names[slug] = fmt.Sprintf("Display %d", i)
	}
	return list, names
}

func TestADisplayNameIsNeverResolvedFromAPartOfTheList(t *testing.T) {
	list, names := dispactList(maxNameReads + 1)
	chat := &readChat{list: list, names: names}
	if _, err := linkExisting(t, chat, ProviderDispact, "Display 3"); !errors.Is(err, ErrChannelNotFound) || chat.reads.Load() != 0 {
		t.Fatalf("over the cap: %v after %d reads, want not found with no read", err, chat.reads.Load())
	}
	list, names = dispactList(maxNameReads)
	chat = &readChat{list: list, names: names}
	if ch, err := linkExisting(t, chat, ProviderDispact, "Display 3"); err != nil || ch.Slug != "room-3" {
		t.Fatalf("at the cap: %q, %v; want room-3", ch.Slug, err)
	}
}

func TestAFailedNameReadDoesNotLinkTheOtherChannelWithTheName(t *testing.T) {
	list, names := dispactList(2)
	names["room-0"], names["room-1"] = "Twin", "Twin"
	chat := &readChat{list: list, names: names, failing: "room-0"}
	if ch, err := linkExisting(t, chat, ProviderDispact, "twin"); !errors.Is(err, ErrChatUnreachable) {
		t.Fatalf("a failed read linked %q, %v; want ErrChatUnreachable", ch.Slug, err)
	}
}
