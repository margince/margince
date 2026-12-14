// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsapp

// The Graph calls that check the shared Meta app before any business has
// logged in through it. They read whether its id and secret belong together,
// and its name. Its webhook fields are read in appevents.go.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// AppToken trades the app's id and secret for an app access token, which
// Meta grants only when the two belong to one app.
func (c *Client) AppToken(ctx context.Context, app SignupApp) (string, error) {
	query := url.Values{graphClientID: {app.ID}, "client_secret": {app.Secret}, "grant_type": {"client_credentials"}}
	raw, err := c.get(ctx, c.graphURL("oauth", "access_token")+"?"+query.Encode(), "")
	if err != nil {
		return "", err
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.AccessToken == "" {
		return "", fmt.Errorf("whatsapp: the app token answer held no token: %w", ErrUnreachable)
	}
	return out.AccessToken, nil
}

// AppName reads the app's name as the App Dashboard shows it.
func (c *Client) AppName(ctx context.Context, appID, appToken string) (string, error) {
	raw, err := c.get(ctx, c.graphURL(appID)+"?"+url.Values{graphFields: {"name"}}.Encode(), appToken)
	if err != nil {
		return "", err
	}
	var out struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("whatsapp: the app's name is unreadable: %w", ErrUnreachable)
	}
	return out.Name, nil
}
