// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/modules/chatlinks/teams"
)

type teamRoutingHTTP struct{ t *testing.T }

func (h teamRoutingHTTP) Do(r *http.Request) (*http.Response, error) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/v1.0/"), "/")
	if len(parts) < 2 || parts[0] != "teams" {
		h.t.Fatalf("unexpected Graph path: %s", r.URL.Path)
	}
	team := parts[1]
	body := `{"id":"` + team + `","displayName":"` + team + `"}`
	if len(parts) > 2 {
		switch parts[2] {
		case "installedApps":
			body = `{"value":[{"teamsAppDefinition":{"bot":{"id":"APP"}}}]}`
		case "channels":
			if len(parts) == 3 {
				body = `{"value":[{"id":"CHANNEL","displayName":"General","membershipType":"standard"}]}`
				break
			}
			body = `{"id":"CHANNEL","displayName":"` + team + ` pilot","membershipType":"standard"}`
		case "members":
			body = `{"value":[{"@odata.type":"#microsoft.graph.aadUserConversationMember","userId":"ME","tenantId":"TENANT","roles":["owner"]},{"@odata.type":"#microsoft.graph.aadUserConversationMember","userId":"BOT","tenantId":"TENANT","roles":[]}]}`
		default:
			h.t.Fatalf("unexpected team resource: %s", r.URL.Path)
		}
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

func TestApprovedTeamRouterPreservesEachChannelAndRejectsOtherTenants(t *testing.T) {
	credential := chatwire.BotCredential{Workspace: "TENANT", Member: "A", NativeTeam: "native-a", BotMember: "BOT", ServiceURL: "https://smba.trafficmanager.net/amer/", Credential: messaging.Credential{AppID: "APP"}}
	first := teams.NewBot(teamRoutingHTTP{t}, "graph", "connector", credential)
	credential.Member, credential.NativeTeam = "B", "native-b"
	second, err := first.ForTeam(credential)
	if err != nil {
		t.Fatal(err)
	}
	router := teamChats{bots: map[string]*teams.Bot{}}
	router.addTeam("A", first)
	router.addTeam("B", second)
	for _, team := range []string{"A", "B"} {
		channel, err := router.Channel(context.Background(), team+"/CHANNEL")
		if err != nil || channel.Slug != team+"/CHANNEL" || channel.Name != team+" pilot" {
			t.Fatalf("wrong team route: %+v %v", channel, err)
		}
	}
	if _, err := router.Channel(context.Background(), "UNAPPROVED/CHANNEL"); !errors.Is(err, chatwire.ErrNotMember) {
		t.Fatalf("unapproved team accepted: %v", err)
	}
	channels, err := router.Channels(context.Background())
	if err != nil || len(channels) != 2 || channels[0].Name != "A / General" || channels[1].Name != "B / General" {
		t.Fatalf("ambiguous team choices: %+v %v", channels, err)
	}
	location, err := router.LocateMessage(context.Background(), "B/CHANNEL", "1234")
	if err != nil || location.Root != "1234" {
		t.Fatalf("second-team source not routed: %+v %v", location, err)
	}
	if _, err := router.LocateMessage(context.Background(), "OTHER/CHANNEL", "1234"); !errors.Is(err, chatwire.ErrNotMember) {
		t.Fatalf("unapproved source routed: %v", err)
	}
	credential.Workspace = "OTHER_TENANT"
	if _, err := first.ForTeam(credential); !errors.Is(err, messaging.ErrInvalid) {
		t.Fatalf("cross-tenant token reuse: %v", err)
	}
}

func TestATeamsLinkReachesItsBotWhateverTheCaseOfItsTeamID(t *testing.T) {
	credential := chatwire.BotCredential{Workspace: "TENANT", Member: "AAAA-1111", NativeTeam: "native-a", BotMember: "BOT", ServiceURL: "https://smba.trafficmanager.net/amer/", Credential: messaging.Credential{AppID: "APP"}}
	first := teams.NewBot(teamRoutingHTTP{t}, "graph", "connector", credential)
	credential.Member, credential.NativeTeam = "bbbb-2222", "native-b"
	second, err := first.ForTeam(credential)
	if err != nil {
		t.Fatal(err)
	}
	router := teamChats{bots: map[string]*teams.Bot{}}
	router.addTeam("AAAA-1111", first)
	router.addTeam("bbbb-2222", second)
	for slug, want := range map[string]string{"aaaa-1111/CHANNEL": "AAAA-1111/CHANNEL", "BBBB-2222/CHANNEL": "bbbb-2222/CHANNEL"} {
		if channel, err := router.Channel(context.Background(), slug); err != nil || channel.Slug != want {
			t.Errorf("%s = %+v %v; want its bot's slug %s", slug, channel, err, want)
		}
	}
}

func TestAPastedTeamsLinkLinksUnderTheBotsSpellingOfItsTeam(t *testing.T) {
	credential := chatwire.BotCredential{Workspace: "TENANT", Member: "AAAA-1111", NativeTeam: "native-a", BotMember: "BOT", ServiceURL: "https://smba.trafficmanager.net/amer/", Credential: messaging.Credential{AppID: "APP"}}
	router := &teamChats{bots: map[string]*teams.Bot{}}
	router.addTeam("AAAA-1111", teams.NewBot(teamRoutingHTTP{t}, "graph", "connector", credential))
	ctx := context.Background()
	typed, err := chatlinks.ChannelIdentity(ctx, router, chatlinks.ProviderTeams, "https://teams.microsoft.com/l/channel/CHANNEL/Room?groupId=aaaa-1111")
	if err != nil {
		t.Fatal(err)
	}
	channel, err := chatlinks.LiveChannel(ctx, router, typed)
	if err != nil || channel.Slug != "AAAA-1111/CHANNEL" {
		t.Fatalf("linked %+v, %v; want slug AAAA-1111/CHANNEL", channel, err)
	}
}

func TestATeamsChannelIsTypedByTheNameTheProductionListGivesIt(t *testing.T) {
	credential := chatwire.BotCredential{Workspace: "TENANT", Member: "A", NativeTeam: "native-a", BotMember: "BOT", ServiceURL: "https://smba.trafficmanager.net/amer/", Credential: messaging.Credential{AppID: "APP"}}
	first := teams.NewBot(teamRoutingHTTP{t}, "graph", "connector", credential)
	credential.Member, credential.NativeTeam = "B", "native-b"
	second, err := first.ForTeam(credential)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	one := &teamChats{Bot: first, bots: map[string]*teams.Bot{"A": first}}
	for _, typed := range []string{"General", "#general", "A / General", "a / general", "A/CHANNEL"} {
		if got, err := chatlinks.ChannelIdentity(ctx, one, chatlinks.ProviderTeams, typed); err != nil || got != "A/CHANNEL" {
			t.Errorf("one team, typing %q = %q, %v; want A/CHANNEL", typed, got, err)
		}
	}
	two := &teamChats{Bot: first, bots: map[string]*teams.Bot{"A": first, "B": second}}
	if _, err := chatlinks.ChannelIdentity(ctx, two, chatlinks.ProviderTeams, "General"); !errors.Is(err, chatlinks.ErrChannelAmbiguous) {
		t.Errorf("two teams with a General = %v, want ErrChannelAmbiguous", err)
	}
	if got, err := chatlinks.ChannelIdentity(ctx, two, chatlinks.ProviderTeams, "B / General"); err != nil || got != "B/CHANNEL" {
		t.Errorf("typing the full name = %q, %v; want B/CHANNEL", got, err)
	}
}

func TestADeliveryPreviewMatchesALinkStoredInAnotherCaseOfItsTeam(t *testing.T) {
	credential := chatwire.BotCredential{Workspace: "TENANT", Member: "A", NativeTeam: "native-a", BotMember: "BOT", ServiceURL: "https://smba.trafficmanager.net/amer/", Credential: messaging.Credential{AppID: "APP"}}
	ctx := context.Background()
	room, err := teams.NewBot(teamRoutingHTTP{t}, "graph", "connector", credential).Audience(ctx, "a/CHANNEL")
	if err != nil {
		t.Fatal(err)
	}
	personal := teams.New(teamRoutingHTTP{t}, "token", "TENANT", "ME")
	if err := previewAudienceMatches(ctx, personal, outboundAudience{conversation: room, bot: "BOT"}); err != nil {
		t.Fatalf("a link stored as a/CHANNEL under bot team A = %v; want its preview to match", err)
	}
}

func TestATeamTheInstallationDidNotApproveHasNoRoots(t *testing.T) {
	router := &teamChats{bots: map[string]*teams.Bot{}}
	if _, err := router.Roots(context.Background(), "UNAPPROVED/CHANNEL", time.Time{}, ""); !errors.Is(err, chatwire.ErrNotMember) {
		t.Fatalf("Roots of an unapproved team = %v, want ErrNotMember", err)
	}
}
