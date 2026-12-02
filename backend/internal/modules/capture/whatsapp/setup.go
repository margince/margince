// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsapp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// PhoneNumber is one number of a WhatsApp Business Account, as Meta lists it.
type PhoneNumber struct {
	ID                     string `json:"id"`
	DisplayPhoneNumber     string `json:"display_phone_number"`
	VerifiedName           string `json:"verified_name"`
	CodeVerificationStatus string `json:"code_verification_status"`
	PlatformType           string `json:"platform_type"`
	Status                 string `json:"status"`
}

const (
	phoneNumberFields = "id,display_phone_number,verified_name,code_verification_status,platform_type,status"
	phoneNumberPage   = "100"
	// maxNumberPages bounds the paging; an account with more numbers is refused
	// rather than listed in part, because a short list hides the number sought.
	maxNumberPages = 20
)

func (c *Client) graphURL(path ...string) string {
	escaped := make([]string, 0, len(path))
	for _, p := range path {
		escaped = append(escaped, url.PathEscape(p))
	}
	return c.base + "/" + c.version + "/" + strings.Join(escaped, "/")
}

// PhoneNumbers lists every number of the account the token can read, page by
// page through Meta's cursor.
func (c *Client) PhoneNumbers(ctx context.Context, token, wabaID string) ([]PhoneNumber, error) {
	var out []PhoneNumber
	query := url.Values{"fields": {phoneNumberFields}, "limit": {phoneNumberPage}}
	for range maxNumberPages {
		raw, err := c.do(ctx, http.MethodGet, c.graphURL(wabaID, "phone_numbers")+"?"+query.Encode(), token, nil, maxResponseBytes)
		if err != nil {
			return nil, err
		}
		var page struct {
			Data   []PhoneNumber `json:"data"`
			Paging struct {
				Cursors struct {
					After string `json:"after"`
				} `json:"cursors"`
				Next string `json:"next"`
			} `json:"paging"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return nil, fmt.Errorf("whatsapp: the number list is unreadable: %w", ErrUnreachable)
		}
		out = append(out, page.Data...)
		if page.Paging.Next == "" || page.Paging.Cursors.After == "" {
			return out, nil
		}
		query.Set("after", page.Paging.Cursors.After)
	}
	return nil, fmt.Errorf("whatsapp: the account lists more than %d pages of numbers: %w", maxNumberPages, ErrRejected)
}

// TokenApp returns the id of the Meta app the token was issued for. The
// account's subscription is checked for this app.
func (c *Client) TokenApp(ctx context.Context, token string) (string, error) {
	raw, err := c.do(ctx, http.MethodGet, c.graphURL("app")+"?fields=id", token, nil, maxResponseBytes)
	if err != nil {
		return "", err
	}
	var app struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &app); err != nil || app.ID == "" {
		return "", fmt.Errorf("whatsapp: the token's app is unreadable: %w", ErrUnreachable)
	}
	return app.ID, nil
}

// SubscribedApps returns the ids of the apps subscribed to the account's webhooks.
func (c *Client) SubscribedApps(ctx context.Context, token, wabaID string) ([]string, error) {
	raw, err := c.do(ctx, http.MethodGet, c.graphURL(wabaID, "subscribed_apps"), token, nil, maxResponseBytes)
	if err != nil {
		return nil, err
	}
	var list struct {
		Data []struct {
			App struct {
				ID string `json:"id"`
			} `json:"whatsapp_business_api_data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("whatsapp: the subscribed apps are unreadable: %w", ErrUnreachable)
	}
	ids := make([]string, 0, len(list.Data))
	for _, entry := range list.Data {
		ids = append(ids, entry.App.ID)
	}
	return ids, nil
}

// SubscribeApp subscribes the token's app to the account's webhooks. Meta
// treats a repeated subscription as a success, so a retry is safe.
func (c *Client) SubscribeApp(ctx context.Context, token, wabaID string) error {
	raw, err := c.do(ctx, http.MethodPost, c.graphURL(wabaID, "subscribed_apps"), token, nil, maxResponseBytes)
	if err != nil {
		return err
	}
	var result struct {
		Success bool `json:"success"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || !result.Success {
		return fmt.Errorf("whatsapp: the subscription answer did not confirm success: %w", ErrUnreachable)
	}
	return nil
}
