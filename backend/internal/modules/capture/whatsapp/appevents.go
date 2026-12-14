// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsapp

// An app's own webhook subscription to account events, read with the app's
// token. It holds the callback address and the fields for every account the
// app is subscribed to.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

// AppCallback returns the app's own callback address for account events, or ""
// when the app sets none. It reads with the app's token, its id and secret.
func (c *Client) AppCallback(ctx context.Context, app SignupApp) (string, error) {
	events, err := c.appAccountEvents(ctx, app)
	return events.CallbackURL, err
}

// AppSendsEchoes reports whether the app's webhook takes the field that
// carries replies typed in the WhatsApp Business app. Meta sets the fields per
// app, so every account the app is subscribed to gets the same ones.
func (c *Client) AppSendsEchoes(ctx context.Context, app SignupApp) (bool, error) {
	events, err := c.appAccountEvents(ctx, app)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(events.Fields, func(f appField) bool { return f.Name == fieldEchoes }), nil
}

// appEvents is the app's own webhook subscription to account events: its
// callback address and the fields it takes.
type appEvents struct {
	Object      string     `json:"object"`
	CallbackURL string     `json:"callback_url"`
	Fields      []appField `json:"fields"`
}

type appField struct {
	Name string `json:"name"`
}

// appAccountEvents reads the app's subscription to account events, or the zero
// value when the app has none. It reads with the app's token, its id and secret.
func (c *Client) appAccountEvents(ctx context.Context, app SignupApp) (appEvents, error) {
	raw, err := c.get(ctx, c.graphURL(app.ID, "subscriptions"), app.ID+"|"+app.Secret)
	if err != nil {
		return appEvents{}, err
	}
	var list struct {
		Data []appEvents `json:"data"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return appEvents{}, fmt.Errorf("whatsapp: the app's subscriptions are unreadable: %w", ErrUnreachable)
	}
	for _, entry := range list.Data {
		if entry.Object == objectWABA {
			return entry, nil
		}
	}
	return appEvents{}, nil
}
