// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (e *factsEnv) hider() context.Context {
	ctx := principal.WithCorrelationID(context.Background(), ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.user.String(), UserID: e.user, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects:  map[string]principal.ObjectGrant{"activity": {Read: true, Update: true}},
			RowScope: principal.RowScopeAll,
		},
	})
}

func (e *factsEnv) hiddenAt(t *testing.T, id ids.UUID) (hidden, byHider bool) {
	t.Helper()
	if err := e.owner.QueryRow(context.Background(),
		`SELECT hidden_at IS NOT NULL, hidden_by IS NOT NULL FROM activity WHERE id = $1`, id).Scan(&hidden, &byHider); err != nil {
		t.Fatal(err)
	}
	return hidden, byHider
}

func (e *factsEnv) ownedBy(t *testing.T, id, seat ids.UUID) {
	t.Helper()
	e.exec(t, `INSERT INTO capture_import (activity_id, user_id, posture_at_import) VALUES ($1, $2, 'shared')`, id, seat)
}

// Only the owner of the mailbox hides or restores a thread. A reply on it is
// hidden too but carries no hider. A colleague who owns another copy of the
// thread key can neither see its subject nor restore it.
func TestOnlyTheMailboxOwnerChangesAThreadAndAReplyCarriesNoHider(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.hider()
	first := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t1', subject = 'visible to the owner' WHERE id = $1`, first)
	stranger := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t1' WHERE id = $1`, stranger)
	e.ownedBy(t, first, e.user)

	if _, err := e.store.HideMailThread(ctx, "hide-t1", "newsletter"); err != nil {
		t.Fatalf("the owner hiding the thread: %v", err)
	}
	if hidden, _ := e.hiddenAt(t, stranger); hidden {
		t.Error("a message another mailbox owns was hidden by a colleague")
	}
	reply := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t1' WHERE id = $1`, reply)
	e.ownedBy(t, reply, e.user)
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		return inheritHiddenThread(ctx, tx, ids.ActivityID{UUID: reply}, LogActivityInput{Kind: "email", ThreadKey: "hide-t1"})
	}); err != nil {
		t.Fatalf("inheriting the hidden thread: %v", err)
	}
	if hidden, byHider := e.hiddenAt(t, reply); !hidden || byHider {
		t.Errorf("reply hidden=%v hiddenByHider=%v, want hidden with no hider", hidden, byHider)
	}

	if _, err := e.store.RestoreMailThread(ctx, "hide-t1"); err != nil {
		t.Fatalf("the owner restoring: %v", err)
	}
	for _, id := range []ids.UUID{first, reply} {
		if hidden, _ := e.hiddenAt(t, id); hidden {
			t.Errorf("message %s is still hidden after the restore", id)
		}
	}
}

// A reader who owns none of a thread cannot hide it.
func TestAColleagueWhoOwnsNoMessageOfAThreadCannotHideIt(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	first := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t2' WHERE id = $1`, first)

	if _, err := e.store.HideMailThread(e.hider(), "hide-t2", ""); err == nil {
		t.Fatal("a colleague who owns no message of the thread hid it for the team")
	}
	if hidden, _ := e.hiddenAt(t, first); hidden {
		t.Error("the thread was hidden")
	}
}

// Hiding mail never takes it out of the availability retention relies on.
func TestHiddenMailStaysReachableByARetentionGate(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	id := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t3', hidden_at = now() WHERE id = $1`, id)
	var reachable bool
	if err := e.owner.QueryRow(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM activity a WHERE a.id = $1 AND `+auth.ActivityAvailableClause("a")+`)`, id).Scan(&reachable); err != nil {
		t.Fatal(err)
	}
	if !reachable {
		t.Error("a hidden message is outside the availability retention and erasure use")
	}
}

// A restricted message on a hidden thread is out of reach of its owner.
// Its thread cannot be restored through it, and its subject is never listed.
func TestARestrictedMessageOnAHiddenThreadIsNeitherListedNorRestored(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.hider()
	id := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `INSERT INTO activity_retention_evidence (activity_id, basis, qualified_at, decided_by_name, reason)
		VALUES ($1, 'controller_pin', now(), 'Controller', 'statutory retention under test')`, id)
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t4', subject = 'held for retention', hidden_at = now(), hidden_by = $2,
		       archived_at = now(), restricted_at = now(), restricted_reason = 'statutory retention',
		       restricted_until = now() + interval '1 year', retention_class = 'commercial_correspondence', retention_class_at = now()
		 WHERE id = $1`, id, e.user)
	e.ownedBy(t, id, e.user)

	if threads, err := e.store.ListHiddenMail(ctx, "", 10); err != nil || len(threads) != 0 {
		t.Fatalf("hidden list = %v, %v, want nothing", threads, err)
	}
	if _, err := e.store.RestoreMailThread(ctx, "hide-t4"); err == nil {
		t.Fatal("the owner restored a restricted message")
	}
}

// A list that adds hidden mail marks each hidden message, and a restored one
// loses its mark.
func TestAListWithHiddenMailMarksOnlyTheHiddenMessages(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.hider()
	hidden := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t5' WHERE id = $1`, hidden)
	e.ownedBy(t, hidden, e.user)
	visible := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t6' WHERE id = $1`, visible)

	if _, err := e.store.HideMailThread(ctx, "hide-t5", "newsletter"); err != nil {
		t.Fatalf("the owner hiding the thread: %v", err)
	}
	marks := e.hiddenMarks(ctx, t)
	if mark, listed := marks[hidden]; !listed || mark == nil || !*mark {
		t.Errorf("hidden message listed=%v mail_hidden=%v, want listed and true", listed, mark)
	}
	if mark, listed := marks[visible]; !listed || mark != nil {
		t.Errorf("visible message listed=%v mail_hidden=%v, want listed and absent", listed, mark)
	}

	if _, err := e.store.RestoreMailThread(ctx, "hide-t5"); err != nil {
		t.Fatalf("the owner restoring: %v", err)
	}
	if mark, listed := e.hiddenMarks(ctx, t)[hidden]; !listed || mark != nil {
		t.Errorf("restored message listed=%v mail_hidden=%v, want listed and absent", listed, mark)
	}
}

// hiddenMarks is mail_hidden for each message on a list asked with hidden mail.
func (e *factsEnv) hiddenMarks(ctx context.Context, t *testing.T) map[ids.UUID]*bool {
	t.Helper()
	rows, _, err := e.store.ListActivities(ctx, ListActivitiesInput{IncludeHidden: true})
	if err != nil {
		t.Fatalf("listing with hidden mail: %v", err)
	}
	marks := make(map[ids.UUID]*bool, len(rows))
	for _, row := range rows {
		marks[ids.UUID(row.Id)] = row.MailHidden
	}
	return marks
}
