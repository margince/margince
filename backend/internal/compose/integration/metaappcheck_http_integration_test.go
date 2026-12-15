// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// Check Meta app over HTTP, with Meta faked by whatsapptest. The stored app id
// and secret are read back from Meta before any business logs in through them.

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp/whatsapptest"
	"github.com/margince/margince/backend/internal/platform/keyvault"
)

const (
	metaCheckAppID  = "4444333322221111"
	metaCheckSecret = "meta-check-app-secret"
	metaCheckPath   = "/v1/installation/oauth-apps/meta/check"
)

// setupMetaAppCheck boots the api with a vault and a fake Meta that knows one
// app, its name and both webhook fields.
func setupMetaAppCheck(t *testing.T) (*apptest.AppEnv, *whatsapptest.Graph) {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("generating a test root key: %v", err)
	}
	vault, err := keyvault.New(keyvault.Config{RootKey: key, Pool: apptest.EarlyPool(t)})
	if err != nil {
		t.Fatalf("building the local vault: %v", err)
	}
	graph, client := whatsapptest.New(t)
	graph.Apps[metaCheckAppID] = metaCheckSecret
	graph.AppNames[metaCheckAppID] = "Front desk messaging"
	graph.AppFields[metaCheckAppID] = []string{"messages", "smb_message_echoes"}
	e := apptest.SetupAppWithOptions(t, compose.WithKeyvault(vault), compose.WithChatProviderAPIsForTest(client, nil))
	e.BootstrapWorkspace(t)
	return e, graph
}

func storeMetaApp(t *testing.T, e *apptest.AppEnv, secret string) {
	t.Helper()
	configID := "1234567890"
	body := crmcontracts.ConnectorAppInput{ClientId: metaCheckAppID, ClientSecret: &secret, ConfigId: &configID}
	if status := e.Call(t, "PUT", "/v1/installation/oauth-apps/meta", body, nil, nil); status != http.StatusNoContent {
		t.Fatalf("PUT the Meta app → %d, want 204", status)
	}
}

// checkMetaApp runs the check and answers it with its raw body.
func checkMetaApp(t *testing.T, e *apptest.AppEnv) (crmcontracts.MetaAppCheckResult, string) {
	t.Helper()
	var raw json.RawMessage
	if status := e.Call(t, "POST", metaCheckPath, nil, nil, &raw); status != http.StatusOK {
		t.Fatalf("POST the check → %d, want 200", status)
	}
	var result crmcontracts.MetaAppCheckResult
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("decoding the check: %v", err)
	}
	return result, string(raw)
}

type metaCheckLines map[crmcontracts.MetaAppCheckLineCheck]crmcontracts.MetaAppCheckLineResult

func linesOf(t *testing.T, result crmcontracts.MetaAppCheckResult) metaCheckLines {
	t.Helper()
	order := make([]crmcontracts.MetaAppCheckLineCheck, 0, len(result.Lines))
	lines := metaCheckLines{}
	for _, line := range result.Lines {
		order = append(order, line.Check)
		lines[line.Check] = line.Result
	}
	want := []crmcontracts.MetaAppCheckLineCheck{
		crmcontracts.MetaAppCheckLineCheckAppSecret, crmcontracts.MetaAppCheckLineCheckWebhookMessages,
		crmcontracts.MetaAppCheckLineCheckWebhookSmbMessageEchoes, crmcontracts.MetaAppCheckLineCheckSignupConfiguration,
	}
	if !slices.Equal(order, want) {
		t.Fatalf("the check answers the lines %v, want %v in that order", order, want)
	}
	return lines
}

func TestCheckMetaAppNamesTheAppWhenItsIDAndSecretBelongTogether(t *testing.T) {
	t.Parallel()
	e, _ := setupMetaAppCheck(t)
	storeMetaApp(t, e, metaCheckSecret)

	result, raw := checkMetaApp(t, e)
	lines := linesOf(t, result)
	if result.AppName == nil || *result.AppName != "Front desk messaging" {
		t.Errorf("app name = %v, want the name Meta holds for the app", result.AppName)
	}
	want := metaCheckLines{
		crmcontracts.MetaAppCheckLineCheckAppSecret:               crmcontracts.MetaAppCheckLineResultPassed,
		crmcontracts.MetaAppCheckLineCheckWebhookMessages:         crmcontracts.MetaAppCheckLineResultPassed,
		crmcontracts.MetaAppCheckLineCheckWebhookSmbMessageEchoes: crmcontracts.MetaAppCheckLineResultPassed,
		crmcontracts.MetaAppCheckLineCheckSignupConfiguration:     crmcontracts.MetaAppCheckLineResultAtFirstSignup,
	}
	for check, result := range want {
		if lines[check] != result {
			t.Errorf("%s = %s, want %s", check, lines[check], result)
		}
	}
	if strings.Contains(raw, metaCheckSecret) {
		t.Errorf("the check's answer carries the app secret: %s", raw)
	}
}

