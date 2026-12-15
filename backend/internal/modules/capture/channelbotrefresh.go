// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"bytes"
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// BotCredentialRefresh rotates sealed bot credentials while the registry holds their binding.
type BotCredentialRefresh func(context.Context, []byte) ([]byte, error)

// botRefreshLifecycle names a bot credential refresh in the credential queue and its log lines.
const botRefreshLifecycle = "bot credential refresh"

// LiveBotUsing serializes credential rotation with installation revocation.
func (r *Registry) LiveBotUsing(ctx context.Context, provider string, refresh BotCredentialRefresh) (LiveBot, error) {
	if refresh == nil {
		return LiveBot{}, apperrors.ErrInvalidArgument
	}
	if err := auth.RequireSystem(ctx); err != nil {
		return LiveBot{}, err
	}
	bot, binding, err := r.readLiveBot(ctx, provider)
	if err != nil {
		return LiveBot{}, err
	}
	if r.vault == nil {
		return LiveBot{}, ErrNoConnection
	}
	ws, err := r.db.Workspace(ctx)
	if err != nil {
		return LiveBot{}, err
	}
	var created, retired keyvault.Ref
	// issued says the provider handed out a new credential, which it may
	// have spent the old one for.
	var issued bool
	err = r.db.Tx(ctx, func(tx pgx.Tx) error {
		current, err := scanChannelConnection(tx.QueryRow(ctx, `SELECT `+channelConnectionColumns+` FROM channel_connection WHERE id=@id AND version=@version AND status='connected' AND archived_at IS NULL FOR UPDATE`, pgx.StrictNamedArgs{"id": binding.id, "version": binding.version}))
		if err != nil {
			return err
		}
		var ref string
		if err := tx.QueryRow(ctx, `SELECT credential_ref FROM channel_connection WHERE id=@id`, pgx.StrictNamedArgs{"id": binding.id}).Scan(&ref); err != nil {
			return err
		}
		raw, err := r.vault.GetOn(ctx, tx, ws, keyvault.Ref(ref))
		if err != nil {
			return err
		}
		updated, err := refresh(ctx, raw)
		if err != nil {
			return err
		}
		if len(updated) == 0 {
			return apperrors.ErrInvalidArgument
		}
		bot.Token = string(updated)
		if bytes.Equal(raw, updated) {
			return nil
		}
		issued = true
		created, err = r.vault.Put(ctx, ws, updated)
		if err != nil {
			return err
		}
		after, err := scanChannelConnection(tx.QueryRow(ctx, `UPDATE channel_connection SET credential_ref=@ref WHERE id=@id RETURNING `+channelConnectionColumns, pgx.StrictNamedArgs{"id": binding.id, secretRefKey: string(created)}))
		if err != nil {
			return err
		}
		retired = keyvault.Ref(ref)
		if err := keyvault.Retire(ctx, tx, retired, botRefreshLifecycle); err != nil {
			return err
		}
		return auditLifecycle(ctx, tx, "update", channelConnectionObject, binding.id, channelAuditImage(current), channelAuditImage(after))
	})
	rotation := keyvault.Rotation{Created: created, Retired: retired, Lifecycle: botRefreshLifecycle}
	outcome, err := keyvault.Settle(ctx, r.vault, slog.Default(), ws.UUID, rotation, err, r.db.Tx, func(ctx context.Context) (keyvault.Ref, error) {
		return r.botCredentialRef(ctx, binding.id)
	})
	if err != nil {
		if issued && outcome == keyvault.RotationDropped {
			slog.Default().ErrorContext(ctx, "capture: the provider issued a new bot credential that could not be stored; if it spent the old one, connect the bot again",
				"provider", provider, "connection", binding.id.String(), "err", err)
		}
		return LiveBot{}, err
	}
	return bot, nil
}

// botCredentialRef reads which sealed credential the bot's row names now.
func (r *Registry) botCredentialRef(ctx context.Context, id ids.UUID) (keyvault.Ref, error) {
	var ref string
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT credential_ref FROM channel_connection WHERE id=@id FOR SHARE`, pgx.StrictNamedArgs{"id": id}).Scan(&ref)
	})
	return keyvault.Ref(ref), err
}
