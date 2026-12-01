// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package integrations

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ConfigPatch is a sparse update: a nil field means "leave it alone". The
// API key is deliberately absent — rotation goes through Connect, because a
// new key must be verified before it replaces a working one.
type ConfigPatch struct {
	Mode             *string
	Preset           *string
	Categories       *[]string
	AutomaticCreate  *bool
	AutomaticImport  *bool
	RefreshAfterDays *int
	DailyRunLimit    *int
	Budgets          *[]PoolBudget
}

// refuseUnusablePatch refuses what no row can answer: a version below zero and
// a patch that names no setting.
func refuseUnusablePatch(p ConfigPatch, ifMatch int64) error {
	if ifMatch < 0 {
		return &NegativeVersionError{Version: ifMatch}
	}
	if p.Mode == nil && p.Preset == nil && p.Categories == nil && p.AutomaticCreate == nil &&
		p.AutomaticImport == nil && p.RefreshAfterDays == nil && p.DailyRunLimit == nil && p.Budgets == nil {
		return &EmptyConfigurationError{}
	}
	return nil
}

// UpdateConfig patches the saved policy. The new version affects FUTURE runs
// only: a run already queued carries its own frozen snapshot, so widening the
// categories here cannot retroactively authorize a purchase (PI-AC-2).
//
// ifMatch is the caller's last-seen version. Zero means unconditional, which
// the contract permits when the header is absent; a mismatch is version skew
// rather than a silent overwrite of somebody else's edit.
//
// Zero is the ABSENCE of a precondition, never a version: the column starts at
// 1 and no row can carry zero. A transport handing zero because it could not
// read the caller's header would therefore be promoting a conditional write to
// an unconditional one — the exact overwrite the caller was preventing — so
// the transport refuses such a header rather than passing it here. A negative
// value cannot come from any row either, and is refused outright.
func (s *Store) UpdateConfig(ctx context.Context, name string, patch ConfigPatch, ifMatch int64) (Connection, error) {
	if err := auth.RequireHuman(ctx); err != nil {
		return Connection{}, err
	}
	if err := auth.Require(ctx, objectIntegrations, principal.ActionUpdate); err != nil {
		return Connection{}, err
	}
	if err := refuseUnusablePatch(patch, ifMatch); err != nil {
		return Connection{}, err
	}
	desc, err := s.registry.Descriptor(name)
	if err != nil {
		return Connection{}, apperrors.ErrNotFound
	}

	var out Connection
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := storekit.LockWriteIdentity(ctx, tx, "provider_connection", name); err != nil {
			return err
		}
		current, err := s.readOne(ctx, tx, name)
		if err != nil {
			return err
		}
		if ifMatch != 0 && current.Version != ifMatch {
			return apperrors.ErrVersionSkew
		}
		// readOne leaves the pool budgets out, and a save that resends them has
		// to be compared with what is stored.
		shown, err := s.loadConnections(ctx, tx)
		if err != nil {
			return err
		}
		current.Budgets = shown[name].Budgets

		merged := applyPatch(current, patch)
		if err := desc.ValidateSelection(merged.Preset, categoriesFrom(merged.Categories)); err != nil {
			return &UnsellableSelectionError{Reason: err.Error()}
		}
		if merged.Mode != "automatic_on_create" && merged.Mode != "on_demand" {
			return &InvalidModeError{Mode: merged.Mode}
		}
		for _, b := range merged.Budgets {
			if !knownPool(desc, b.Pool) {
				return &UnknownPoolError{Provider: desc.Name, Pool: b.Pool}
			}
		}

		if !configurationUnchanged(current, merged) {
			if err := s.writeConfig(ctx, tx, name, current, merged, patch.Budgets != nil); err != nil {
				return err
			}
			if shown, err = s.loadConnections(ctx, tx); err != nil {
				return err
			}
		}
		out, err = s.presentAfterWrite(ctx, tx, shown[name], desc)
		return err
	})
	if err != nil {
		return Connection{}, err
	}
	return out, nil
}

