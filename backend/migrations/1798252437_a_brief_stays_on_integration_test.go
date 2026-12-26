// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	"github.com/margince/margince/backend/migrations"
)

// Each member allowed the Morning brief before the update. What the update makes
// of it depends on how their passport stands and who ended it.
func TestTheUpdateKeepsOnlyWhatItsMemberStillWants(t *testing.T) {
	t.Parallel()
	ownerDSN, _ := dsns(t)
	conn := connect(t, ownerDSN)
	resetSchema(t, conn)
	ctx := context.Background()
	core, err := migrations.Core()
	if err != nil {
		t.Fatal(err)
	}
	through := namespaceThroughVersion(t, core, "1798252437")
	before := dbmigrate.Namespace{Name: core.Name, Migrations: through.Migrations[:len(through.Migrations)-1]}
	if _, err := dbmigrate.Up(ctx, conn, before); err != nil {
		t.Fatalf("up to the migration before: %v", err)
	}
	seed := func(member, status, revoked, expires string) (user, passport string) {
		t.Helper()
		if err := conn.QueryRow(ctx, `INSERT INTO app_user (email, display_name, status) VALUES ($1||'@fable.test', $1, $2) RETURNING id::text`, member, status).Scan(&user); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRow(ctx, `
			INSERT INTO passport (on_behalf_of, granted_by, scopes, token_hash, created_at, expires_at, revoked_at)
			VALUES ($1::uuid, $1::uuid, ARRAY['read','write'], md5($1::text)||md5($1::text), now()-interval '20 days', now()+$2::interval, now()+$3::interval) RETURNING id::text`,
			user, expires, textOrNull(revoked)).Scan(&passport); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, `INSERT INTO agent_standing_grant (user_id, agent_spec, state, passport_id) VALUES ($1::uuid, 'morning_brief', 'granted', $2::uuid)`, user, passport); err != nil {
			t.Fatal(err)
		}
		return user, passport
	}
	audit := func(actor, action, entity, id, after string) {
		t.Helper()
		if _, err := conn.Exec(ctx, `INSERT INTO audit_log (actor_type, actor_id, action, entity_type, entity_id, after) VALUES ('human', $1, $2, $3, $4::uuid, $5::jsonb)`,
			actor, action, entity, id, textOrNull(after)); err != nil {
			t.Fatal(err)
		}
	}

	signedIn, _ := seed("signed-in", "active", "", "10 days")
	if _, err := conn.Exec(ctx, `INSERT INTO session (user_id, token_hash, idle_expires_at, expires_at) VALUES ($1::uuid, md5($1::text)||md5($1::text), now()+interval '14 days', now()+interval '25 days')`, signedIn); err != nil {
		t.Fatal(err)
	}
	seed("signed-out", "active", "", "10 days")
	seed("new-password", "active", "-5 days", "10 days")
	own, ownPassport := seed("own-no", "active", "-5 days", "10 days")
	audit("human:"+own, "archive", "passport", ownPassport, "")
	_, adminEnded := seed("admin-ended", "active", "-5 days", "10 days")
	audit("human:someone-else", "archive", "passport", adminEnded, "")
	seed("left", "deactivated", "-5 days", "10 days")
	returned, _ := seed("returned", "active", "-5 days", "10 days")
	audit("human:someone-else", "update", "user", returned, `{"status":"deactivated"}`)

	if _, err := dbmigrate.Up(ctx, conn, through); err != nil {
		t.Fatalf("migrating up: %v", err)
	}
	for member, want := range map[string]string{
		"signed-in":    "granted, 32 days",
		"signed-out":   "granted, 10 days",
		"new-password": "granted, starts at the next sign-in",
		"own-no":       "declined",
		"admin-ended":  "granted, stopped",
		"left":         "declined",
		"returned":     "granted, stopped",
	} {
		if got := scalar(t, conn, `
			SELECT g.state || CASE WHEN p.id IS NULL THEN ''
			         WHEN p.revoked_with_credentials THEN ', starts at the next sign-in'
			         WHEN p.revoked_at IS NOT NULL THEN ', stopped'
			         ELSE ', ' || round(extract(epoch FROM p.expires_at-now())/86400)::text || ' days' END
			  FROM agent_standing_grant g JOIN app_user u ON u.id=g.user_id LEFT JOIN passport p ON p.id=g.passport_id
			 WHERE u.email='`+member+`@fable.test'`); got != want {
			t.Errorf("%s: %s, want %s", member, got, want)
		}
	}
	if got := scalar(t, conn, `SELECT count(*)::text FROM audit_log WHERE actor_id='migration' AND entity_type='agent_standing_grant'`); got != "2" {
		t.Errorf("the ledger names %s answers the update ended, want 2", got)
	}
	if _, err := dbmigrate.Down(ctx, conn, through, 1); err != nil {
		t.Fatalf("rolling back: %v", err)
	}
}

func textOrNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
