// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package channelcredentialreap runs the pass that finishes what a chat
// disconnect could not: the vault deletes of the sealed credentials its archived
// connection still names. Which rows and refs qualify is decided in capture.
package channelcredentialreap

import (
	"context"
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

// batch bounds one pass. A row takes at most two vault deletes of
// keyvault.CleanupTimeout each, and the job's declared timeout covers both.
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
	reaped, err := store.ReapArchivedCredentials(ctx, batch)
	if reaped > 0 {
		p.Log.InfoContext(ctx, "channel credential reap: destroyed the credentials of archived connections", "rows", reaped)
	}
	return err
}
