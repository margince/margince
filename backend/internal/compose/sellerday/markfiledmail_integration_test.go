// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package sellerday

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

// A mail of the reader's filed on a noted deal carries the note. It does so
// even when newer activity on that deal fills a deal fact's whole history.
func TestAMailFarBackOnANotedDealCarriesItsNote(t *testing.T) {
	t.Parallel()
	testdb.New(t)
	ctx := context.Background()
	owner, err := pgx.Connect(ctx, testdb.For(t).OwnerDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(context.Background()); err != nil {
			t.Errorf("closing owner connection: %v", err)
		}
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := owner.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seeding: %v", err)
		}
	}
	now := clocktest.Now(t)
	rep, pipeline, stage := ids.NewV7(), ids.NewV7(), ids.NewV7()
	exec(`INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Rep')`, rep, "rep-"+rep.String()+"@notes.test")
	exec(`INSERT INTO pipeline (id, name) VALUES ($1, $2)`, pipeline, "Pipeline "+pipeline.String())
	exec(`INSERT INTO stage (id, pipeline_id, name, "position") VALUES ($1, $2, 'Qualified', 1)`, stage, pipeline)
	deal := func() ids.UUID {
		id := ids.NewV7()
		exec(`INSERT INTO deal (id, name, status, owner_id, pipeline_id, stage_id, source, captured_by)
			VALUES ($1, 'A deal', 'open', $2, $3, $4, 'manual', 'system')`, id, rep, pipeline, stage)
		return id
	}
	mail := func(at time.Time, on ...ids.UUID) ids.UUID {
		id := ids.NewV7()
		exec(`INSERT INTO activity (id, kind, direction, subject, occurred_at, source, captured_by)
			VALUES ($1, 'email', 'outbound', 'The offer', $2, 'seed', 'system')`, id, at)
		for _, d := range on {
			exec(`INSERT INTO activity_link (id, activity_id, entity_type, deal_id) VALUES ($1, $2, 'deal', $3)`, ids.NewV7(), id, d)
		}
		return id
	}
	marked, other, plain := deal(), deal(), deal()
	old := mail(now.AddDate(0, 0, -40), marked)
	both := mail(now.AddDate(0, 0, -39), other, marked)
	unmarked := mail(now.AddDate(0, 0, -38), plain)
	for i := range historyDepth + 5 {
		mail(now.Add(-time.Duration(i+1)*time.Hour), marked)
	}
	noted := []dealNote{{marked, "; first"}, {other, "; second"}}
	tx, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, err := markFiledMail(reader(rep), tx, noted, []ids.UUID{old, both, unmarked}, now)
	if rollback := tx.Rollback(ctx); err != nil || rollback != nil {
		t.Fatalf("reading filed mail: %v, rolling back: %v", err, rollback)
	}
	if got[old.String()] != "; first" || got[both.String()] != "; first" || got[unmarked.String()] != "" {
		t.Errorf("marks = %v; want the old mail and the mail on both deals to carry the first note, the other none", got)
	}
}

func reader(seat ids.UUID) context.Context {
	grants := map[string]principal.ObjectGrant{}
	for _, object := range []string{"activity", "contact", "deal", "company", "lead"} {
		grants[object] = principal.ObjectGrant{Read: true}
	}
	ctx := principal.WithCorrelationID(context.Background(), ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + seat.String(), UserID: seat,
		Permissions: principal.Permissions{Objects: grants, RowScope: principal.RowScopeAll},
	})
}