// writeConfig lands a policy that differs from the stored one, with the audit
// row that says what it was and what it became.
func (s *Store) writeConfig(
	ctx context.Context, tx pgx.Tx, name string, current, merged currentConfig, budgetsSent bool,
) error {
	if _, err := tx.Exec(ctx, `
		UPDATE provider_connection
		   SET mode = $2, preset = $3, automatic_individual_create = $4,
		       automatic_import = $5, categories = $6,
		       refresh_after_days = $7, daily_run_limit = $8
		 WHERE provider = $1`,
		name, merged.Mode, merged.Preset, merged.AutomaticCreate,
		merged.AutomaticImport, merged.Categories,
		merged.RefreshAfterDays, merged.DailyRunLimit); err != nil {
		return fmt.Errorf("integrations: updating the connection: %w", err)
	}
	if budgetsSent {
		if err := s.writeBudgets(ctx, tx, name, merged.Budgets, emptyCredits()); err != nil {
			return err
		}
	}
	_, err := storekit.Audit(ctx, tx, "update", "provider_connection", uuidOf(current.id),
		map[string]any{
			auditKeyMode: current.Mode, auditKeyPreset: current.Preset,
			auditKeyAutoCreate: current.AutomaticCreate, auditKeyAutoImport: current.AutomaticImport,
		},
		map[string]any{
			auditKeyMode: merged.Mode, auditKeyPreset: merged.Preset,
			auditKeyAutoCreate: merged.AutomaticCreate, auditKeyAutoImport: merged.AutomaticImport,
		})
	return err
}

// DeleteProviderData removes retained provider claims and the identifying
// metadata on this provider's runs. It is deliberately separate from
// disconnect: stopping the flow of data and destroying what was already
// bought are two different decisions, and a customer may want either without
// the other (PI-AC-6).
//
// The spend ledger survives, detached: what the installation paid is an
// accounting fact about the installation, and once the identifying columns
// beside it are gone it names nobody.
func (s *Store) DeleteProviderData(ctx context.Context, name string) error {
	if err := auth.RequireHuman(ctx); err != nil {
		return err
	}
	if err := auth.Require(ctx, objectIntegrations, principal.ActionDelete); err != nil {
		return err
	}
	if _, err := s.registry.Adapter(name); err != nil {
		return apperrors.ErrNotFound
	}
	// The records come FIRST, and each in its own transaction.
	//
	// First because the rows that say what a purchase filled are the map back
	// to it: deleting the claims and the ledger before reading that map would
	// leave the values on the records with nothing left to identify them by.
	//
	// One transaction per contact because this reaches every contact a purchase
	// touched, and the eraser locks those rows subject-first — a single
	// transaction over all of them is a deadlock against somebody's Art. 17
	// request, with an unbounded lock set on top.
	skipped, err := s.revertProviderFills(ctx, name)
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		// The claims belong to the owning domain, so the domain deletes them:
		// integrations does not write another module's table. compose supplies
		// this callback from contacts (see doc.go); with no domain bound there
		// are no claims to delete either.
		if s.deleteClaims != nil {
			if _, err := s.deleteClaims(ctx, tx, name); err != nil {
				return fmt.Errorf("integrations: deleting provider claims: %w", err)
			}
		}
		// The run rows stay as the spend ledger, but a run whose values are
		// gone must stop naming anybody: a row saying "we bought data about
		// this contact on this date" is data about that contact, and leaving
		// it while deleting the values would be a scrub in name only.
		//
		// A run whose values are NOT gone keeps naming its subject, and that is
		// the whole point of the NOT EXISTS. The revert above skips a subject
		// the caller has no write authority over, leaving the bought values on
		// the record; the run naming that contact is then the only map back to
		// them, so scrubbing it turns "not cleared yet" into "never clearable"
		// on the success path. The audit's records_not_cleared count and the
		// ledger now say the same thing. The two erasure paths carry no such
		// clause and must not grow one: each deletes every marker for its
		// subject in the same transaction first, so there is never a surviving
		// marker for their scrub to orphan, and an erasure that spared a run
		// would be an erasure that did not erase.
		//
		// The SET clause is storekit's because the Art. 17 erasure performs
		// the same scrub, and the two drifted once — six columns here, two
		// there, so exercising a legal right removed less than this settings
		// toggle did. The statement stays local: the fitness gates that prove
		// erasure reaches a table read the erasing package's own source.
		if _, err := tx.Exec(ctx,
			`UPDATE provider_run r SET`+storekit.ScrubProviderRunColumns+`
			  WHERE r.provider = $1
			    AND NOT EXISTS (SELECT 1 FROM provider_applied_field f WHERE f.run_id = r.id)`,
			name); err != nil {
			return fmt.Errorf("integrations: scrubbing run metadata: %w", err)
		}
		if _, err := storekit.LogSystem(ctx, tx, "provider_data_deleted",
			map[string]any{auditKeyProvider: name, "records_not_cleared": skipped}); err != nil {
			return err
		}
		return nil
	})
}

