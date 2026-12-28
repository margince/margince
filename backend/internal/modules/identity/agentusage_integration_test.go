// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/platform/agentvolume"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAgentUsageListsEachUserWithALivePassport(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "agent-usage")
	rep := e.seat(t, "rep", "rep")
	// Only a member who has signed in can mint a passport.
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE app_user SET status = 'active' WHERE id = $1`, rep.UserID); err != nil {
		t.Fatal(err)
	}
	first, second := e.mintOwnPassport(t, e.admin, []string{"read"}), e.mintOwnPassport(t, e.admin, []string{"read"})
	revoked := e.mintOwnPassport(t, rep, []string{"read"})
	if err := e.svc.RevokePassport(e.wsCtx(rep), rep, revoked); err != nil {
		t.Fatalf("revoking: %v", err)
	}

	// A bootstrap admin owes a password rotation, and authentication refuses
	// the passports of one who does; this admin has rotated.
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE app_user SET must_change_password = false WHERE id = $1`, e.admin.UserID); err != nil {
		t.Fatal(err)
	}

	holders, err := e.svc.AgentUsageHolders(e.wsCtx(e.admin), e.admin)
	if err != nil {
		t.Fatalf("listing agent usage: %v", err)
	}

	if len(holders) != 1 || holders[0].UserID != e.admin.UserID.UUID {
		t.Fatalf("listed %+v, want only the admin: the rep's one passport is revoked", holders)
	}
	want := map[string]bool{
		agentvolume.SubjectOf(first.UUID, ids.UUID{}): true, agentvolume.SubjectOf(second.UUID, ids.UUID{}): true,
	}
	if got := holders[0].Subjects; len(got) != 2 || !want[got[0]] || !want[got[1]] {
		t.Errorf("the admin's subjects are %v, want both live passports", got)
	}
}
