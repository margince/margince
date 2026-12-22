// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/sellerday"
)

func personalReviewSection(pool *pgxpool.Pool) func(context.Context, io.Writer) error {
	scheduler := sellerday.Scheduler{DB: InstallationDB(pool)}
	return func(ctx context.Context, w io.Writer) error {
		counts, err := scheduler.ReviewCounts(schedulerContext(ctx), time.Now())
		if err != nil {
			slog.ErrorContext(ctx, "metrics: personal review count failed", "err", err)
			return nil
		}
		return writePersonalReviews(w, counts)
	}
}

func writePersonalReviews(w io.Writer, counts sellerday.ReviewCounts) error {
	const family = "margince_home_reviews"
	if err := writeFamilyHeader(w, family, "Live personal review grants by publication proof. Previous advice remains readable. Hidden advice needs verification."); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, `%[1]s{state="current"} %[2]d
%[1]s{state="previous"} %[3]d
%[1]s{state="hidden"} %[4]d
%[1]s{state="missing"} %[5]d
`, family, counts.Current, counts.Previous, counts.Hidden, counts.Missing)
	return err
}
