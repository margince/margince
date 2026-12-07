// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package meetingbrief

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The brief's deal answers to a mask on its currency as the deal read does.
// The amount a currency-only mask leaves stays, and without its currency the
// brief states no figure.
func TestTheBriefWithholdsAMaskedDealCurrency(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	owner, err := pgx.Connect(ctx, testdb.New(t).OwnerDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(context.Background()); err != nil {
			t.Errorf("closing the owner connection: %v", err)
		}
	})
	if err := testdb.EnsureSchema(ctx, owner); err != nil {
		t.Fatal(err)
	}
	tx, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Errorf("rolling back: %v", err)
		}
	}()
	now := clocktest.Now(t)
	meetingID := ids.NewV7()
	if _, err := tx.Exec(ctx, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'meeting', 'Pricing call', $2, 'manual', 'human:seed')`, meetingID, now.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `WITH p AS (INSERT INTO pipeline (name) VALUES ('Currency mask') RETURNING id),
		s AS (INSERT INTO stage (pipeline_id, name, position, semantic, win_probability)
		      SELECT id, 'Open', 1, 'open', 10 FROM p RETURNING id, pipeline_id),
		d AS (INSERT INTO deal (pipeline_id, stage_id, name, amount_minor, currency, source, captured_by)
		      SELECT s.pipeline_id, s.id, 'Zenith rollout', 1850000, 'CHF', 'manual', 'human:seed' FROM s RETURNING id)
		INSERT INTO activity_link (activity_id, entity_type, deal_id)
		SELECT $1, 'deal', d.id FROM d`, meetingID); err != nil {
		t.Fatal(err)
	}

	s := &Service{}
	read := func(masks ...principal.FieldMask) dealRow {
		t.Helper()
		reader := principal.WithActor(ctx, principal.Principal{
			Type: principal.PrincipalHuman, ID: "human:test", UserID: ids.NewV7(),
			Permissions: principal.Permissions{
				RowScope:   principal.RowScopeTeam,
				Objects:    map[string]principal.ObjectGrant{"activity": {Read: true}, "deal": {Read: true}},
				FieldMasks: masks,
			},
		})
		got, err := s.readMeeting(reader, tx, meetingID, nil, now, "en")
		if err != nil {
			t.Fatalf("readMeeting: %v", err)
		}
		if got.Deal == nil || got.Deal.AmountMinor == nil {
			t.Fatalf("readMeeting carries deal %+v, want the linked deal with its amount", got.Deal)
		}
		return *got.Deal
	}

	if open := read(); open.Currency != "CHF" {
		t.Fatalf("an unmasked reader's deal currency = %q, want CHF", open.Currency)
	}
	masked := read(principal.FieldMask{Object: "deal", Field: "currency", Condition: principal.MaskAlways})
	if masked.Currency != "" {
		t.Errorf("a currency-masked reader's deal currency = %q, want none", masked.Currency)
	}
}
