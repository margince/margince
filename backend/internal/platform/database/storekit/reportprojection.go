// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// FenceReportProjection serializes publication with erasure and authority changes. Under
// repeatable read, a publisher with a stale snapshot must retry before reading facts.
func FenceReportProjection(ctx context.Context, tx pgx.Tx) error {
	return fenceReports(ctx, tx, "UPDATE report_projection_fence SET generation=generation+1 WHERE singleton")
}

// FenceMessagePurge forces the same snapshot conflict without signalling a
// role change. The erasure audit bumps the content counter so an
// in-flight review must recheck its evidence before publication.
func FenceMessagePurge(ctx context.Context, tx pgx.Tx) error {
	return fenceReports(ctx, tx, "UPDATE report_projection_fence SET singleton=singleton WHERE singleton")
}

func fenceReports(ctx context.Context, tx pgx.Tx, statement string) error {
	result, err := tx.Exec(ctx, statement)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return errors.New("report projection fence is unavailable")
	}
	return nil
}
