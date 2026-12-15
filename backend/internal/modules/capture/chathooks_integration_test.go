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
// colleague: open audience, live row, and no verdict held or still pending on
// the burst.
func TestAChatHookSeesTextOnlyWhereTheWorkspaceMayRead(t *testing.T) {
	t.Parallel()
	ctx, pool := meetingTenureEnv(t)
	for _, c := range []struct {
		name     string
		audience string
		extra    string
		verdict  string
		want     string
	}{
		{"an open live message", "workspace", "", "", "hello"},
		{"a message held to its participants", "participants", "", "", ""},
		{"a restricted message", "workspace", ", archived_at = now(), restricted_at = now(), restricted_reason = 'litigation hold', restricted_until = now() + interval '1 day'", "", ""},
		{"an archived message", "workspace", ", archived_at = now()", "", ""},
		{"a burst judged personal and held", "workspace", "", VerdictHeld, ""},
		{"a burst whose verdict is pending", "workspace", "", VerdictPending, ""},
		{"a burst cleared", "workspace", "", VerdictCleared, "hello"},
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
				var got string
				err := tx.QueryRow(ctx, chatTextSQL(), mail, 2000, audienceWorkspace, VerdictPending, VerdictHeld, VerdictHeldByOwner).Scan(&got)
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
