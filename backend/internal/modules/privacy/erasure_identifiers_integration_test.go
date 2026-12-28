// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package privacy

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// seedLivePreferenceTokens mints one live preference link for each of the contact's addresses.
func seedLivePreferenceTokens(t *testing.T, env *sarIdentifierEnv) {
	t.Helper()
	tag, err := env.owner.Exec(context.Background(), `INSERT INTO preference_token (contact_id, contact_email_id, token, expires_at)
		SELECT contact_id, id, 'tok-' || id, now() + interval '1 day' FROM contact_email WHERE contact_id = $1`, env.contact)
	if err != nil {
		t.Fatal(err)
	}
	if tag.RowsAffected() != 2 {
		t.Fatalf("seeded %d preference links, want two", tag.RowsAffected())
	}
}

func countRows(t *testing.T, env *sarIdentifierEnv, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := env.owner.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestErasureCompletesForASubjectWithAPreferenceLinkPerAddress(t *testing.T) {
	t.Parallel()
	env := setupSARIdentifiers(t)
	seedLivePreferenceTokens(t, env)

	if err := NewEraser(env.db).EraseContact(env.ctx, env.contact.UUID, "request"); err != nil {
		t.Fatalf("erasing: %v", err)
	}

	if n := countRows(t, env, `SELECT count(*) FROM preference_token`); n != 0 {
		t.Errorf("%d preference links survive the erasure, want none", n)
	}
	if n := countRows(t, env, `SELECT count(*) FROM contact_email WHERE contact_id = $1`, env.contact); n != 0 {
		t.Errorf("%d addresses survive the erasure, want none", n)
	}
}

func TestAnonymizationKeepsOneLiveLinkForASubjectWithALinkPerAddress(t *testing.T) {
	t.Parallel()
	env := setupSARIdentifiers(t)
	seedLivePreferenceTokens(t, env)

	if err := env.db.Tx(env.ctx, func(tx pgx.Tx) error {
		return anonymizeContactRecord(env.ctx, tx, env.contact.UUID, &Eraser{})
	}); err != nil {
		t.Fatalf("anonymizing: %v", err)
	}

	if n := countRows(t, env, `SELECT count(*) FROM preference_token WHERE revoked_at IS NULL`); n != 1 {
		t.Errorf("%d live preference links, want one", n)
	}
	if n := countRows(t, env, `SELECT count(*) FROM preference_token WHERE revoked_reason = 'rotated'`); n != 1 {
		t.Errorf("%d rotated preference links, want one", n)
	}
}

func TestErasureDestroysOnlyOriginalsNamingTheWholeAddress(t *testing.T) {
	t.Parallel()
	env := setupSARIdentifiers(t)
	ctx := context.Background()
	address := ident(env.contact, liveEmail)
	seed := func(key, body string) {
		mustExec(ctx, t, env.owner, `INSERT INTO raw_capture (source_system, source_id, payload)
			VALUES ('email', $1, jsonb_build_object('body', $2::text))`, key+address, body)
	}
	seed("exact-", "From: <"+address+">")
	seed("newline-", "Hi,\n"+address+"\nwrote")
	seed("longer-local-", "From: jo"+address)
	seed("longer-domain-", "From: "+address+".au")

	if err := NewEraser(env.db).EraseContact(env.ctx, env.contact.UUID, "request"); err != nil {
		t.Fatalf("erasing: %v", err)
	}

	for key, want := range map[string]int{"exact-": 0, "newline-": 0, "longer-local-": 1, "longer-domain-": 1} {
		if n := countRows(t, env, `SELECT count(*) FROM raw_capture WHERE source_id = $1`, key+address); n != want {
			t.Errorf("%soriginal: %d rows after erasure, want %d", key, n, want)
		}
	}
}

func TestErasureKeepsAnOriginalUnderALegalHold(t *testing.T) {
	t.Parallel()
	env := setupSARIdentifiers(t)
	ctx := context.Background()
	address := ident(env.contact, liveEmail)
	held, free := ids.NewV7(), ids.NewV7()
	company, activity := ids.NewV7(), ids.NewV7()
	for _, original := range []ids.UUID{held, free} {
		mustExec(ctx, t, env.owner, `INSERT INTO raw_capture (id, source_system, source_id, payload)
			VALUES ($1::uuid, 'email', $1::uuid::text, jsonb_build_object('from', $2::text))`, original, address)
	}
	mustExec(ctx, t, env.owner, `INSERT INTO company (id, display_name, legal_hold, source, captured_by)
		VALUES ($1, 'Held Co', true, 'manual', 'system:test')`, company)
	mustExec(ctx, t, env.owner, `INSERT INTO activity (id, kind, direction, occurred_at, source, captured_by, raw_capture_id)
		VALUES ($1, 'note', 'inbound', now(), 'manual', 'system:test', $2)`, activity, held)
	mustExec(ctx, t, env.owner, `INSERT INTO activity_link (activity_id, entity_type, company_id) VALUES ($1, 'company', $2)`, activity, company)

	if err := NewEraser(env.db).EraseContact(env.ctx, env.contact.UUID, "request"); err != nil {
		t.Fatalf("erasing: %v", err)
	}

	for original, want := range map[ids.UUID]int{held: 1, free: 0} {
		if n := countRows(t, env, `SELECT count(*) FROM raw_capture WHERE id = $1`, original); n != want {
			t.Errorf("original %s: %d rows after erasure, want %d", original, n, want)
		}
	}
}
