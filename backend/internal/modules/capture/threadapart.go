// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

// linkedThreads is what a mail's reply links ask of the threads they reach.
type linkedThreads struct {
	merge []string
	// own is the mail's thread when it stays out of the merge, and refused the
	// threads it would otherwise have joined.
	own     string
	refused []string
}

// apartSQL reads which threads hold hidden mail and which hold protected mail
// that is still shown.
var apartSQL = `SELECT k.key,
	  EXISTS (SELECT 1 FROM activity h WHERE h.thread_key = k.key AND h.kind = 'email' AND h.hidden_at IS NOT NULL),
	  EXISTS (SELECT 1 FROM activity p WHERE p.thread_key = k.key AND p.kind = 'email' AND p.archived_at IS NULL
	            AND p.hidden_at IS NULL AND ` + mailProtectedSQL("p") + `)
	  FROM unnest(@keys::text[]) AS k(key)`

// keepProtectedApartTx never lets a hidden thread merge with one that shows
// protected mail: a merge hides that mail and every later message beside it.
func keepProtectedApartTx(ctx context.Context, tx pgx.Tx, linked []string, own string) (linkedThreads, error) {
	if len(linked) < 2 {
		return linkedThreads{merge: linked}, nil
	}
	rows, err := tx.Query(ctx, apartSQL, pgx.NamedArgs{sqlArgKeys: linked})
	if err != nil {
		return linkedThreads{}, fmt.Errorf("capture: reading which linked threads are protected: %w", err)
	}
	var hidden, protected []string
	var key string
	var hides, protects bool
	if _, err := pgx.ForEachRow(rows, []any{&key, &hides, &protects}, func() error {
		if hides {
			hidden = append(hidden, key)
		}
		if protects {
			protected = append(protected, key)
		}
		return nil
	}); err != nil {
		return linkedThreads{}, fmt.Errorf("capture: reading which linked threads are protected: %w", err)
	}
	if len(protected) == 0 || !slices.ContainsFunc(hidden, func(h string) bool {
		return len(protected) > 1 || protected[0] != h
	}) {
		return linkedThreads{merge: linked}, nil
	}
	merge := slices.DeleteFunc(slices.Clone(linked), func(k string) bool { return k == own || slices.Contains(protected, k) })
	if own == "" {
		return linkedThreads{merge: merge}, nil
	}
	refused := slices.DeleteFunc(slices.Clone(linked), func(k string) bool { return k == own })
	return linkedThreads{merge: merge, own: own, refused: refused}, nil
}

// carryRefusedHoldTx keeps a new mail as closed as the threads it answers. It
// stays out of them, so their hold would not reach it by a merge.
func carryRefusedHoldTx(ctx context.Context, tx pgx.Tx, seat ids.UUID, linked linkedThreads) error {
	if len(linked.refused) == 0 {
		return nil
	}
	var held string
	err := tx.QueryRow(ctx, `SELECT v.thread_key FROM capture_thread_verdict v
	   WHERE v.thread_key = ANY(@keys::text[]) AND v.user_id = @seat AND `+threadverdict.HoldsSQL("v.status")+`
	   ORDER BY v.thread_key LIMIT 1`, pgx.NamedArgs{sqlArgKeys: linked.refused, "seat": seat}).Scan(&held)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("capture: reading the hold of a linked thread: %w", err)
	}
	return CarryThreadVerdictsTx(ctx, tx, held, linked.own)
}
