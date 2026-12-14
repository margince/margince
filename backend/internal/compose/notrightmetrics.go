// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// How often readers told Home that its advice on a deal was not right, by the
// reason they gave. Read at scrape time from the stored marks, so a restart
// loses nothing and every api replica answers the same numbers.

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/platform/httpserver"
)

const notRightFamily = "margince_home_not_right_reasons"

// notRightSection renders the gauge, one series per reason. A failed read
// writes nothing, for the reason jobMetricsSection gives.
func notRightSection(pool *pgxpool.Pool) func(context.Context, io.Writer) error {
	db := InstallationDB(pool)
	return func(ctx context.Context, w io.Writer) error {
		var counts map[string]int64
		err := db.Tx(ctx, func(tx pgx.Tx) error {
			var err error
			counts, err = dealstatus.ReasonCountsTx(ctx, tx)
			return err
		})
		if err != nil {
			slog.ErrorContext(ctx, "metrics: not-right count failed", "err", err)
			return nil
		}
		return writeNotRight(w, counts)
	}
}

func writeNotRight(w io.Writer, counts map[string]int64) error {
	if err := writeFamilyHeader(w, notRightFamily,
		"Not-right marks held on Home deal advice, by the reason the reader gave."); err != nil {
		return err
	}
	for _, reason := range dealstatus.NotRightReasons {
		if _, err := fmt.Fprintf(w, "%s{reason=%s} %d\n", notRightFamily, httpserver.Label(reason), counts[reason]); err != nil {
			return err
		}
	}
	return nil
}
