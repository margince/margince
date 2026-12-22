// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// SeedRawCapture stores one raw_capture row as the connector's receiver would
// have left it and returns its id, which an ingest job names.
func (e *Env) SeedRawCapture(t *testing.T, sourceSystem, sourceID string, payload []byte) ids.UUID {
	t.Helper()
	rawID := ids.NewV7()
	e.WsExec(t, `INSERT INTO raw_capture (id, source_system, source_id, payload) VALUES ($1, $2, $3, $4)`,
		rawID, sourceSystem, sourceID, payload)
	return rawID
}

// VaultHolds reports whether the vault still resolves ref in the test workspace.
func (e *Env) VaultHolds(v keyvault.Vault, ref string) bool {
	_, err := v.Get(context.Background(), ids.From[ids.WorkspaceKind](e.WS), keyvault.Ref(ref))
	return err == nil
}

// DestroyErasedLinks runs the post-erasure link destruction as the system
// actor the worker runs it as.
func (e *Env) DestroyErasedLinks(store *activities.Store) error {
	return store.DestroyErasedLinks(principal.SystemActing(e.Admin(), "system"))
}

// LabelCapture writes a classify verdict about the activity as it stands now.
// It is for suites about what a label does, not the read-to-write window.
func (e *Env) LabelCapture(ctx context.Context, id ids.UUID, label string) (bool, error) {
	var version int64
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT version FROM activity WHERE id = $1 AND restricted_at IS NULL`, id).Scan(&version)
	}); err != nil {
		return false, err
	}
	return e.Activities.SetCaptureLabel(ctx, id, label, version)
}
