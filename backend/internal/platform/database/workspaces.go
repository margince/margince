// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// InstallationCompanyKey is the installation_state row that names the
// installation's company. The row is the company: while it exists the
// installation has one, and an installation never holds a second.
const InstallationCompanyKey = "installation_company"

// ErrNotBootstrapped means the database holds no company. The API refuses to
// serve until it has bootstrapped one, and the worker retries until then.
var ErrNotBootstrapped = errors.New("database: installation not bootstrapped; no active company exists")

// InstallationWorkspace is LiveWorkspace for the caller that needs a company
// to exist: no company is ErrNotBootstrapped. It is the one lookup behind
// every handle's Workspace. Nothing caches its answer, so an archived or
// replaced company is seen on the next call.
func InstallationWorkspace(ctx context.Context, pool *pgxpool.Pool) (ids.UUID, error) {
	if pool == nil {
		return ids.UUID{}, fmt.Errorf("%w: no pool was injected", ErrNoWorkspace)
	}
	// pool-exempt: installation lookup. This reads the installation company before any transaction exists.
	return installationFrom(ctx, pool)
}

// InstallationWorkspaceTx is InstallationWorkspace on the caller's transaction,
// so the answer and the statements that follow it see one snapshot.
func InstallationWorkspaceTx(ctx context.Context, tx pgx.Tx) (ids.UUID, error) {
	return installationFrom(ctx, tx)
}

// ProvenWorkspace names the installation's one live company for a caller that
// holds a pool and no handle. It answers from the proof every handle on pool
// shares, so a read path that opens no transaction pays one lookup per
// InstallationRecheck. It fails when the installation has no company.
func ProvenWorkspace(ctx context.Context, pool *pgxpool.Pool) (ids.WorkspaceID, error) {
	if pool == nil {
		return ids.WorkspaceID{}, fmt.Errorf("%w: no pool was injected", ErrNoWorkspace)
	}
	return ForInstallation(pool).Workspace(ctx)
}

// installationWorkspaceMemo is the transaction-memo key of the live company.
// Every reader in one transaction shares it.
const installationWorkspaceMemo = "database:installation-workspace"

// WorkspaceTx names the installation's one live company inside tx. A store
// calls it for an audit entity id, a storage key or a job envelope.
// A transaction on an installation handle has already answered, so the call
// costs nothing there. Any other transaction looks it up once. It fails with
// ErrNotBootstrapped when no company is live.
func WorkspaceTx(ctx context.Context, tx pgx.Tx) (ids.WorkspaceID, error) {
	live, err := Remember(tx, installationWorkspaceMemo, func() (ids.UUID, error) {
		return InstallationWorkspaceTx(ctx, tx)
	})
	if err != nil {
		return ids.WorkspaceID{}, err
	}
	return ids.From[ids.WorkspaceKind](live), nil
}

// LiveWorkspace returns the installation's company, or ok=false when none
// exists yet. It is the single read a pass over the
// installation starts from.
func LiveWorkspace(ctx context.Context, pool *pgxpool.Pool) (ws ids.UUID, ok bool, err error) {
	// pool-exempt: installation lookup. This reads the installation company before any transaction exists.
	return liveFrom(ctx, pool)
}

// LiveWorkspaceOn is LiveWorkspace on a transaction or a connection the caller
// already holds.
func LiveWorkspaceOn(ctx context.Context, q Querier) (ids.UUID, bool, error) {
	return liveFrom(ctx, q)
}

// Querier is what a transaction and a connection both offer.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func installationFrom(ctx context.Context, q Querier) (ids.UUID, error) {
	ws, ok, err := liveFrom(ctx, q)
	if err != nil {
		return ids.UUID{}, err
	}
	if !ok {
		return ids.UUID{}, ErrNotBootstrapped
	}
	return ws, nil
}

func liveFrom(ctx context.Context, q Querier) (ids.UUID, bool, error) {
	rows, err := q.Query(ctx, `SELECT value->>'id' FROM installation_state WHERE key = $1`, InstallationCompanyKey)
	if err != nil {
		return ids.UUID{}, false, fmt.Errorf("database: reading the installation's company: %w", err)
	}
	named, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return ids.UUID{}, false, fmt.Errorf("database: reading the installation's company: %w", err)
	}
	if len(named) == 0 {
		return ids.UUID{}, false, nil
	}
	company, err := ids.Parse(named[0])
	if err != nil {
		return ids.UUID{}, false, fmt.Errorf("database: the installation's company is not an id: %w", err)
	}
	return company, true, nil
}
