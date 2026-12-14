// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// How many deal mails the workspace's holders were asked about: a newer
// exchange on an open deal that the deal owner may not open. Read at scrape
// time from the review tasks themselves, so a restart loses nothing and every
// api replica answers the same numbers. It sits beside the Home counters.

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
)

const holderReviewFamily = "margince_home_holder_reviews"

// holderReviewSection renders the gauge, one series per state of the review.
// A failed read writes nothing, for the reason jobMetricsSection gives.
func holderReviewSection(pool *pgxpool.Pool) func(context.Context, io.Writer) error {
	db := InstallationDB(pool)
	return func(ctx context.Context, w io.Writer) error {
		var open, settled int64
		err := db.Tx(ctx, func(tx pgx.Tx) error {
			var err error
			open, settled, err = activities.HolderReviewCounts(ctx, tx)
			return err
		})
		if err != nil {
			slog.ErrorContext(ctx, "metrics: holder review count failed", "err", err)
			return nil
		}
		return writeHolderReviews(w, open, settled)
	}
}

func writeHolderReviews(w io.Writer, open, settled int64) error {
	if err := writeFamilyHeader(w, holderReviewFamily,
		"Review tasks for deal mail its deal owner may not open, in this workspace. open waits for its holder. settled was shared, taken off the deal or ended with the deal."); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "%[1]s{state=\"open\"} %[2]d\n%[1]s{state=\"settled\"} %[3]d\n", holderReviewFamily, open, settled)
	return err
}
