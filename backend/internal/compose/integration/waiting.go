// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ConfirmWaitingRequest marks a message as asking the reader for a reply.
func ConfirmWaitingRequest(t *testing.T, e *Env, id ids.UUID, at time.Time) {
	t.Helper()
	judge := principal.WithActor(e.Admin(), principal.Principal{Type: principal.PrincipalSystem, ID: "system:owed_verdict", Permissions: principal.Permissions{RowScope: principal.RowScopeAll}})
	if applied, err := e.Activities.SetOwedVerdict(judge, id, activities.OwedVerdictAsksUs, "test-rules", at); err != nil || !applied {
		t.Fatalf("confirming waiting request: applied=%t err=%v", applied, err)
	}
}

// SeedFollowUps writes a customer, a message the admin sent them and a
// meeting the admin held with them. Both are three days old and unanswered.
func SeedFollowUps(t *testing.T, e *Env) (sent, met ids.UUID) {
	t.Helper()
	sent, met = ids.NewV7(), ids.NewV7()
	contact, company := ids.NewV7(), ids.NewV7()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		ctx := context.Background()
		for _, stmt := range []struct {
			sql  string
			args []any
		}{
			{
				`INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Contact A', 'seed', 'system')`,
				[]any{contact},
			},
			{`INSERT INTO company (id, display_name, status, source, captured_by)
			  VALUES ($1, 'Company A', 'customer', 'seed', 'system')`, []any{company}},
			{`INSERT INTO relationship (kind, contact_id, company_id, source, captured_by)
			  VALUES ('employment', $1, $2, 'seed', 'system')`, []any{contact, company}},
			{`INSERT INTO activity (id, kind, direction, subject, body, occurred_at, thread_key, source, captured_by)
			  VALUES ($1, 'email', 'outbound', 'The proposal', 'Here it is.', now() - interval '3 days',
			          $2, 'seed', 'system')`, []any{sent, "thread-" + sent.String()}},
			{
				`INSERT INTO activity_participant (activity_id, role, user_id) VALUES ($1, 'from', $2)`,
				[]any{sent, e.AdminUser},
			},
			{
				`INSERT INTO activity (id, kind, subject, occurred_at, duration_seconds, meeting_status, host_user_id, source, captured_by)
			  VALUES ($1, 'meeting', 'Discovery workshop', now() - interval '3 days', 3600, 'held', $2, 'seed', 'system')`,
				[]any{met, e.AdminUser},
			},
			{
				`INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2), ($3, 'contact', $2)`,
				[]any{sent, contact, met},
			},
		} {
			if _, err := tx.Exec(ctx, stmt.sql, stmt.args...); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("seeding the follow-ups: %v", err)
	}
	return sent, met
}
