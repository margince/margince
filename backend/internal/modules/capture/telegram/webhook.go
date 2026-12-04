// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package telegram

// The two webhook calls, together because they answer one question between
// them: whether this bot has a registration, and clearing it if it does.
//
// They are a pair rather than two utilities. deleteWebhook is idempotent and
// answers ok whether or not anything was there, so it cannot report what it
// repaired — and Telegram refuses getUpdates for two different reasons, a
// registered webhook or another consumer holding the same bot, with the SAME
// error. A caller that clears and then polls successfully has learned nothing
// about which it met unless it asked first.

import "context"

// DeleteWebhook clears any webhook registered against the bot.
//
// drop_pending_updates is deliberately NOT sent: its default is false, and those
// pending updates are the customer's messages — the first poll after a connect is
// meant to collect them.
func (a *httpAPI) DeleteWebhook(ctx context.Context, token string) error {
	return a.call(ctx, token, "deleteWebhook", nil, nil)
}

// WebhookInfo is what getWebhookInfo says about a bot.
type WebhookInfo struct {
	// Registered is a webhook URL being set. Telegram answers an EMPTY url for a
	// bot with none rather than refusing, so false is a definite "none".
	Registered bool
	// PendingUpdates counts updates Telegram holds unconfirmed. It grows while
	// updates arrive faster than a reader takes them, or when nobody reads them.
	PendingUpdates int
}

// WebhookInfo asks getWebhookInfo about this bot's webhook and backlog.
func (a *httpAPI) WebhookInfo(ctx context.Context, token string) (WebhookInfo, error) {
	var out struct {
		URL            string `json:"url"`
		PendingUpdates int    `json:"pending_update_count"`
	}
	if err := a.call(ctx, token, "getWebhookInfo", nil, &out); err != nil {
		return WebhookInfo{}, err
	}
	return WebhookInfo{Registered: out.URL != "", PendingUpdates: out.PendingUpdates}, nil
}
