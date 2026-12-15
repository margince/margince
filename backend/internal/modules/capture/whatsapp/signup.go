// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsapp

// The Graph calls of Embedded Signup. The admin logs in to Meta through a
// full-page redirect. Margince trades the code it gets back for the business's
// token and reads which accounts the token may manage. Then it subscribes the
// shared app with this installation's webhook address and registers the number.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"time"
)

// DialogBase is the origin of Meta's login dialog. The dialog is a page the
// admin's browser opens, so tests read the URL and never call it.
const DialogBase = "https://www.facebook.com"

// SignupApp is the one Meta app every customer authorizes through Embedded
// Signup: its id, its secret, and the id of its Embedded Signup configuration.
type SignupApp struct {
	ID, Secret, ConfigID string
}

// The featureType values of Embedded Signup's extras. Coexistence onboards a
// number that stays in use in the WhatsApp Business app.
const (
	featureCoexistence = "whatsapp_business_app_onboarding"
	scopeManagement    = "whatsapp_business_management"
)

// DialogURL is the login dialog that runs Embedded Signup and returns to
// redirectURI with a code and state.
func DialogURL(app SignupApp, redirectURI, state string, coexistence bool) string {
	setup := map[string]any{"setup": map[string]any{}, "sessionInfoVersion": "3"}
	if coexistence {
		setup["featureType"] = featureCoexistence
	}
	extras, err := json.Marshal(setup)
	if err != nil {
		extras = []byte("{}")
	}
	query := url.Values{
		graphClientID: {app.ID}, "config_id": {app.ConfigID}, "redirect_uri": {redirectURI}, "state": {state},
		"response_type": {"code"}, "override_default_response_type": {"true"}, "extras": {string(extras)},
	}
	return DialogBase + "/" + GraphVersion + "/dialog/oauth?" + query.Encode()
}

// ExchangeCode trades the dialog's one-time code for the business's token. The
// redirectURI must be the one the dialog was opened with.
func (c *Client) ExchangeCode(ctx context.Context, app SignupApp, code, redirectURI string) (string, error) {
	query := url.Values{graphClientID: {app.ID}, "client_secret": {app.Secret}, "code": {code}, "redirect_uri": {redirectURI}}
	raw, err := c.get(ctx, c.graphURL("oauth", "access_token")+"?"+query.Encode(), "")
	if err != nil {
		return "", err
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.AccessToken == "" {
		return "", fmt.Errorf("whatsapp: the code exchange returned no token: %w", ErrUnreachable)
	}
	return out.AccessToken, nil
}

// TokenGrant is what debug_token says of a business's token: the WhatsApp
// Business Accounts it may manage, and when Meta stops honouring it.
type TokenGrant struct {
	Accounts []string
	// ExpiresAt is nil for a token that never expires.
	ExpiresAt *time.Time
}

// GrantedAccounts reads which WhatsApp Business Accounts the token may manage.
// It refuses a token issued for another app, or one Meta no longer holds valid.
func (c *Client) GrantedAccounts(ctx context.Context, app SignupApp, token string) (TokenGrant, error) {
	query := url.Values{"input_token": {token}}
	raw, err := c.get(ctx, c.graphURL("debug_token")+"?"+query.Encode(), app.ID+"|"+app.Secret)
	if err != nil {
		return TokenGrant{}, err
	}
	var out struct {
		Data struct {
			AppID   string `json:"app_id"`
			IsValid bool   `json:"is_valid"`
			// Unix seconds; 0 means never.
			ExpiresAt           int64 `json:"expires_at"`
			DataAccessExpiresAt int64 `json:"data_access_expires_at"`
			Scopes              []struct {
				Scope   string   `json:"scope"`
				Targets []string `json:"target_ids"`
			} `json:"granular_scopes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return TokenGrant{}, fmt.Errorf("whatsapp: the token's grant is unreadable: %w", ErrUnreachable)
	}
	if !out.Data.IsValid || out.Data.AppID != app.ID {
		return TokenGrant{}, fmt.Errorf("whatsapp: the token is not a valid grant of this app: %w", ErrAuth)
	}
	var accounts []string
	for _, granted := range out.Data.Scopes {
		if granted.Scope == scopeManagement {
			accounts = append(accounts, granted.Targets...)
		}
	}
	slices.Sort(accounts)
	return TokenGrant{
		Accounts: slices.Compact(accounts), ExpiresAt: tokenEnd(out.Data.ExpiresAt, out.Data.DataAccessExpiresAt),
	}, nil
}

// tokenEnd is when the token stops working, nil for never: the earlier of its
// own end and its data access end. A token that never ends keeps no end, since
// nothing shows Meta refusing its calls once data access alone ends.
func tokenEnd(expiresAt, dataAccessExpiresAt int64) *time.Time {
	if expiresAt <= 0 {
		return nil
	}
	end := expiresAt
	if dataAccessExpiresAt > 0 && dataAccessExpiresAt < end {
		end = dataAccessExpiresAt
	}
	at := time.Unix(end, 0).UTC()
	return &at
}

// RegisterNumber registers the number for the Cloud API and sets pin as its
// two-step verification PIN.
func (c *Client) RegisterNumber(ctx context.Context, caller Caller, phoneNumberID, pin string) error {
	body, err := json.Marshal(map[string]string{"messaging_product": "whatsapp", "pin": pin})
	if err != nil {
		return fmt.Errorf("whatsapp: encoding the registration: %w", err)
	}
	return c.post(ctx, caller, c.graphURL(phoneNumberID, "register"), body)
}

// Webhook is where an account's events go instead of the app's own callback
// address, and the verify token Meta checks that address with.
type Webhook struct {
	CallbackURL, VerifyToken string
}

// SubscribeAppTo subscribes the token's app to the account's webhooks with
// their delivery overridden to hook. Meta calls hook's address with the verify
// token before it answers, so that address must already accept the token.
func (c *Client) SubscribeAppTo(ctx context.Context, caller Caller, wabaID string, hook Webhook) error {
	body, err := json.Marshal(map[string]string{"override_callback_uri": hook.CallbackURL, "verify_token": hook.VerifyToken})
	if err != nil {
		return fmt.Errorf("whatsapp: encoding the subscription: %w", err)
	}
	return c.post(ctx, caller, c.graphURL(wabaID, "subscribed_apps"), body)
}