func TestCheckMetaAppSaysTheSecretDoesNotBelongToTheAppID(t *testing.T) {
	t.Parallel()
	e, _ := setupMetaAppCheck(t)
	storeMetaApp(t, e, "a-secret-of-another-app")

	result, _ := checkMetaApp(t, e)
	lines := linesOf(t, result)
	if lines[crmcontracts.MetaAppCheckLineCheckAppSecret] != crmcontracts.MetaAppCheckLineResultFailed {
		t.Errorf("app_secret = %s, want failed for a secret Meta refuses with this app id", lines[crmcontracts.MetaAppCheckLineCheckAppSecret])
	}
	for _, check := range []crmcontracts.MetaAppCheckLineCheck{
		crmcontracts.MetaAppCheckLineCheckWebhookMessages, crmcontracts.MetaAppCheckLineCheckWebhookSmbMessageEchoes,
	} {
		if lines[check] != crmcontracts.MetaAppCheckLineResultNotRun {
			t.Errorf("%s = %s, want not_run: without an app token nothing reads the subscription", check, lines[check])
		}
	}
	if result.AppName != nil {
		t.Errorf("app name = %q, want none when the pair failed", *result.AppName)
	}
}

func TestCheckMetaAppJudgesEachWebhookFieldOnItsOwn(t *testing.T) {
	t.Parallel()
	e, graph := setupMetaAppCheck(t)
	storeMetaApp(t, e, metaCheckSecret)
	for _, tc := range []struct {
		name             string
		fields           []string
		messages, echoes crmcontracts.MetaAppCheckLineResult
	}{
		{"no messages field", []string{"smb_message_echoes"}, crmcontracts.MetaAppCheckLineResultFailed, crmcontracts.MetaAppCheckLineResultPassed},
		{"no echoes field", []string{"messages"}, crmcontracts.MetaAppCheckLineResultPassed, crmcontracts.MetaAppCheckLineResultWarning},
		{"no subscription", nil, crmcontracts.MetaAppCheckLineResultFailed, crmcontracts.MetaAppCheckLineResultWarning},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.fields == nil {
				delete(graph.AppFields, metaCheckAppID)
			} else {
				graph.AppFields[metaCheckAppID] = tc.fields
			}
			result, _ := checkMetaApp(t, e)
			lines := linesOf(t, result)
			if lines[crmcontracts.MetaAppCheckLineCheckAppSecret] != crmcontracts.MetaAppCheckLineResultPassed {
				t.Errorf("app_secret = %s, want passed", lines[crmcontracts.MetaAppCheckLineCheckAppSecret])
			}
			if got := lines[crmcontracts.MetaAppCheckLineCheckWebhookMessages]; got != tc.messages {
				t.Errorf("webhook_messages = %s, want %s", got, tc.messages)
			}
			if got := lines[crmcontracts.MetaAppCheckLineCheckWebhookSmbMessageEchoes]; got != tc.echoes {
				t.Errorf("webhook_smb_message_echoes = %s, want %s", got, tc.echoes)
			}
		})
	}
}

func TestCheckMetaAppWithMetaDownKeepsTheSaveAndRunsNothing(t *testing.T) {
	t.Parallel()
	e, graph := setupMetaAppCheck(t)
	graph.Unavailable = true
	storeMetaApp(t, e, metaCheckSecret)

	var app crmcontracts.ConnectorApp
	if status := e.Call(t, "GET", "/v1/installation/oauth-apps/meta", nil, nil, &app); status != http.StatusOK || !app.Configured {
		t.Fatalf("the Meta app reads %+v (status %d) after a save while Meta was down, want it stored", app, status)
	}
	result, _ := checkMetaApp(t, e)
	for check, got := range linesOf(t, result) {
		want := crmcontracts.MetaAppCheckLineResultNotRun
		if check == crmcontracts.MetaAppCheckLineCheckSignupConfiguration {
			want = crmcontracts.MetaAppCheckLineResultAtFirstSignup
		}
		if got != want {
			t.Errorf("%s = %s with Meta down, want %s", check, got, want)
		}
	}
}

func TestCheckMetaAppNeedsAStoredAppAndAnAdmin(t *testing.T) {
	t.Parallel()
	e, _ := setupMetaAppCheck(t)
	if status := e.Call(t, "POST", metaCheckPath, nil, nil, nil); status != http.StatusConflict {
		t.Errorf("checking with no Meta app stored → %d, want 409", status)
	}
	storeMetaApp(t, e, metaCheckSecret)
	e.SetWorkspaceSeat(t, "read")
	if status := e.Call(t, "POST", metaCheckPath, nil, nil, nil); status != http.StatusForbidden {
		t.Errorf("checking on a read seat → %d, want 403", status)
	}
}
