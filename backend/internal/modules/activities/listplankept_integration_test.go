// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
)

// Each filter shape is its own statement of about a hundred kilobytes, and its
// plan holds megabytes of the connection until the connection closes.
func TestAnActivityListLeavesNoPlanOnItsConnectionUnlessTheReadReusesIt(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	contact := e.buyer(t)
	e.seedCopiedMail(t, contact)
	store := handledStore(e)
	// keptLists reads three shapes on one connection and counts the lists the
	// connection still holds prepared.
	keptLists := func(ctx context.Context, keep bool) (kept int) {
		t.Helper()
		base := ListActivitiesInput{EntityType: new("contact"), EntityID: &contact, Limit: new(7), KeepPlan: keep}
		collapsed, mail := base, base
		collapsed.CollapseSeatCopies = true
		mail.Kind = new("email")
		err := database.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
			if err := tx.Conn().DeallocateAll(ctx); err != nil {
				return err
			}
			for _, in := range []ListActivitiesInput{base, collapsed, mail} {
				rows, _, err := store.ListActivitiesIn(ctx, tx, in)
				if err != nil {
					return err
				}
				if len(rows) != 7 {
					t.Errorf("a list read %d rows, want the page of 7", len(rows))
				}
			}
			return tx.QueryRow(ctx, `SELECT count(*) FROM pg_prepared_statements
				WHERE statement LIKE 'SELECT a.system_text, a.id%LIMIT%'`).Scan(&kept)
		})
		if err != nil {
			t.Fatal(err)
		}
		return kept
	}
	reader := e.followUpReader()
	if kept := keptLists(reader, false); kept != 0 {
		t.Errorf("the connection kept %d activity lists, want none", kept)
	}
	if kept := keptLists(reader, true); kept != 3 {
		t.Errorf("a caller that reuses plans left %d lists on its connection, want all 3", kept)
	}
	err := database.WithSnapshot(reader, e.pool, func(ctx context.Context) error {
		return database.ReuseGenericPlans(ctx, func(ctx context.Context) error {
			if kept := keptLists(ctx, false); kept != 3 {
				t.Errorf("a snapshot that reuses plans left %d lists on its connection, want all 3", kept)
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}
