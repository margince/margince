// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

// Which company accounts a member's one-time code can be sent to. Each case
// connects through the real store, and reads as a rep who holds no grant at all.

import (
	"net/http"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/chatmembers"
	"github.com/margince/margince/backend/internal/compose/integration"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (c *telegramEnv) wantCodeAccounts(t *testing.T, when string, want ...identity.CompanyChatAccount) {
	t.Helper()
	got, err := chatmembers.CompanyAccounts(c.DB())(c.strangerRepCtx(t, nil))
	if err != nil {
		t.Fatalf("%s: listing the accounts: %v", when, err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s: a code can be sent to %+v, want %+v", when, got, want)
	}
}

func TestAMemberReadsTheNumbersThatTakeACode(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	c.wantCodeAccounts(t, "before any connection")
	first, second := c.connectNumber(t, "700101"), c.connectNumber(t, "700102")
	one := identity.CompanyChatAccount{Network: identity.ChatWhatsApp, Label: "+49 30 700101"}
	two := identity.CompanyChatAccount{Network: identity.ChatWhatsApp, Label: "+49 30 700102"}
	c.wantCodeAccounts(t, "two connected numbers", one, two)

	var listed identityapi.ChatIdentityList
	if status := c.Call(t, http.MethodGet, "/v1/me/chat-identities", nil, nil, &listed); status != http.StatusOK {
		t.Fatalf("GET /me/chat-identities → %d, want 200", status)
	}
	if len(listed.CompanyAccounts) != 2 || listed.CompanyAccounts[0].Label != one.Label {
		t.Errorf("the endpoint serves %+v, want both numbers", listed.CompanyAccounts)
	}

	if status := c.Call(t, http.MethodPatch, "/v1/channel-connections/"+first.id+"/capture", integration.AnyMap{"enabled": false}, nil, nil); status != http.StatusNoContent {
		t.Fatalf("pausing a number → %d, want 204", status)
	}
	c.wantCodeAccounts(t, "one number paused", two)
	if status := c.Call(t, http.MethodDelete, "/v1/channel-connections/whatsapp/"+second.id, nil, nil, nil); status != http.StatusNoContent {
		t.Fatalf("disconnecting a number → %d, want 204", status)
	}
	c.wantCodeAccounts(t, "the other disconnected")
}

func TestAMemberReadsTheOANameAndNeverItsID(t *testing.T) {
	t.Parallel()
	c := setupZalo(t)
	c.connectOA(t, "7788001")
	got, err := chatmembers.CompanyAccounts(c.DB())(c.strangerRepCtx(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Network != identity.ChatZalo || got[0].Label == "" || got[0].Label == "7788001" {
		t.Errorf("a code can be sent to %+v, want the OA by its name", got)
	}
}

func TestTelegramNamesTheBotAndNeverAColleague(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	c.deliver(t, sub, businessUpdate{updateID: 6901, connectionID: "bc-code", ownerID: 880901, firstName: "Linh", enabled: true})
	row, _ := c.businessRow(t, "880901")
	if _, err := c.channelStore().ApproveBusinessConnection(c.adminCtx(t), ids.MustParse(row.id), c.readerTeam(t)); err != nil {
		t.Fatalf("approving: %v", err)
	}
	c.wantCodeAccounts(t, "a bot with an approved colleague's account",
		identity.CompanyChatAccount{Network: identity.ChatTelegram, Label: "@" + telegramBotUser})

	if err := capture.StopPollingChannelConnection(c.adminCtx(t), c.Pool, c.conn.ID, "reauth_required", "token refused"); err != nil {
		t.Fatalf("stopping the bot: %v", err)
	}
	c.wantCodeAccounts(t, "a bot nothing polls")
}
