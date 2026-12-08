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

func TestErasingAGuestTakesBackTheBookingNoticeThatNamesThem(t *testing.T) {
	t.Parallel()
	takesBackTheNoticeNaming(t, func(env *sarIdentifierEnv, tx pgx.Tx) error {
		return retractNoticesNaming(env.ctx, tx, env.contact.UUID, nil, "erasure test", causeContactErasure)
	})
}

func TestAnonymizingAGuestTakesBackTheBookingNoticeThatNamesThem(t *testing.T) {
	t.Parallel()
	takesBackTheNoticeNaming(t, func(env *sarIdentifierEnv, tx pgx.Tx) error {
		return anonymizeContactRecord(env.ctx, tx, env.contact.UUID, &Eraser{})
	})
}

func takesBackTheNoticeNaming(t *testing.T, act func(*sarIdentifierEnv, pgx.Tx) error) {
	t.Helper()
	env := setupSARIdentifiers(t)
	ctx := context.Background()
	host, named, other := ids.NewV7(), ids.NewV7(), ids.NewV7()
	mustExec(ctx, t, env.owner, `INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Host')`, host, "host-"+host.String()+"@sar.test")
	for id, target := range map[ids.UUID]ids.UUID{named: env.contact.UUID, other: ids.NewV7()} {
		mustExec(ctx, t, env.owner, `INSERT INTO notice (id, recipient_user_id, kind, subject, body, captured_by, target_type, target_id)
 VALUES ($1, $2, 'booking_made', 'Sara Subject booked “Intro” with you', 'It starts soon.', 'system:test', 'contact', $3)`, id, host, target)
	}

	if err := env.db.Tx(env.ctx, func(tx pgx.Tx) error { return act(env, tx) }); err != nil {
		t.Fatal(err)
	}

	var subject, body string
	var target *ids.UUID
	var retracted bool
	if err := env.owner.QueryRow(ctx, `SELECT subject, body, target_id, retracted_at IS NOT NULL FROM notice WHERE id = $1`, named).
		Scan(&subject, &body, &target, &retracted); err != nil {
		t.Fatal(err)
	}
	if subject != "Erased" || body != "" || target != nil || !retracted {
		t.Fatalf("the erased guest's notice kept subject %q, body %q, target %v (retracted %v)", subject, body, target, retracted)
	}
	if err := env.owner.QueryRow(ctx, `SELECT subject FROM notice WHERE id = $1`, other).Scan(&subject); err != nil {
		t.Fatal(err)
	}
	if subject == "Erased" {
		t.Fatal("a notice about another record was erased with the subject")
	}
}
