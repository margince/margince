// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// connectSetupBot connects a bot in Business Mode and returns the connection.
func (f *channelFixture) connectSetupBot(t *testing.T) (capture.ChannelConnection, string) {
	t.Helper()
	token, _ := f.api.withNewBot("setup_bot")
	f.api.mu.Lock()
	bot := f.api.bots[token]
	bot.CanConnectToBusiness = true
	f.api.bots[token] = bot
	f.api.mu.Unlock()
	conn, err := f.store.Connect(f.ctx, capture.ConnectRequest{Provider: capture.ProviderTelegram, BotToken: token})
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	return conn, token
}

// checkOverHTTP runs the real handler and decodes its answer.
func (f *channelFixture) checkOverHTTP(t *testing.T, id ids.UUID) (int, crmcontracts.TelegramBotSetup) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/channel-connections/"+id.String()+"/setup", nil).WithContext(f.ctx)
	f.handlers.CheckTelegramBotSetup(rec, req, crmcontracts.Id(id))
	var body crmcontracts.TelegramBotSetup
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decoding %s: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, body
}

func TestTelegramSetupCheckReportsWhatTelegramSaysAndChangesNothing(t *testing.T) {
	f := newChannelFixture(t, nil)
	conn, _ := f.connectSetupBot(t)
	f.setPollOffset(t, conn.ID, 4200)
	f.api.mu.Lock()
	f.api.webhookRegistered = true
	f.api.pendingUpdates = 37
	f.api.mu.Unlock()
	clearedBefore := len(f.api.clearedWebhooks())

	code, got := f.checkOverHTTP(t, conn.ID)
	if code != http.StatusOK {
		t.Fatalf("status %d, want 200", code)
	}
	if !got.TokenAccepted || got.BotUsername == nil || *got.BotUsername != "setup_bot" {
		t.Errorf("token %v / username %v, want accepted setup_bot", got.TokenAccepted, got.BotUsername)
	}
	if got.BusinessMode == nil || !*got.BusinessMode {
		t.Errorf("businessMode %v, want true", got.BusinessMode)
	}
	if got.WebhookRegistered == nil || !*got.WebhookRegistered || got.PendingUpdates == nil || *got.PendingUpdates != 37 {
		t.Errorf("webhook %v / pending %v, want a registered webhook and 37 waiting", got.WebhookRegistered, got.PendingUpdates)
	}
	// A check that cleared the webhook or moved the cursor would race the poller.
	if cleared := len(f.api.clearedWebhooks()); cleared != clearedBefore {
		t.Errorf("the check cleared a webhook (%d calls, was %d)", cleared, clearedBefore)
	}
	if offset := f.pollOffsetOf(t, conn.ID); offset != 4200 {
		t.Errorf("poll_offset %d after a check, want 4200", offset)
	}
}

func TestTelegramSetupCheckReportsARefusedTokenAsAFinding(t *testing.T) {
	f := newChannelFixture(t, nil)
	conn, token := f.connectSetupBot(t)
	f.api.mu.Lock()
	delete(f.api.bots, token)
	f.api.mu.Unlock()

	code, got := f.checkOverHTTP(t, conn.ID)
	if code != http.StatusOK {
		t.Fatalf("status %d, want 200: a refused token is what the check found", code)
	}
	if got.TokenAccepted || got.BotUsername != nil || got.BusinessMode != nil || got.WebhookRegistered != nil || got.PendingUpdates != nil {
		t.Errorf("got %+v, want only tokenAccepted=false", got)
	}
}

func TestTelegramSetupCheckAnswers502WhenTelegramCannotBeReached(t *testing.T) {
	f := newChannelFixture(t, nil)
	conn, _ := f.connectSetupBot(t)
	f.api.mu.Lock()
	f.api.webhookInfoErr = telegram.ErrUnreachable
	f.api.mu.Unlock()

	if code, _ := f.checkOverHTTP(t, conn.ID); code != http.StatusBadGateway {
		t.Errorf("status %d, want 502", code)
	}
}

func TestTelegramSetupCheckRefusesWhatItCannotCheck(t *testing.T) {
	f := newChannelFixture(t, nil)
	conn, _ := f.connectSetupBot(t)

	if _, err := f.store.CheckTelegramBotSetup(f.ctx, ids.NewV7()); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("unknown id: %v, want ErrNotFound", err)
	}
	member := memberContext(f.ctx, f.ws, f.user)
	if _, err := f.store.CheckTelegramBotSetup(member, conn.ID); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a member: %v, want ErrPermissionDenied", err)
	}

	f.withoutVault(t)
	if code, _ := f.checkOverHTTP(t, conn.ID); code != http.StatusServiceUnavailable {
		t.Errorf("no vault: status %d, want 503", code)
	}
}

func TestTelegramSetupCheckIsOnlyForATelegramBot(t *testing.T) {
	f := newChannelFixture(t, nil)
	f.withPushProvider()
	f.handlers = capture.NewChannelHandlers(f.store)
	conn := f.connectPush(t, pushSecret)

	if _, err := f.store.CheckTelegramBotSetup(f.ctx, conn.ID); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Errorf("a Dispact connection: %v, want ErrInvalidArgument", err)
	}
	if code, _ := f.checkOverHTTP(t, conn.ID); code != http.StatusBadRequest {
		t.Errorf("a Dispact connection: status %d, want 400", code)
	}
}