// readOne loads one connection's mutable policy under the caller's lock.
func (s *Store) readOne(ctx context.Context, tx pgx.Tx, name string) (currentConfig, error) {
	var c currentConfig
	err := tx.QueryRow(ctx, `
		SELECT id::text, mode, preset, automatic_individual_create, automatic_import,
		       categories, refresh_after_days, daily_run_limit, version
		  FROM provider_connection WHERE provider = $1`, name).
		Scan(&c.id, &c.Mode, &c.Preset, &c.AutomaticCreate, &c.AutomaticImport,
			&c.Categories, &c.RefreshAfterDays, &c.DailyRunLimit, &c.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return currentConfig{}, apperrors.ErrNotFound
	}
	if err != nil {
		return currentConfig{}, fmt.Errorf("integrations: reading the connection: %w", err)
	}
	return c, nil
}

type currentConfig struct {
	id               *string
	Mode             string
	Preset           string
	Categories       []string
	AutomaticCreate  bool
	AutomaticImport  bool
	RefreshAfterDays *int
	DailyRunLimit    *int
	Version          int64
	Budgets          []PoolBudget
}

// applyPatch folds a sparse patch onto the current policy.
func applyPatch(current currentConfig, patch ConfigPatch) currentConfig {
	out := current
	if patch.Mode != nil {
		out.Mode = *patch.Mode
	}
	if patch.Preset != nil {
		out.Preset = *patch.Preset
	}
	if patch.Categories != nil {
		out.Categories = *patch.Categories
	}
	if patch.AutomaticCreate != nil {
		out.AutomaticCreate = *patch.AutomaticCreate
	}
	if patch.AutomaticImport != nil {
		out.AutomaticImport = *patch.AutomaticImport
	}
	if patch.RefreshAfterDays != nil {
		out.RefreshAfterDays = patch.RefreshAfterDays
	}
	if patch.DailyRunLimit != nil {
		out.DailyRunLimit = patch.DailyRunLimit
	}
	if patch.Budgets != nil {
		out.Budgets = *patch.Budgets
	}
	return out
}

// revertProviderFills takes one provider's purchases back off the records they
// filled, one contact per transaction.
//
// A contact the caller may not write is skipped rather than failing the action:
// admin and ops are unbounded so this does not arise for a seeded role, but a
// custom role holding integrations:delete without write authority over every
// record should still get the claims and the ledger cleared.
//
// It returns how many it skipped, and the caller puts that in the system log.
// Reporting a clean sweep over records it could not reach is the one outcome
// this must not produce — an admin reading "deleted" would have no way to learn
// that some contacts still carry the values.
func (s *Store) revertProviderFills(ctx context.Context, name string) (int, error) {
	if s.revertFills.Subjects == nil || s.revertFills.RevertOne == nil {
		return 0, nil
	}
	var subjects []ids.UUID
	if err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		subjects, err = s.revertFills.Subjects(ctx, tx, name)
		return err
	}); err != nil {
		return 0, fmt.Errorf("integrations: reading whose records this provider filled: %w", err)
	}
	var skipped int
	for _, subject := range subjects {
		if err := s.db.Tx(ctx, func(tx pgx.Tx) error {
			_, err := s.revertFills.RevertOne(ctx, tx, name, subject)
			return err
		}); err != nil {
			if errors.Is(err, apperrors.ErrPermissionDenied) || errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) {
				skipped++
				continue
			}
			return skipped, fmt.Errorf("integrations: clearing what this provider filled: %w", err)
		}
	}
	return skipped, nil
}
