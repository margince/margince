// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// QuietLaneNow is the fixed read instant; every exchange is dated from it.
var QuietLaneNow = time.Date(2026, time.March, 10, 9, 0, 0, 0, time.UTC)

// SeedQuietExchange records two mails between a sender and a contact, with a
// copied colleague, and folds them through the real projection writer.
func SeedQuietExchange(t *testing.T, e *Env, sender, copied, contact ids.UUID, daysAgo int) {
	t.Helper()
	owner := OwnerConn(t)
	SeedQuietExchangeAt(t, e, owner, sender, copied, contact, QuietLaneNow.AddDate(0, 0, -daysAgo))
}

// SeedQuietExchangeAt is SeedQuietExchange with the last mail at an instant.
func SeedQuietExchangeAt(t *testing.T, e *Env, owner *pgx.Conn, sender, copied, contact ids.UUID, last time.Time) {
	t.Helper()
	FoldQuietExchanges(t, e, InsertQuietExchange(t, owner, sender, copied, contact, last))
}

// InsertQuietExchange leaves projection work to the caller so a large
// candidate set can be folded together.
func InsertQuietExchange(t *testing.T, owner *pgx.Conn, sender, copied, contact ids.UUID, last time.Time) []ids.UUID {
	t.Helper()
	batch := &pgx.Batch{}
	var mails []ids.UUID
	for _, at := range []time.Time{last.AddDate(0, 0, -1), last} {
		activity := ids.NewV7()
		batch.Queue(`
			INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by)
			VALUES ($1, 'email', 'checking in', $2, 'outbound', 'manual', 'human:x')`, activity, at)
		batch.Queue(`INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`, activity, contact)
		for _, party := range []struct {
			column string
			id     ids.UUID
			role   string
		}{{"user_id", sender, "from"}, {"contact_id", contact, "to"}, {"user_id", copied, "cc"}} {
			if party.id.IsZero() {
				continue
			}
			batch.Queue(`INSERT INTO activity_participant (activity_id, `+party.column+`, role) VALUES ($1, $2, $3)`,
				activity, party.id, party.role)
		}
		mails = append(mails, activity)
	}
	ctx := t.Context()
	if err := pgx.BeginFunc(ctx, owner, func(tx pgx.Tx) error {
		if err := storekit.LockMeetingAttendeeWrites(ctx, tx, mails...); err != nil {
			return err
		}
		return tx.SendBatch(ctx, batch).Close()
	}); err != nil {
		t.Fatalf("writing the exchange: %v", err)
	}
	return mails
}

// FoldQuietExchanges folds mails into the projection through its real writer.
func FoldQuietExchanges(t *testing.T, e *Env, folded []ids.UUID) {
	t.Helper()
	wsCtx := context.Background()
	if err := database.WithTx(wsCtx, e.Pool, func(tx pgx.Tx) error {
		return search.RecomputeEdgesForActivities(wsCtx, tx, folded)
	}); err != nil {
		t.Fatalf("folding the exchange into the projection: %v", err)
	}
}
