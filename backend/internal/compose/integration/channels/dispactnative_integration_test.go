// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact/dispacttest"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/keyvault"
)

const (
	nativeSlug    = "native-chat"
	nativeAdmin   = nativeSlug + "@fable.test"
	nativeChannel = "acme-renewal"
)

// setupNativeDispact connects the fake Dispact in native mode as the
// installation's bot. With personal, the admin also connects their own account.
func setupNativeDispact(t *testing.T, personal bool) *apptest.TwoDoors {
	t.Helper()
	chat := dispacttest.New("native-team")
	chat.AddChannel(nativeChannel)
	chat.AddPublicChannel("lobby")
	chat.Native(dispacttest.Member{ID: "U-ADMIN", Name: "Admin", Email: nativeAdmin, Token: "pat_native_admin"})
	server := httptest.NewServer(chat)
	t.Cleanup(server.Close)
	inserter, err := jobs.NewInserter(apptest.EarlyPool(t), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	d := apptest.SetupTwoDoors(t, nativeSlug, []compose.Option{
		compose.WithChannelSurface(), compose.WithKeyvault(keyvault.NewMemory()), compose.WithChatLinks(inserter, true, nil),
		compose.WithMessengerOAuth(compose.GraphConfig{}, true),
	}, "read", "write", "send")
	var connected map[string]any
	if status := d.E.Call(t, http.MethodPost, "/v1/channel-connections", integration.AnyMap{
		"provider": "dispact", "botToken": "gwapp_native", "address": server.URL,
	}, nil, &connected); status != http.StatusCreated {
		t.Fatalf("connecting the bot → %d %v", status, connected)
	}
	if personal {
		if status := d.E.Call(t, http.MethodPost, "/v1/messenger/dispact/credential", integration.AnyMap{
			"personal_token": "pat_native_admin",
		}, nil, nil); status != http.StatusNoContent {
			t.Fatalf("connecting the admin's own account → %d", status)
		}
	}
	return d
}

func linkArgs(deal, channel string) map[string]any {
	return map[string]any{"record_type": "deal", "id": deal, "request_body": map[string]any{
		"mode": "existing", "channel": channel, "summarize_history": false,
	}}
}

func TestAnAgentRelinksANativeDispactChannelThroughItsMembersOwnAccount(t *testing.T) {
	t.Parallel()
	d := setupNativeDispact(t, true)
	deal := apptest.CreateOpenDeal(t, d.E, apptest.DefaultPipeline(t, d.E))
	if got := d.MCP.Call(t, "link_channel", linkArgs(deal, nativeChannel)); got.IsError {
		t.Fatalf("the agent could not link a channel its member can see: %s", got.Text)
	}
	if got := d.MCP.Call(t, "unlink_channel", map[string]any{"record_type": "deal", "id": deal}); got.IsError {
		t.Fatalf("the agent could not remove the link: %s", got.Text)
	}
	if got := d.MCP.Call(t, "link_channel", linkArgs(deal, nativeChannel)); got.IsError {
		t.Fatalf("the agent could not link the channel again: %s", got.Text)
	}
	var state struct {
		State string `json:"state"`
		Link  struct {
			ChannelName string `json:"channel_name"`
		} `json:"link"`
	}
	if status := d.E.Call(t, http.MethodGet, "/v1/channel-links/deal/"+deal, nil, nil, &state); status != http.StatusOK || state.State != "linked" || state.Link.ChannelName != nativeChannel {
		t.Fatalf("after the relink the deal shows %d %+v", status, state)
	}
}

func TestAnAgentIsToldWhyANativeChannelCannotBeLinked(t *testing.T) {
	t.Parallel()
	d := setupNativeDispact(t, true)
	deal := apptest.CreateOpenDeal(t, d.E, apptest.DefaultPipeline(t, d.E))
	if got := d.MCP.Call(t, "link_channel", linkArgs(deal, "lobby")); !got.IsError || !strings.Contains(got.Text, "channel_not_private") {
		t.Fatalf("a public channel answered %+v, want channel_not_private", got)
	}
}

func TestAnAgentWhoseMemberConnectedNoAccountCannotLinkANativeChannel(t *testing.T) {
	t.Parallel()
	d := setupNativeDispact(t, false)
	deal := apptest.CreateOpenDeal(t, d.E, apptest.DefaultPipeline(t, d.E))
	if got := d.MCP.Call(t, "link_channel", linkArgs(deal, nativeChannel)); !got.IsError {
		t.Fatalf("an agent linked without its member's own account: %s", got.Text)
	}
}
