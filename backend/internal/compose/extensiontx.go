// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The published transaction seam: the three SQL verbs a unit's own tables
// need (run by unitsql), and the door onto the governed core port. The doors
// onto the core's models and objects are here too.
// These are the types a unit holds; extruntime.go owns the Runtime's lifetime
// and scope.

import (
	"context"
	"fmt"

	"github.com/margince/margince/backend/internal/compose/extcapability"
	"github.com/margince/margince/backend/internal/compose/unitsql"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

// extensionTx bridges the published three-verb seam to pgx. It lives in
// internal/ and not in pkg/ because pkg/ is stdlib-only (depguard
// pkg-purity, and TestPublishedSurfaceIsPure): a published interface can
// describe a transaction, but only the core can hold one.
//
// There is no lifetime guard on this type. A Tx used after its transaction
// ended answers pgx's own ErrTxClosed, which is already an honest refusal —
// and it is the accurate one, because the transaction can end while the
// Runtime is still perfectly live (the callback returned, the call did not).
// ErrRuntimeExpired there would name the wrong fault.
type extensionTx struct {
	// sql runs the unit's own statements as the role that holds only its
	// tables. Core and Record write outside that role.
	sql unitsql.Tx
	// core is what the transaction can reach BESIDE the unit's own SQL, and it
	// is built by the Runtime rather than by this type: whether the invocation
	// has a caller, and what the role bound at boot, are facts about the call,
	// not about the transaction.
	core extensionCore
	// ledger records what the unit's OWN SQL did — the audit row and the bus
	// event the three verbs below cannot write for it. Built by the Runtime for
	// the same reason core is: which unit is writing, and under whose identity,
	// are facts about the invocation rather than about the transaction.
	ledger extensionLedger
}

//nolint:ireturn // returning the published port IS the seam: a unit holds extension.Core, never a core type.
func (t extensionTx) Core() extension.Core {
	return t.core
}

func (t extensionTx) Record(ctx context.Context, ch extension.Change, ev extension.Event) error {
	return t.ledger.Record(ctx, ch, ev)
}

func (t extensionTx) Exec(ctx context.Context, sql string, args ...any) (int64, error) {
	return t.sql.Exec(ctx, sql, args...)
}

//nolint:ireturn // Rows is the published cursor; a unit must never hold pgx.Rows.
func (t extensionTx) Query(ctx context.Context, sql string, args ...any) (extension.Rows, error) {
	return t.sql.Query(ctx, sql, args...)
}

//nolint:ireturn // Row is the published deferred read; the error is deferred to Scan by design.
func (t extensionTx) QueryRow(ctx context.Context, sql string, args ...any) extension.Row {
	return t.sql.QueryRow(ctx, sql, args...)
}

// needed is the gate every capability passes: the Runtime's lifetime and scope,
// then the unit's declaration. The composition is read on each call, so a unit
// that stops declaring a need loses it on its next call.
func (r *callRuntime) needed(ctx context.Context, capability extension.Capability) (context.Context, error) {
	ctx, err := r.scoped(ctx)
	if err != nil {
		return nil, err
	}
	if ext := r.deps.composed.unit(r.unit); ext.Name != "" && ext.Declares(capability) {
		return ctx, nil
	}
	return nil, fmt.Errorf("%w: add extension.Need %q to it", extension.ErrNotDeclared, capability)
}

//nolint:ireturn // returning the published port IS the seam: a unit holds extension.Models, never a core type.
func (r *callRuntime) Models() extension.Models {
	return extcapability.Models{
		Lane: func(task ai.Task) extcapability.Lane {
			if r.deps.models == nil {
				return nil
			}
			lane := r.deps.models(task)
			if lane == nil {
				return nil
			}
			return lane
		},
		Unit:       r.unit,
		Unattended: r.unattended,
		Gate: func(ctx context.Context) (context.Context, error) {
			scoped, err := r.needed(ctx, extension.CapabilityModels)
			if err == nil && r.home != nil {
				scoped = principal.WithCorrelationID(scoped, r.home.trace)
			}
			return scoped, err
		},
		Trace: func(ctx context.Context, task ai.Task) error {
			var component string
			if r.home != nil {
				component = r.home.id
			}
			return extcapability.Trace(ctx, r.deps.pool, r.unit, task, component)
		},
		PDF: processPDFReader,
	}
}

//nolint:ireturn // returning the published port IS the seam: a unit holds extension.Objects, never a core type.
func (r *callRuntime) Objects() extension.Objects {
	return extcapability.Objects{
		Store: r.deps.blob, Ledger: extcapability.PoolLedger(r.deps.pool), Unit: r.unit,
		Workspace: r.deps.storedWorkspace(),
		Gate:      func(ctx context.Context) (context.Context, error) { return r.needed(ctx, extension.CapabilityObjects) },
	}
}
