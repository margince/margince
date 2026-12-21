// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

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

// A reply on a hidden thread is hidden too, but carries no hider: the hider may
// not be able to read it, so it must not show them its subject.
func TestAReplyOnAHiddenThreadCarriesNoHiderAndLeaksNoSubject(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.hider()
	first := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t1', subject = 'visible to the hider' WHERE id = $1`, first)

	if _, err := e.store.HideMailThread(ctx, "hide-t1", "newsletter"); err != nil {
		t.Fatalf("hiding the thread: %v", err)
	}
	reply := e.seed(t, capturedRow{kind: "email", audience: "participants"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t1', subject = 'private to its participants' WHERE id = $1`, reply)
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		return inheritHiddenThread(ctx, tx, ids.ActivityID{UUID: reply}, LogActivityInput{Kind: "email", ThreadKey: "hide-t1"})
	}); err != nil {
		t.Fatalf("inheriting the hidden thread: %v", err)
	}

	if hidden, byHider := e.hiddenAt(t, reply); !hidden || byHider {
		t.Errorf("reply hidden=%v hiddenByHider=%v, want hidden with no hider", hidden, byHider)
	}
	threads, err := e.store.ListHiddenMail(ctx, "", 10)
	if err != nil || len(threads) != 1 {
		t.Fatalf("hidden list = %v, %v, want one thread", threads, err)
	}
	if threads[0].Subject == nil || *threads[0].Subject != "visible to the hider" {
		t.Errorf("hidden list subject = %v, want only the hider's own message subject", threads[0].Subject)
	}

	if _, err := e.store.RestoreMailThread(ctx, "hide-t1"); err != nil {
		t.Fatalf("restoring: %v", err)
	}
	for _, id := range []ids.UUID{first, reply} {
		if hidden, _ := e.hiddenAt(t, id); hidden {
			t.Errorf("message %s is still hidden after the restore", id)
		}
	}
}
