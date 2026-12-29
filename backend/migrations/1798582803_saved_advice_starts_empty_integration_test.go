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

// Advice saved before the access stamp cannot prove who may read it, and it may
// hang on a passport that a renewal ended. The upgrade empties it.
func TestAdviceWithoutAnAccessStampIsEmptiedOnUpgrade(t *testing.T) {
	t.Parallel()
	ownerDSN, _ := dsns(t)
	conn := connect(t, ownerDSN)
	resetSchema(t, conn)
	ctx := context.Background()

	core, err := migrations.CoreHistory()
	if err != nil {
		t.Fatalf("loading core: %v", err)
	}
	if _, err := dbmigrate.Up(ctx, conn, namespaceThroughVersion(t, core, "1798578513")); err != nil {
		t.Fatalf("up: %v", err)
	}
	reader := seedValue(t, conn, `INSERT INTO app_user (email, display_name) VALUES ('reader@advice.test', 'Reader') RETURNING id::text`)
	passport := seedValue(t, conn, `INSERT INTO passport (granted_by, on_behalf_of, scopes, token_hash, expires_at, revoked_at)
		VALUES ($1, $1, ARRAY['read'], repeat('ab', 32), now() + interval '1 day', now()) RETURNING id::text`, reader)
	advice := seedValue(t, conn, `INSERT INTO home_advice_revision (reader_id, passport_id, widget, subject_type, subject_id, purpose, source_id,
		revision, generation, schema_version, facts_key, ruleset, evidence, payload, judged_at, published_at, good_until, max_age_seconds)
		VALUES ($1, $2, 'deals', 'deal', uuidv7(), 'follow-up', uuidv7(), 1, 1, 2, 'f1', 'r1', '[]', '{"action":"Call the buyer"}',
		now(), now(), now() + interval '1 hour', 60) RETURNING id::text`, reader, passport)

	if _, err := dbmigrate.Up(ctx, conn, core); err != nil {
		t.Fatalf("migrating up: %v", err)
	}
	if left := seedValue(t, conn, `SELECT concat_ws('|', payload, facts_key, withdrawn_at IS NOT NULL, revision)
		FROM home_advice_revision WHERE id = $1`, advice); left != "{}||t|1" {
		t.Errorf("the saved advice reads %q after the upgrade, want an empty withdrawn revision", left)
	}
}
