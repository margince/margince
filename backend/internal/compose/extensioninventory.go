// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/extcapability"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/pkg/extension"
)

// extensionCompositionObserved is the system_log action carrying the
// composed extension set; one row per observed CHANGE, so install,
// upgrade and removal — which all happen in source (ADR-0120 §5) — leave
// an attributable trail even though no request performed them.
const extensionCompositionObserved = "extension.composition_observed"

// extensionLedgerFact names this fact in the advisory-lock key, so an inventory
// observation serializes against other inventory observations and against nothing
// else.
const extensionLedgerFact = "extension-inventory"

// observedExtension is one unit of the recorded set. It gains the
// manifest digest when the governance slice embeds digests into the
// composed binary; until then name+version identify the unit in the log
// (the version string carries no authority, ADR-0120 §7).
type observedExtension struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ObserveExtensionInventory records the composed extension set in
// system_log when it differs from the last observation. Pre-bootstrap
// there is no workspace to record against — the observation is skipped
// and the first boot after bootstrap records it. objects is the store a
// removed unit's objects are swept from; nil sweeps nothing.
func ObserveExtensionInventory(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger, exts []extension.Extension, objects blobstore.Store) error {
	ctx, bootstrapped, err := bootLedgerScope(ctx, pool, "system:extension-inventory")
	if err != nil {
		return err
	}
	if !bootstrapped {
		if len(exts) > 0 {
			log.Info("extension inventory not recorded: installation not bootstrapped yet")
		}
		return nil
	}

	current := make([]observedExtension, 0, len(exts))
	for _, e := range exts {
		current = append(current, observedExtension{Name: string(e.Name), Version: string(e.Version)})
	}
	slices.SortFunc(current, func(a, b observedExtension) int {
		return strings.Compare(a.Name, b.Name)
	})

	changed := false
	err = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		// api and worker boot concurrently and both observe: without a
		// lock the two check-and-insert transactions each read the same
		// previous inventory and one change lands twice.
		if _, err := tx.Exec(ctx, bootLedgerLock, extensionLedgerFact); err != nil {
			return fmt.Errorf("compose: serializing the inventory observation: %w", err)
		}
		last, err := lastObservedExtensions(ctx, tx)
		if err != nil {
			return err
		}
		if slices.Equal(last, current) {
			return nil
		}
		marker, err := installationMarker(ctx, tx)
		if err != nil {
			return err
		}
		_, err = storekit.LogSystem(ctx, tx, extensionCompositionObserved, map[string]any{
			"extensions":    current,
			installationKey: marker,
		})
		if err != nil {
			return err
		}
		changed = true
		return nil
	})
	if err != nil {
		return err
	}
	// Every boot runs it, so a failed or skipped sweep is retried from the recorded
	// history. A storage fault does not stop the boot.
	company, err := database.ProvenWorkspace(ctx, pool)
	if err != nil {
		return err
	}
	if err := extcapability.SweepGone(ctx, pool, objects, extensionCompositionObserved, company.String(), exts); err != nil {
		log.Error("compose: deleting the objects of removed extensions failed; the next boot tries again", "err", err)
	}
	// Logged only after the transaction COMMITTED: an in-closure log line
	// would report a change the database may have rolled back.
	if changed {
		log.Info("extension composition changed", "extensions", len(current))
	}
	return nil
}

// lastObservedExtensions reads the most recent observation; none yet
// reads as the empty set, so a vanilla installation never logs and the
// first enabled extension does.
func lastObservedExtensions(ctx context.Context, tx pgx.Tx) ([]observedExtension, error) {
	var detail []byte
	marker, err := installationMarker(ctx, tx)
	if err != nil {
		return nil, err
	}
	// occurred_at leads the ordering: uuidv7 ids are monotonic only
	// within one process, and api + worker mint theirs independently —
	// same-millisecond rows could sort against observation order on id
	// alone. id stays as the deterministic tiebreak.
	err = tx.QueryRow(ctx,
		`SELECT detail->'extensions' FROM system_log
		  WHERE action = $1 AND detail->>'installation' = $2
		  ORDER BY occurred_at DESC, id DESC LIMIT 1`,
		extensionCompositionObserved, marker).Scan(&detail)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []observedExtension
	if err := json.Unmarshal(detail, &out); err != nil {
		return nil, fmt.Errorf("compose: last extension observation unreadable: %w", err)
	}
	return out, nil
}
