// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// setupTelegram answers the two calls the setup check makes. The embedded
// interface is nil, so a call to any other method panics the test.
type setupTelegram struct {
	telegram.API
	getMeErr   error
	webhookErr error
}

func (f setupTelegram) GetMe(context.Context, string) (telegram.Bot, error) {
	if f.getMeErr != nil {
		return telegram.Bot{}, f.getMeErr
	}
	return telegram.Bot{Username: "setup_bot", CanConnectToBusiness: true}, nil
}

func (f setupTelegram) WebhookInfo(context.Context, string) (telegram.WebhookInfo, error) {
	if f.webhookErr != nil {
		return telegram.WebhookInfo{}, f.webhookErr
	}
	return telegram.WebhookInfo{PendingUpdates: 3}, nil
}

func setupAdmin() context.Context {
	return callerOf(principal.Principal{
		Type:     principal.PrincipalHuman,
		ID:       "human:setup-admin",
		UserID:   ids.NewV7(),
		SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"},
			Objects:  map[string]principal.ObjectGrant{"channel_connection": {Read: true, Update: true}},
			RowScope: principal.RowScopeAll,
		},
	})
}

// The store below has no database, so a refusal that came after a query would
// panic instead of answering.
func TestTheSetupCheckRefusesACallerBeforeItReadsAnything(t *testing.T) {
	callers := map[string]context.Context{
		"member": callerOf(principal.Principal{
			Type: principal.PrincipalHuman, ID: "human:rep", UserID: ids.NewV7(),
			Permissions: principal.Permissions{RoleKeys: []string{"rep"}, RowScope: principal.RowScopeOwn},
		}),
		"agent": callerOf(principal.Principal{
			Type: principal.PrincipalAgent, ID: "agent:helper", UserID: ids.NewV7(),
			Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{"channel_connection": {Read: true, Update: true}}},
		}),
	}
	for name, ctx := range callers {
		t.Run(name, func(t *testing.T) {
			if _, err := (&ChannelStore{}).CheckTelegramBotSetup(ctx, ids.NewV7()); !errors.Is(err, apperrors.ErrPermissionDenied) {
				t.Errorf("got %v, want ErrPermissionDenied", err)
			}
		})
	}
}

func TestTheSetupCheckAnswers503WithoutAVault(t *testing.T) {
	store := &ChannelStore{telegram: setupTelegram{}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/channel-connections/x/setup", nil).WithContext(setupAdmin())
	NewChannelHandlers(store).CheckTelegramBotSetup(rec, req, crmcontracts.Id(ids.NewV7()))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status %d, want 503", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control %q, want no-store", rec.Header().Get("Cache-Control"))
	}
}

func TestTheSetupCheckAnswers503OnARoleWithNoChannelStore(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/channel-connections/x/setup", nil).WithContext(setupAdmin())
	NewChannelHandlers(nil).CheckTelegramBotSetup(rec, req, crmcontracts.Id(ids.NewV7()))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status %d, want 503", rec.Code)
	}
}

func TestASetupCheckReportsEachRefusalOfTheTokenAsAFinding(t *testing.T) {
	refusals := map[string]setupTelegram{
		"refused by getMe": {getMeErr: telegram.ErrTokenRejected},
		// Revoked between the two calls: still a refused token, not a 400.
		"refused by getWebhookInfo": {webhookErr: telegram.ErrTokenRejected},
	}
	for name, api := range refusals {
		t.Run(name, func(t *testing.T) {
			got, err := askTelegramAboutBot(context.Background(), api, "123:abc")
			if err != nil || got != (TelegramBotSetup{}) {
				t.Errorf("got %+v, %v; want only a refused token", got, err)
			}
		})
	}
}

func TestASetupCheckReturnsAnUnreachableTelegramAsAnError(t *testing.T) {
	for name, api := range map[string]setupTelegram{
		"getMe":          {getMeErr: telegram.ErrUnreachable},
		"getWebhookInfo": {webhookErr: telegram.ErrUnreachable},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := askTelegramAboutBot(context.Background(), api, "123:abc"); !errors.Is(err, telegram.ErrUnreachable) {
				t.Errorf("got %v, want ErrUnreachable", err)
			}
		})
	}
}

func TestASetupCheckReportsWhatTelegramSaid(t *testing.T) {
	got, err := askTelegramAboutBot(context.Background(), setupTelegram{}, "123:abc")
	want := TelegramBotSetup{TokenAccepted: true, BotUsername: "setup_bot", BusinessMode: true, Webhook: telegram.WebhookInfo{PendingUpdates: 3}}
	if err != nil || got != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
}
