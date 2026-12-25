// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type inheritCase struct {
	tx     pgx.Tx
	thread string
}

func (c inheritCase) exec(ctx context.Context, t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := c.tx.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("seeding: %v", err)
	}
}

func (c inheritCase) mail(ctx context.Context, t *testing.T, from string, by importer) ids.ActivityID {
	t.Helper()
	id := ids.NewV7()
	c.exec(ctx, t, `INSERT INTO activity (id, kind, subject, body, direction, source_system, source_id, source, captured_by, counterparty_email, thread_key)
		VALUES ($1, 'email', 'Offer', 'Text', 'inbound', 'gmail', $2, 'gmail:'||$2, 'connector:gmail', $3, $4)`, id, id.String(), from, c.thread)
	c.exec(ctx, t, `INSERT INTO capture_import (activity_id, `+by.column+`, imported_at) VALUES ($1, $2, now() - interval '1 hour')`, id, by.id)
	return ids.From[ids.ActivityKind](id)
}

// Protected mail keeps a reply shown only for the importer that holds it, and a
// shared mailbox is an importer of its own.
func TestAReplyStaysShownOnlyBesideProtectedMailOfTheSameImporter(t *testing.T) {
	t.Parallel()
	ctx, pool := meetingTenureEnv(t)
	for name, tc := range map[string]struct {
		shared, protectedIsTheirs, created bool
		fromBoss, filed                    bool
	}{
		"a new mail, own protected mail":                     {created: true},
		"a new mail, a colleague's protected mail":           {created: true, protectedIsTheirs: true},
		"a first import, own protected mail":                 {},
		"a first import, a colleague's protected mail":       {protectedIsTheirs: true},
		"a shared mailbox, its own protected mail":           {shared: true, created: true},
		"a shared mailbox, protected mail of a seat":         {shared: true, created: true, protectedIsTheirs: true},
		"a shared mailbox's first import, its own protected": {shared: true},
		"a first import, itself from a business sender":      {protectedIsTheirs: true, fromBoss: true},
		"a first import, itself filed by a colleague":        {protectedIsTheirs: true, filed: true},
	} {
		t.Run(name, func(t *testing.T) {
			if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
				c := inheritCase{tx: tx, thread: "inherit-" + ids.NewV7().String()}
				seat, colleague, connection := ids.NewV7(), ids.NewV7(), ids.NewV7()
				for _, user := range []ids.UUID{seat, colleague} {
					c.exec(ctx, t, `INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Seat')`, user, user.String()+"@seat.example")
				}
				mine, as := seatImporter(seat), principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalConnector, ID: "connector:gmail", UserID: seat})
				if tc.shared {
					team := ids.NewV7()
					c.exec(ctx, t, `INSERT INTO team (id, name) VALUES ($1, $2)`, team, "Team "+team.String())
					c.exec(ctx, t, `INSERT INTO capture_connection (id, provider, status, account_label, reader_team_id, mail_posture)
						VALUES ($1, 'gmail', 'connected', $2, $3, 'shared')`, connection, connection.String()+"@team.example", team)
					mine, as = mailboxImporter(connection), withSharedMailbox(principal.WithActor(ctx, sharedMailboxPrincipal("gmail")), connection)
				}
				holder := mine
				if tc.protectedIsTheirs {
					holder = seatImporter(colleague)
				}
				boss := "boss-" + seat.String() + "@counterparty.example"
				c.exec(ctx, t, `INSERT INTO capture_sender_override (user_id, address, decision) VALUES ($1, $2, 'business')`, colleague, boss)
				hidden := c.mail(ctx, t, "news@counterparty.example", mine)
				c.exec(ctx, t, `UPDATE activity SET hidden_at = now() WHERE id = $1`, hidden)
				c.mail(ctx, t, boss, holder)
				from := "news@counterparty.example"
				if tc.fromBoss {
					from = boss
				}
				reply := c.mail(ctx, t, from, mine)
				c.exec(ctx, t, `UPDATE capture_import SET imported_at = now() WHERE activity_id = $1`, reply)
				if tc.filed {
					c.exec(ctx, t, `INSERT INTO audit_log (actor_type, actor_id, action, entity_type, entity_id) VALUES ('human', $1, 'activity_relink', 'activity', $2)`,
						"human:"+colleague.String(), reply)
				}

				if err := inheritHiddenThread(as, tx, reply, tc.created); err != nil {
					return err
				}

				var got bool
				if err := tx.QueryRow(ctx, `SELECT hidden_at IS NOT NULL FROM activity WHERE id = $1`, reply).Scan(&got); err != nil {
					return err
				}
				if want := tc.protectedIsTheirs && !tc.filed; got != want {
					t.Errorf("the reply is hidden = %v, want %v", got, want)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
