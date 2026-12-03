// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ChatCredentials reads the access token a connected chat account was sealed
// with. The ingest worker downloads media and reads profiles with it.
type ChatCredentials struct {
	Pool  *pgxpool.Pool
	Vault keyvault.Vault
}

// WhatsAppAccessToken unseals the access token of one connected number. The
// context carries the workspace the job runs for.
func (r ChatCredentials) WhatsAppAccessToken(ctx context.Context, connection ids.UUID) (string, error) {
	sealed, err := r.sealed(ctx, whatsapp.Provider, connection)
	return string(sealed), err
}

// ZaloAccessToken unseals the access token of one connected Official Account.
func (r ChatCredentials) ZaloAccessToken(ctx context.Context, connection ids.UUID) (string, error) {
	sealed, err := r.sealed(ctx, zalo.Provider, connection)
	if err != nil {
		return "", err
	}
	return zaloAccessToken(sealed)
}

// sealed reads the value behind a connection's credential_ref.
func (r ChatCredentials) sealed(ctx context.Context, provider string, connection ids.UUID) ([]byte, error) {
	if r.Vault == nil {
		return nil, ErrChannelWiringIncomplete
	}
	// A failed lookup stays a plain error, so the job retries it.
	company, err := database.ProvenWorkspace(ctx, r.Pool)
	if err != nil {
		return nil, fmt.Errorf("capture: naming the workspace of the %s connection: %w", provider, err)
	}
	ws := company.UUID
	var sealed []byte
	err = database.WithTx(ctx, r.Pool, func(tx pgx.Tx) error {
		var ref string
		if err := tx.QueryRow(ctx, `SELECT credential_ref FROM channel_connection
			 WHERE `+chatAccountRow+` AND id = $2 AND archived_at IS NULL`, provider, connection).Scan(&ref); err != nil {
			return err
		}
		var err error
		sealed, err = r.Vault.GetOn(ctx, tx, ids.From[ids.WorkspaceKind](ws), keyvault.Ref(ref))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("capture: the %s connection is gone: %w", provider, err)
	}
	if err != nil {
		return nil, fmt.Errorf("capture: reading the %s access token: %w", provider, err)
	}
	return sealed, nil
}

// zaloAccessToken reads the access token out of the pair sealed behind a Zalo
// connection's credential_ref.
func zaloAccessToken(sealed []byte) (string, error) {
	var tokens zaloTokens
	if err := json.Unmarshal(sealed, &tokens); err != nil {
		return "", fmt.Errorf("capture: the Zalo access token cannot be read: %w", err)
	}
	return tokens.AccessToken, nil
}
