// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package config

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/settings"
)

// StoredApplyPairTx is StoredApplyTx for two settings a decision pairs. One
// statement reads the rows no boot source sets, so a write that changes both
// cannot commit between two reads. With both boot-set it reads no row.
func StoredApplyPairTx[A, B any](ctx context.Context, tx pgx.Tx, c *Config, a *Setting[A], b *Setting[B]) (A, B, error) {
	c = c.serving(ctx)
	var zeroA A
	var zeroB B
	rows, err := appliedRows(ctx, tx, c, machineryRow(a), machineryRow(b))
	if err != nil {
		return zeroA, zeroB, err
	}
	va, err := appliedValue(c, a, rows)
	if err != nil {
		return zeroA, zeroB, err
	}
	vb, err := appliedValue(c, b, rows)
	if err != nil {
		return zeroA, zeroB, err
	}
	return va, vb, nil
}

// StoredApplyTripleTx is StoredApplyPairTx for three settings read together.
func StoredApplyTripleTx[A, B, C any](ctx context.Context, tx pgx.Tx, c *Config, a *Setting[A], b *Setting[B], d *Setting[C]) (A, B, C, error) {
	c = c.serving(ctx)
	var zeroA A
	var zeroB B
	var zeroC C
	rows, err := appliedRows(ctx, tx, c, machineryRow(a), machineryRow(b), machineryRow(d))
	if err != nil {
		return zeroA, zeroB, zeroC, err
	}
	va, err := appliedValue(c, a, rows)
	if err != nil {
		return zeroA, zeroB, zeroC, err
	}
	vb, err := appliedValue(c, b, rows)
	if err != nil {
		return zeroA, zeroB, zeroC, err
	}
	vc, err := appliedValue(c, d, rows)
	if err != nil {
		return zeroA, zeroB, zeroC, err
	}
	return va, vb, vc, nil
}

// StoredApplyQuadTx is StoredApplyPairTx for four settings read together.
func StoredApplyQuadTx[A, B, C, D any](ctx context.Context, tx pgx.Tx, c *Config, a *Setting[A], b *Setting[B], d *Setting[C], e *Setting[D]) (va A, vb B, vc C, vd D, err error) {
	c = c.serving(ctx)
	rows, err := appliedRows(ctx, tx, c, machineryRow(a), machineryRow(b), machineryRow(d), machineryRow(e))
	if err != nil {
		return va, vb, vc, vd, err
	}
	if va, err = appliedValue(c, a, rows); err != nil {
		return va, vb, vc, vd, err
	}
	if vb, err = appliedValue(c, b, rows); err != nil {
		return va, vb, vc, vd, err
	}
	if vc, err = appliedValue(c, d, rows); err != nil {
		return va, vb, vc, vd, err
	}
	vd, err = appliedValue(c, e, rows)
	return va, vb, vc, vd, err
}

// machineryEntry is one setting a batched machinery read asks for: its row,
// its key, and whether it may be read without its gate.
type machineryEntry struct {
	row     settings.Definition
	key     string
	refusal error
}

func machineryRow[T any](s *Setting[T]) machineryEntry {
	return machineryEntry{row: s.row, key: s.Key(), refusal: requireMachinery(s)}
}

// appliedRows reads, in one statement, the rows of the entries no boot source
// locks. With every entry boot-locked it reads no row.
func appliedRows(ctx context.Context, tx pgx.Tx, c *Config, entries ...machineryEntry) (map[string]json.RawMessage, error) {
	var unlocked []settings.Definition
	for _, entry := range entries {
		if entry.refusal != nil {
			return nil, entry.refusal
		}
		if _, locked := c.Locked(ctx, entry.key); !locked {
			unlocked = append(unlocked, entry.row)
		}
	}
	if len(unlocked) == 0 {
		return map[string]json.RawMessage{}, nil
	}
	return settings.ApplyManyTx(ctx, tx, unlocked...)
}

// appliedValue is s's boot value, else the row ApplyManyTx read for it.
func appliedValue[T any](c *Config, s *Setting[T], rows map[string]json.RawMessage) (T, error) {
	if v, _, ok := bootValue(c, s); ok {
		return v, nil
	}
	var v T
	if err := json.Unmarshal(rows[s.Key()], &v); err != nil {
		return v, fmt.Errorf("config: decoding %s: %w", s.Key(), err)
	}
	return v, nil
}
