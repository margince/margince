// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A mailbox purge and a later signature may replace a name capture wrote. A
// name data task repeats capture's reading, so both still may.
func TestANameDataTaskRewriteStillCountsAsCapturesOwn(t *testing.T) {
	t.Parallel()
	for _, actor := range []string{TitleRepairActor, InitialsRepairActor} {
		t.Run(actor, func(t *testing.T) {
			t.Parallel()
			e := setupDedupe(t)
			ctx := e.as()
			id := e.staleDisplayName(ctx, t, "Dr Weiss", "Dr", "Weiss", "connector:gmail")
			if err := e.store.tx(ctx, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, `UPDATE contact SET owner_id = $2 WHERE id = $1`, id, e.rep); err != nil {
					return err
				}
				first, last := "Dr", "Weiss"
				moved, err := rewriteNameTx(principal.SystemActing(ctx, actor), tx, id,
					contactNameColumns{full: "Dr Weiss", first: &first, last: &last}, contactNameColumns{full: "Weiss"})
				if err == nil && !moved {
					t.Error("the rewrite left the stored name")
				}
				return err
			}); err != nil {
				t.Fatalf("rewriting the name: %v", err)
			}

			if err := e.store.tx(ctx, func(tx pgx.Tx) error {
				split, err := splitNameIsCapturesGuessTx(ctx, tx, id)
				if err != nil {
					return err
				}
				display, err := captureGuessedDisplayNamesTx(ctx, tx, &id, nil, displayRule{}, 1)
				if err != nil {
					return err
				}
				purgeable, err := CaptureMintedForSeatTx(ctx, tx, e.rep, []ids.UUID{id.UUID})
				if err != nil {
					return err
				}
				if !split || len(display) != 1 || !slices.Contains(purgeable, id.UUID) {
					t.Errorf("split guess %v, display guess %v, purgeable %v, want all three", split, len(display) == 1, len(purgeable) == 1)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
