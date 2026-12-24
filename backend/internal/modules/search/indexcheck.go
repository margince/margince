// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package search

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// indexCheckWindow is how long a finished full check counts. The full pass is
// daily, so two days leave room for one late pass.
const indexCheckWindow = 48 * time.Hour

// bindingWatcher notes whether a pass ever stored a vector under an identity
// other than want, even when the binding has come back since.
type bindingWatcher struct {
	Embedder
	want  string
	moved bool
}

func (w *bindingWatcher) EmbedIdentity() (string, int) {
	identity, dims := w.Embedder.EmbedIdentity()
	if identity != w.want {
		w.moved = true
	}
	return identity, dims
}

// startIndexCheck reads the database clock, which also writes updated_at, so
// the two compare without clock skew.
func (s *Store) startIndexCheck(ctx context.Context) (time.Time, error) {
	var started time.Time
	// pool-exempt: the database clock, no row is read.
	if err := s.db.Pool().QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&started); err != nil {
		return time.Time{}, fmt.Errorf("search: starting the index check: %w", err)
	}
	return started, nil
}

// finishIndexCheck records a full pass that read every row and left none
// pending under identity. A reindex that was claimed or released since the
// pass started moved updated_at, so the pass then records nothing.
// It leaves updated_at alone, which is the age of a reindex's last progress.
func (s *Store) finishIndexCheck(ctx context.Context, identity string, started time.Time) error {
	// pool-exempt: deployment metadata (embed_store_binding) with no audit or outbox row; this write commits on its own.
	_, err := s.db.Pool().Exec(ctx, `
		UPDATE embed_store_binding SET index_checked_at = $2
		WHERE singleton AND populated_identity = $1 AND status = 'idle' AND updated_at <= $2`, identity, started)
	if err != nil {
		return fmt.Errorf("search: recording the index check: %w", err)
	}
	return nil
}

// PassIfIndexChecked marks the System health source as passing when a recent
// full check covers the index as configured now. Otherwise it leaves the source
// as it is. A check older than the marker's last move describes an earlier index.
func (s *Store) PassIfIndexChecked(ctx context.Context, configuredIdentity string, source *identityapi.HealthSource) error {
	if err := auth.Require(ctx, "embedding_reindex", principal.ActionRead); err != nil {
		return err
	}
	var checked time.Time
	// pool-exempt: deployment metadata, no workspace_id
	err := s.db.Pool().QueryRow(ctx, `
		SELECT index_checked_at FROM embed_store_binding
		WHERE singleton AND populated_identity = $1 AND status = 'idle'
		  AND index_checked_at >= updated_at
		  AND index_checked_at > now() - make_interval(secs => $2)`,
		configuredIdentity, indexCheckWindow.Seconds()).Scan(&checked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("search: reading the index check: %w", err)
	}
	source.Availability = identityapi.HealthSourceAvailabilityAvailable
	source.Condition = identityapi.HealthSourceConditionClear
	source.Code, source.ObservedAt = "search_checked", &checked
	return nil
}
