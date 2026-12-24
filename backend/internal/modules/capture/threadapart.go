// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

// linkedThreads is what a mail's reply links ask of the threads they reach.
type linkedThreads struct {
	merge []string
	// apart holds the hidden threads a protected one keeps out of the merge.
	apart []string
}

// apartSQL reads which threads hold hidden mail and which hold protected mail
// that is still shown.
var apartSQL = `SELECT k.key,
	  EXISTS (SELECT 1 FROM activity h WHERE h.thread_key = k.key AND h.kind = 'email' AND h.hidden_at IS NOT NULL),
	  EXISTS (SELECT 1 FROM activity p WHERE p.thread_key = k.key AND p.kind = 'email' AND p.archived_at IS NULL
	            AND p.hidden_at IS NULL AND ` + mailProtectedSQL("p") + `)
	  FROM unnest(@keys::text[]) AS k(key) ORDER BY k.key`

// keepHiddenApartTx takes the hidden threads out of a merge that a protected
// one takes part in. Plain mail beside the protected thread then stays shown too.
func keepHiddenApartTx(ctx context.Context, tx pgx.Tx, linked []string) (linkedThreads, error) {
	if len(linked) < 2 {
		return linkedThreads{merge: linked}, nil
	}
	rows, err := tx.Query(ctx, apartSQL, pgx.NamedArgs{sqlArgKeys: linked})
	if err != nil {
		return linkedThreads{}, fmt.Errorf("capture: reading which linked threads are protected: %w", err)
	}
	var out linkedThreads
	var key string
	var hidden, shown, protected bool
	if _, err := pgx.ForEachRow(rows, []any{&key, &hidden, &shown}, func() error {
		if hidden {
			out.apart = append(out.apart, key)
		} else {
			out.merge = append(out.merge, key)
		}
		protected = protected || shown
		return nil
	}); err != nil {
		return linkedThreads{}, fmt.Errorf("capture: reading which linked threads are protected: %w", err)
	}
	if !protected {
		return linkedThreads{merge: linked}, nil
	}
	return out, nil
}

// shareHoldSQL gives every linked thread each seat's firmest hold among them, as
// a merge does. A replay keeps the threads their owner has shared since.
var shareHoldSQL = `INSERT INTO capture_thread_verdict AS t
	       (thread_key, user_id, status, kind, confidence, disposition_reason, seen_addresses, first_activity_id, resolved_at)
	SELECT k.key, h.user_id, h.status, h.kind, h.confidence, h.disposition_reason, h.seen_addresses, h.first_activity_id, h.resolved_at
	  FROM unnest(@keys::text[]) AS k(key)
	 CROSS JOIN (SELECT DISTINCT ON (v.user_id) v.* FROM capture_thread_verdict v
	              WHERE v.thread_key = ANY(@keys::text[]) AND ` + threadverdict.HoldsSQL("v.status") + `
	              ORDER BY v.user_id, v.status = '` + VerdictHeldByOwner + `' DESC, v.status = '` + VerdictHeld + `' DESC, v.thread_key) h
	ON CONFLICT (thread_key, user_id) DO UPDATE
	   SET status = excluded.status, kind = excluded.kind, confidence = excluded.confidence,
	       disposition_reason = excluded.disposition_reason, seen_addresses = excluded.seen_addresses,
	       first_activity_id = excluded.first_activity_id, resolved_at = excluded.resolved_at,
	       next_attempt_at = NULL, claimed_until = NULL, claimed_by = NULL, updated_at = now()
	 WHERE NOT (` + threadverdict.HoldsSQL("t.status") + `) AND (@created OR t.status <> '` + VerdictSharedByOwner + `')`

// shareRefusedHoldTx keeps a mail as closed as each thread it links. Threads
// kept apart never fold their verdicts, so their hold would not reach it.
func shareRefusedHoldTx(ctx context.Context, tx pgx.Tx, linked linkedThreads, created bool) error {
	if len(linked.apart) == 0 {
		return nil
	}
	keys := slices.Concat(linked.merge, linked.apart)
	if err := storekit.LockThreadKeysTx(ctx, tx, keys...); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, shareHoldSQL, pgx.NamedArgs{sqlArgKeys: keys, "created": created}); err != nil {
		return fmt.Errorf("capture: sharing the hold of threads kept apart: %w", err)
	}
	return nil
}
