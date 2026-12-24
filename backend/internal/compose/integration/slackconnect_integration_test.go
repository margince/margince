// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

import (
	"crypto/rand"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/keyvault"
)

// setupSlackInstall is an installation with team messaging composed and its
// Slack app saved.
func setupSlackInstall(t *testing.T) *apptest.AppEnv {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	pool := apptest.EarlyPool(t)
	vault, err := keyvault.New(keyvault.Config{RootKey: key, Pool: pool})
	if err != nil {
		t.Fatal(err)
	}
	inserter, err := jobs.NewInserter(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	e := apptest.SetupAppWithOptions(t,
		compose.WithChannelSurface(), compose.WithKeyvault(vault), compose.WithChatLinks(inserter, true, nil),
		compose.WithMessengerOAuth(compose.GraphConfig{StateKey: strings.Repeat("k", 64), PublicBaseURL: "https://crm.example.test"}, true))
	e.BootstrapWorkspace(t)
	secret, signing := "synthetic-slack-client-secret", "0123456789abcdef0123456789abcdef"
	input := identityapi.ConnectorAppInput{ClientId: "123.456", ClientSecret: &secret, SigningSecret: &signing}
	if status := e.Call(t, http.MethodPut, "/v1/installation/oauth-apps/slack", input, nil, nil); status != http.StatusNoContent {
		t.Fatalf("saving the Slack app → %d", status)
	}
	return e
}

func selectTeamChat(t *testing.T, e *apptest.AppEnv, body map[string]any) {
	t.Helper()
	if status := e.Call(t, http.MethodPut, "/v1/messenger/service", body, nil, nil); status != http.StatusNoContent {
		t.Fatalf("selecting the team messaging service %v → %d", body, status)
	}
}

func workspaceDistribution(t *testing.T, e *apptest.AppEnv) string {
	t.Helper()
	var service connectorsapi.MessengerService
	if status := e.Call(t, http.MethodGet, "/v1/messenger/service", nil, nil, &service); status != http.StatusOK {
		t.Fatalf("reading the team messaging service → %d", status)
	}
	if service.HistoryProfile == nil {
		return "none"
	}
	return string(service.HistoryProfile.Distribution)
}

// Starting a Slack install asks for consent and changes nothing yet: the
// catch-up profile moves only when the bot is installed.
func TestStartingASlackInstallLeavesTheCatchUpProfileUntilConsent(t *testing.T) {
	t.Parallel()
	e := setupSlackInstall(t)
	selectTeamChat(t, e, map[string]any{"provider": "slack", "slack_distribution": "internal"})
	var started struct {
		AuthorizeURL string `json:"authorize_url"`
	}
	status := e.Call(t, http.MethodPost, "/v1/channel-providers/slack/connect", map[string]any{"distribution": "non_marketplace"}, nil, &started)
	if status != http.StatusOK || started.AuthorizeURL == "" {
		t.Fatalf("starting the install → %d %q, want 200 with the consent address", status, started.AuthorizeURL)
	}
	if got := workspaceDistribution(t, e); got != "internal" {
		t.Fatalf("the catch-up profile reads %q before anyone consented, want internal", got)
	}
}

// A workspace that never chose a team messaging service may start a Slack
// install: only a choice of another service, or leaving one, refuses it.
func TestASlackInstallStartsOnAWorkspaceThatNeverChoseAService(t *testing.T) {
	t.Parallel()
	e := setupSlackInstall(t)
	var started struct {
		AuthorizeURL string `json:"authorize_url"`
	}
	status := e.Call(t, http.MethodPost, "/v1/channel-providers/slack/connect", map[string]any{"distribution": "internal"}, nil, &started)
	if status != http.StatusOK || started.AuthorizeURL == "" {
		t.Fatalf("starting a Slack install with no service ever chosen → %d %q, want 200 with the consent address", status, started.AuthorizeURL)
	}
}

func TestASlackInstallIsRefusedUntilSlackIsTheSelectedService(t *testing.T) {
	t.Parallel()
	e := setupSlackInstall(t)
	selectTeamChat(t, e, map[string]any{"provider": "slack", "slack_distribution": "internal"})
	selectTeamChat(t, e, map[string]any{"provider": "teams"})
	var refusal struct {
		Detail string `json:"detail"`
	}
	status := e.Call(t, http.MethodPost, "/v1/channel-providers/slack/connect", map[string]any{"distribution": "internal"}, nil, &refusal)
	if status != http.StatusConflict || !strings.Contains(refusal.Detail, "select this team messaging service") {
		t.Fatalf("starting a Slack install with Teams selected → %d %q, want 409 naming the selection", status, refusal.Detail)
	}
	if status := e.Call(t, http.MethodDelete, "/v1/messenger/service/teams", nil, nil, nil); status >= 300 {
		t.Fatalf("leaving the team messaging service → %d", status)
	}
	status = e.Call(t, http.MethodPost, "/v1/channel-providers/slack/connect", map[string]any{"distribution": "internal"}, nil, &refusal)
	if status != http.StatusConflict || !strings.Contains(refusal.Detail, "select this team messaging service") {
		t.Fatalf("starting a Slack install with no service selected → %d %q, want 409 naming the selection", status, refusal.Detail)
	}
}
