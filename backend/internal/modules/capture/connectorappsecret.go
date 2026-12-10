// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"encoding/json"
	"fmt"

	"github.com/margince/margince/backend/internal/shared/apperrors"
)

type appSecrets struct {
	Client  string `json:"client_secret"`
	Signing string `json:"signing_secret"`
}

func appSecretPayload(provider AppProvider, client, signing string) ([]byte, error) {
	if signing == "" {
		return []byte(client), nil
	}
	if provider != AppProviderSlack {
		return nil, fmt.Errorf("only a Slack app accepts a signing secret: %w", apperrors.ErrInvalidArgument)
	}
	if err := ValidateSlackSigningSecret(signing); err != nil {
		return nil, err
	}
	return json.Marshal(appSecrets{Client: client, Signing: signing}) // #nosec G117 -- Encoded only for encrypted application-secret storage.
}

// ValidateSlackSigningSecret applies the Slack app credential limits to installation and reconnect.
func ValidateSlackSigningSecret(secret string) error {
	if len(secret) < 32 || len(secret) > maxAppFieldBytes {
		return fmt.Errorf("enter the signing secret from the Slack app settings: %w", apperrors.ErrInvalidArgument)
	}
	return nil
}

func resolveAppSecret(app ConnectorApp, secret []byte) (ConnectorApp, error) {
	if !app.SigningSecretSet {
		app.ClientSecretRef = string(secret)
		return app, nil
	}
	var payload appSecrets
	if json.Unmarshal(secret, &payload) != nil || payload.Client == "" || payload.Signing == "" {
		return ConnectorApp{}, ErrNoVault
	}
	app.ClientSecretRef, app.SigningSecret = payload.Client, payload.Signing
	return app, nil
}
