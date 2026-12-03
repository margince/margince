// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

import (
	"context"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestContentEditAdmitsTaskWorkOnlyForContentEdits(t *testing.T) {
	content := ContentEdit(context.Background(), false, nil)
	cases := []struct {
		name      string
		edit      context.Context
		wantAdmit bool
	}{
		{"a content edit is admitted", content, true},
		{"setting the owner is not", ContentEdit(context.Background(), true, nil), false},
		{"setting the owner on a reused content context is not", ContentEdit(content, true, nil), false},
		{"clearing the owner on a reused content context is not", ContentEdit(content, false, []string{"owner_id"}), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := taskWorkAdmitted(tc.edit); got != tc.wantAdmit {
				t.Fatalf("taskWorkAdmitted = %v, want %v", got, tc.wantAdmit)
			}
		})
	}
}

// giver is a full-seat human whose role updates every record type a task names.
func giver(scope principal.RowScope) principal.Principal {
	g := human(scope)
	g.SeatType = principal.SeatFull
	g.Permissions.Objects = map[string]principal.ObjectGrant{}
	for table := range taskLinkColumns {
		g.Permissions.Objects[table] = principal.ObjectGrant{Read: true, Update: true}
	}
	return g
}

// An all-scope giver changes every row, yet sees a contact kept private to a
// colleague only through a share. They pass on adding to it only when that
// share is a write share, as EnsureAttachTarget asks of them.
func TestAGiverPassesOnAddingToAPrivateContactOnlyThroughAWriteShare(t *testing.T) {
	for _, scope := range []principal.RowScope{principal.RowScopeAll, principal.RowScopeTeam} {
		got := giverAttachAuthority(giver(scope), tableContact, "t", func(any) int { return 1 })
		if !strings.Contains(got, "t.visibility") || !strings.Contains(got, "rg.access = 'write'") {
			t.Errorf("a %s-scope giver passes on adding to a private contact without a write share:\n%s", scope, got)
		}
	}
}

// An edit asks only the giver's write authority, as EnsureWritable asks theirs;
// seeing the row stays the assignee's own question.
func TestAGiverPassesOnEditsWithoutTheAttachNarrowing(t *testing.T) {
	if got := giverAuthority(giver(principal.RowScopeAll), tableContact, "t", func(any) int { return 1 }); got != truePredicate {
		t.Errorf("an all-scope giver's contact edit authority is narrowed: %s", got)
	}
	if got := giverAuthority(giver(principal.RowScopeTeam), tableContact, "t", func(any) int { return 1 }); strings.Contains(got, "t.visibility") {
		t.Errorf("a team-scope giver's contact edit authority carries the attach narrowing:\n%s", got)
	}
}

// A table no capture privacy narrows leaves an all-scope giver unnarrowed.
func TestAnAllScopeGiverPassesOnEveryDeal(t *testing.T) {
	if got := giverAttachAuthority(giver(principal.RowScopeAll), tableDeal, "t", func(any) int { return 1 }); got != truePredicate {
		t.Errorf("an all-scope giver's deal authority is narrowed: %s", got)
	}
}
