// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A reviewed page activates and hides the threads it names, and a restore
// brings them back.
func TestActivatingAReviewedPageHidesAndRestoresItsThreads(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := principal.WithActor(e.hider(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.user.String(), UserID: e.user, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"},
			Objects:  map[string]principal.ObjectGrant{"activity": {Read: true, Update: true}, "data_task": {Read: true, Update: true}},
			RowScope: principal.RowScopeAll,
		},
	})
	msg := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'bulk-t1' WHERE id = $1`, msg)
	e.ownedBy(t, msg, e.user)

	for _, restore := range []bool{false, true} {
		sel := MailHideSelect{ThreadKeys: []string{"bulk-t1"}}
		threads, digest, err := e.store.PreviewMailHide(ctx, restore, sel, "", MailHidePageMax)
		if err != nil || len(threads) != 1 {
			t.Fatalf("preview (restore=%v): %d threads, %v", restore, len(threads), err)
		}
		out, err := e.store.ActivateMailHide(ctx, restore, MailHideScopeThread, []string{"bulk-t1"}, digest, "")
		if err != nil || len(out.Changed) != 1 {
			t.Fatalf("activate (restore=%v): %d changed, %v", restore, len(out.Changed), err)
		}
		if hidden, _ := e.hiddenAt(t, msg); hidden == restore {
			t.Errorf("after activating restore=%v the message hidden=%v", restore, hidden)
		}
	}
}
