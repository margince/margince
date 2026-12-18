// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A temporary table shadows the real one for this session only. One Home read
// then fails inside the review's transaction, and no other test sees it.
func TestAFailedHomeReadStopsTheNotRightMatchAndLeavesTheReviewTransactionUsable(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ shadowed, part string }{
		{shadowed: "deal_move_dismissal", part: homeHoldersPart},
		{shadowed: "contact", part: "colleague_contact"},
	} {
		t.Run(c.part, func(t *testing.T) {
			t.Parallel()
			e := integration.Setup(t)
			pipeline, stage, _ := integration.DealFixture(t, e)
			deal := e.SeedDeal(t, "A deal under review", pipeline, stage, &e.Rep1)
			ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)
			err := e.DB().Tx(ctx, func(tx pgx.Tx) error {
				shadow := fmt.Sprintf(`CREATE TEMP TABLE %s (shadow int) ON COMMIT DROP`, pgx.Identifier{c.shadowed}.Sanitize())
				if _, err := tx.Exec(ctx, shadow); err != nil {
					return err
				}
				_, err := homeNotRight(e.Pool)(ctx, tx, e.Rep1, clocktest.Now(t), []ids.UUID{deal})
				if err == nil || !strings.Contains(err.Error(), c.part) {
					t.Errorf("err = %v, want the failed %s read named", err, c.part)
				}
				var one int
				return tx.QueryRow(ctx, `SELECT 1`).Scan(&one)
			})
			if err != nil {
				t.Fatalf("the review's transaction did not outlive the failed read: %v", err)
			}
		})
	}
}
