// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package channelcredentialreap runs the pass that finishes the vault deletes a
// lifecycle change could not. It destroys the sealed credentials an archived
// chat connection still names, which capture decides. It then sweeps the
// vault's queue of credentials no row names.
package channelcredentialreap

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// actorID names the pass in whatever it touches.
const actorID = "system:channel_credential_reap"

// batch bounds each half of one pass. An archived row takes at most two vault
// deletes of keyvault.CleanupTimeout each and a queued ref one, and the job's
// declared timeout covers all three.
const batch = 50

// Pass is the pass's dependencies.
type Pass struct {
	Pool  *pgxpool.Pool
	Vault keyvault.Vault
	Log   *slog.Logger
}

// Workspace runs the pass for the installation's company. No member decides
// it, so it runs as the system.
func (p Pass) Workspace(ctx context.Context, _ ids.UUID) error {
	ctx = principal.SystemActing(ctx, actorID)
	// The reap reads no provider, so the store needs no provider client.
	store := capture.NewChannelStore(database.ForInstallation(p.Pool), p.Vault, nil, p.Log)
	reaped, reapErr := store.ReapArchivedCredentials(ctx, batch)
	if reaped > 0 {
		p.Log.InfoContext(ctx, "channel credential reap: destroyed the credentials of archived connections", "rows", reaped)
	}
	destroyed, sweepErr := keyvault.SweepRetired(ctx, p.Pool, p.Vault, batch)
	if destroyed > 0 {
		p.Log.InfoContext(ctx, "channel credential reap: destroyed queued credentials no row names", "refs", destroyed)
	}
	return errors.Join(reapErr, sweepErr)
}
