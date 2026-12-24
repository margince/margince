// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (e *factsEnv) seedInThread(t *testing.T, row capturedRow, thread string, importers ...ids.UUID) ids.UUID {
	t.Helper()
	id := e.seed(t, row)
	e.exec(t, `UPDATE activity SET thread_key = $2 WHERE id = $1`, id, thread)
	for _, importer := range importers {
		e.ownedBy(t, id, importer)
	}
	return id
}

func TestJoinedMailIsHiddenOnlyWhereTheSeatImportedIt(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.hider()
	colleague := ids.NewV7()
	e.exec(t, `INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Colleague')`, colleague, "rep-"+colleague.String()+"@facts.test")
	e.seedInThread(t, capturedRow{kind: "email"}, "join-hidden", e.user)
	if _, err := e.store.HideMailThread(ctx, "join-hidden", ""); err != nil {
		t.Fatal(err)
	}
	mine := e.seedInThread(t, capturedRow{kind: "email"}, "join-visible", e.user)
	untouched := map[string]ids.UUID{
		"mail only a colleague imported": e.seedInThread(t, capturedRow{kind: "email"}, "join-visible", colleague),
		"archived mail":                  e.seedInThread(t, capturedRow{kind: "email", archived: true}, "join-visible", e.user),
		"a note":                         e.seedInThread(t, capturedRow{kind: "note"}, "join-visible", e.user),
		"mail outside the merge":         e.seedInThread(t, capturedRow{kind: "email"}, "join-other", e.user),
	}

	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		return HideJoinedMailTx(ctx, tx, e.user, []string{"join-hidden", "join-visible"}, "join-hidden")
	}); err != nil {
		t.Fatal(err)
	}

	if hidden, byHider := e.hiddenAt(t, mine); !hidden || byHider {
		t.Errorf("the seat's own mail hidden=%v byHider=%v, want hidden with no hider", hidden, byHider)
	}
	for name, id := range untouched {
		if hidden, _ := e.hiddenAt(t, id); hidden {
			t.Errorf("%s was hidden", name)
		}
	}
}

func TestAColleaguesHiddenMailHidesNothingOfThisSeat(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.hider()
	theirs := e.seedInThread(t, capturedRow{kind: "email"}, "join-theirs")
	e.exec(t, `UPDATE activity SET hidden_at = now(), hidden_by = $2 WHERE id = $1`, theirs, ids.NewV7())
	mine := e.seedInThread(t, capturedRow{kind: "email"}, "join-mine", e.user)

	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		return HideJoinedMailTx(ctx, tx, e.user, []string{"join-mine", "join-theirs"}, "join-mine")
	}); err != nil {
		t.Fatal(err)
	}

	if hidden, _ := e.hiddenAt(t, mine); hidden {
		t.Error("a hide of mail this seat neither hid nor imported reached the seat's own mail")
	}
}

func TestALoggedReplyStaysShownBesideTheSeatsVisibleProtectedMail(t *testing.T) {
	t.Parallel()
	for name, protected := range map[string]bool{"protected mail is visible": true, "no mail is protected": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := setupFacts(t)
			ctx := e.hider()
			hidden := e.seedInThread(t, capturedRow{kind: "email"}, "logged", e.user)
			e.exec(t, `UPDATE activity SET hidden_at = now(), hidden_by = $2 WHERE id = $1`, hidden, e.user)
			visible := e.seedInThread(t, capturedRow{kind: "email"}, "logged", e.user)
			if protected {
				e.exec(t, `UPDATE activity SET counterparty_email = 'boss@customer.example' WHERE id = $1`, visible)
				e.exec(t, `INSERT INTO capture_sender_override (user_id, address, decision) VALUES ($1, 'boss@customer.example', 'business')`, e.user)
			}
			reply := e.seedInThread(t, capturedRow{kind: "email"}, "logged")

			if err := e.store.tx(ctx, func(tx pgx.Tx) error {
				return inheritHiddenThread(ctx, tx, ids.ActivityID{UUID: reply}, LogActivityInput{Kind: "email", ThreadKey: "logged"})
			}); err != nil {
				t.Fatal(err)
			}

			if got, _ := e.hiddenAt(t, reply); got == protected {
				t.Errorf("the logged reply is hidden = %v, want %v", got, !protected)
			}
		})
	}
}
