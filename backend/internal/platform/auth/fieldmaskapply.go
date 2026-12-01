// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

// The per-row pass that turns a caller's masks into a rendered page: collect
// what this reader may not have, withhold it, name it. One spelling, because
// four record types owe the same answer and the copy that forgets the
// write-authority arm is the one that ships the figure.

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/fieldmask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ApplyFieldMasks withholds, per row, the columns this caller's role does not
// read, and names them on the row so a reader can tell withheld from empty.
//
// Generic over the row type with caller-supplied accessors, like StampWritable
// beside it: platform owns no contract type and must not learn one. withhold is
// the module's registry of what each field's absence means on its own record;
// extra contributes names the module collected for itself — the references a
// deal may not hand back are a question about ROWS that ends the same way.
//
// writable is StampWritable's return for this page where the caller already has
// it, so one question costs one statement and cannot be answered twice over;
// nil resolves it here, and only if some mask would lift on the answer.
func ApplyFieldMasks[T any](ctx context.Context, tx pgx.Tx, object string,
	rows []T,
	id func(T) ids.UUID,
	withhold map[string]func(*T),
	setMasked func(*T, []string),
	extra func(rowIndex int) []string,
	writable map[ids.UUID]bool,
) error {
	if len(rows) == 0 {
		return nil
	}
	names, err := maskedNamesPerRow(ctx, tx, object, rows, id, extra, writable)
	if err != nil {
		return err
	}
	for i := range rows {
		withholdNamed(&rows[i], names[i], withhold, setMasked)
	}
	return nil
}

// withheldNames is the ordered set of fields withheld from ONE row. Ordered
// because masked_fields goes on the wire, and a client diffing two reads of one
// row must not see the list reshuffle under it.
type withheldNames []string

func (w *withheldNames) add(fields ...string) {
	for _, field := range fields {
		if !slices.Contains(*w, field) {
			*w = append(*w, field)
		}
	}
}

// maskedNamesPerRow collects what each row of the page withholds, before
// anything is nulled: the role's masks, answered against this row's write
// authority, and whatever the module's own pass adds — each through the same
// group closure, since a field gives its group away whoever withheld it.
// A supplied map never widens what goes out: the lift lives in MaskedFields,
// which refuses it on an object whose rows cannot answer write authority, so
// the two lists are equal there and the map decides nothing.
func maskedNamesPerRow[T any](ctx context.Context, tx pgx.Tx, object string,
	rows []T, id func(T) ids.UUID, extra func(rowIndex int) []string,
	writable map[ids.UUID]bool,
) ([]withheldNames, error) {
	p, err := rbacActor(ctx)
	if err != nil {
		return nil, err
	}
	outsideAuthority, insideAuthority := MaskedFields(p, object, false), MaskedFields(p, object, true)
	// The page buys the write-authority statement only where the answer could
	// change what it withholds, so an unconditioned page pays nothing. A
	// condition the object cannot answer lifts nothing in MaskedFields either,
	// which is what keeps this off WritableSubset's non-shareable refusal.
	if writable == nil && !slices.Equal(outsideAuthority, insideAuthority) {
		if writable, err = writeAuthorityOfPage(ctx, tx, object, rows, id); err != nil {
			return nil, err
		}
	}
	names := make([]withheldNames, len(rows))
	for i := range rows {
		if writable[id(rows[i])] {
			names[i].add(insideAuthority...)
		} else {
			names[i].add(outsideAuthority...)
		}
		if extra != nil {
			for _, field := range extra(i) {
				names[i].add(fieldmask.Withheld(object, []string{field})...)
			}
		}
	}
	return names, nil
}

// writeAuthorityOfPage answers in ONE statement which rows of the page the
// caller could change. Archived rows stay in the answer, because a mask applies
// to a record a caller may still read.
func writeAuthorityOfPage[T any](ctx context.Context, tx pgx.Tx, object string,
	rows []T, id func(T) ids.UUID,
) (map[ids.UUID]bool, error) {
	rowIDs := make([]ids.UUID, 0, len(rows))
	for _, row := range rows {
		rowIDs = append(rowIDs, id(row))
	}
	return MaskLiftSubset(ctx, tx, object, rowIDs)
}

// MaskLiftSubset is WritableSubset as a mask on write authority asks it: the
// rows on which such a mask lifts. A field the caller may edit through an open
// task is one they may read, so the task counts.
func MaskLiftSubset(ctx context.Context, tx pgx.Tx, table string, rowIDs []ids.UUID) (map[ids.UUID]bool, error) {
	return WritableSubset(contentWrite(ctx), tx, table, rowIDs)
}

// withholdNamed nulls every named field on the row and records the names it
// actually nulled. A name with no withhold func is DROPPED, not reported:
// naming a field in masked_fields while still sending its value is a worse
// answer than either half alone.
func withholdNamed[T any](row *T, names withheldNames,
	withhold map[string]func(*T), setMasked func(*T, []string),
) {
	named := make([]string, 0, len(names))
	for _, field := range names {
		hide, known := withhold[field]
		if !known {
			continue
		}
		hide(row)
		named = append(named, field)
	}
	if len(named) > 0 {
		setMasked(row, named)
	}
}
