// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

// A chat hook reads the stored text only where core would show it to every
// colleague. That needs an open audience, a live row and no verdict that holds
// the thread or burst or still waits on it.
func TestAChatHookSeesTextOnlyWhereTheWorkspaceMayRead(t *testing.T) {
	t.Parallel()
	ctx, pool := meetingTenureEnv(t)
	for _, c := range []struct {
		name     string
		audience string
		extra    string
		verdict  string
		want     string
		// thread holds the thread key itself, as a mail thread's verdict does.
		thread string
		// restrictedContact is a participant whose processing is restricted.
		restrictedContact bool
	}{
		{"an open live message", "workspace", "", "", "hello", "", false},
		{"a message held to its participants", "participants", "", "", "", "", false},
		{"a restricted message", "workspace", ", archived_at = now(), restricted_at = now(), restricted_reason = 'litigation hold', restricted_until = now() + interval '1 day'", "", "", "", false},
		{"an archived message", "workspace", ", archived_at = now()", "", "", "", false},
		{"a burst judged personal and held", "workspace", "", VerdictHeld, "", "", false},
		{"a burst whose verdict is pending", "workspace", "", VerdictPending, "", "", false},
		{"a burst judged unsure", "workspace", "", VerdictUnsure, "", "", false},
		{"a burst cleared", "workspace", "", VerdictCleared, "hello", "", false},
		{"a thread held by its seat", "workspace", "", "", "", VerdictHeld, false},
		{"a thread still pending", "workspace", "", "", "", VerdictPending, false},
		{"a restricted contact took part", "workspace", "", "", "", "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
				seat, mail, burst := ids.NewV7(), ids.NewV7(), ids.NewV7()
				if _, err := tx.Exec(ctx, `INSERT INTO app_user (id, email, display_name, status)
					VALUES ($1, $2, 'Seat', 'active')`, seat, seat.String()+"@seat.example"); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO activity (id, kind, subject, body, direction, source_system, source_id, source,
					                      captured_by, thread_key)
					VALUES ($1, 'email', 's', 'hello', 'inbound', 'gmail', $2, 'gmail:'||$2, 'connector:gmail', $2)`,
					mail, "hook-"+mail.String()); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE activity SET audience = $2`+c.extra+` WHERE id = $1`, mail, c.audience); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `INSERT INTO capture_import (activity_id, user_id, burst_id) VALUES ($1, $2, $3)`, mail, seat, burst); err != nil {
					return err
				}
				if c.verdict != "" {
					if _, err := tx.Exec(ctx, `
						INSERT INTO capture_thread_verdict (thread_key, user_id, status, kind, seen_addresses)
						VALUES ($1, $2, $3, 'personal', ARRAY[]::text[])`, threadverdict.BurstKey(burst.String()), seat, c.verdict); err != nil {
						return err
					}
				}
				if c.thread != "" {
					if _, err := tx.Exec(ctx, `
						INSERT INTO capture_thread_verdict (thread_key, user_id, status, kind, seen_addresses)
						VALUES ('hook-'||$1::text, $2, $3, 'personal', ARRAY[]::text[])`, mail, seat, c.thread); err != nil {
						return err
					}
				}
				if c.restrictedContact {
					var contact ids.UUID
					if err := tx.QueryRow(ctx, `
						INSERT INTO contact (full_name, visibility, source, captured_by)
						VALUES ('Alice Demo', 'workspace', 'manual', 'human:test') RETURNING id`).Scan(&contact); err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `INSERT INTO activity_participant (activity_id, contact_id, role) VALUES ($1, $2, 'from')`, mail, contact); err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `
						INSERT INTO communication_suppression (contact_id, kind, source, captured_by, decided_by_level)
						VALUES ($1, 'processing_restriction', 'test', 'human:test', 'subject')`, contact); err != nil {
						return err
					}
				}
				var got string
				err := tx.QueryRow(ctx, chatTextSQL(), mail, 2000, audienceWorkspace).Scan(&got)
				if err != nil && err != pgx.ErrNoRows {
					return err
				}
				if got != c.want {
					t.Errorf("text = %q, want %q", got, c.want)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
