// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package webforms

import (
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
)

// A notice shows a shortened message, and the visitor's post always lands.
func TestALongMessageIsShortenedInTheNoticeAndLandsWhole(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	message := strings.Repeat("Please call me about forty seats. ", 60)
	f.post(t, "vera@visitor.example", message)
	line := one(t, f.mia)
	if line.Body == nil || !strings.Contains(*line.Body, "Please call me about forty seats. Please") || !strings.HasSuffix(*line.Body, "…") {
		t.Fatalf("the notice reads %v, want the start of the message", line.Body)
	}
	lead, _, _ := f.lead(t, "vera@visitor.example")
	var kept bool
	if err := f.admin.Owner.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM activity a JOIN activity_link l ON l.activity_id = a.id
		WHERE l.lead_id = $1 AND a.body LIKE '%' || $2 || '%')`, lead, strings.TrimSpace(message)).Scan(&kept); err != nil || !kept {
		t.Fatalf("the lead does not hold the whole message: %v", err)
	}
}

// The team answered but gave the lead to nobody, so a new post is offered again.
func TestAnAnsweredLeadNobodyHasIsOfferedAgainWhenItWritesAgain(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	f.post(t, "vera@visitor.example", "Please call me")
	lead, _, _ := f.lead(t, "vera@visitor.example")
	if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE lead SET first_response_at = now() WHERE id = $1`, lead); err != nil {
		t.Fatal(err)
	}
	f.wantListed(t, "answered", lead, map[*apptest.AppEnv]bool{f.mia: false})
	f.post(t, "vera@visitor.example", "One more question")
	f.wantListed(t, "wrote again", lead, map[*apptest.AppEnv]bool{f.mia: true, f.tom: true})
}

// A change of a member takes the lock on roles before the member's row. So an
// assignment that waits for that lock may hold no row yet.
func TestHandingOutALeadWaitsForRolesBeforeItLocksARow(t *testing.T) {
	t.Parallel()
	for door, handOut := range map[string]func(t *testing.T, seat *apptest.AppEnv, lead string, version int64, owner string) int{
		"one lead": assign,
		"a batch": func(t *testing.T, seat *apptest.AppEnv, lead string, version int64, owner string) int {
			return seat.Call(t, "POST", "/v1/bulk/execute", map[string]any{
				"record_type": "lead", "verb": "reassign_owner", "owner_id": owner,
				"items": []map[string]any{{"id": lead, "version": version}},
			}, nil, nil)
		},
	} {
		t.Run(door, func(t *testing.T) {
			t.Parallel()
			f := setupClaimTeam(t)
			_, rita := f.rita(t)
			f.post(t, "vera@visitor.example", "Please call me")
			lead, version, _ := f.lead(t, "vera@visitor.example")
			change, err := f.admin.Owner.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := change.Exec(t.Context(), `SELECT pg_advisory_xact_lock(hashtext('margince:authz')::bigint)`); err != nil {
				t.Fatal(err)
			}
			answered := make(chan int, 1)
			go func() { answered <- handOut(t, f.mia, lead, version, rita) }()
			waitUntilBlockedBy(t, change)
			for table, row := range map[string]string{"lead": lead, "app_user": rita} {
				if _, err := change.Exec(t.Context(), `SELECT id FROM `+table+` WHERE id = $1 FOR UPDATE NOWAIT`, row); err != nil {
					t.Fatalf("the waiting assignment holds the %s: %v", table, err)
				}
			}
			if err := change.Rollback(t.Context()); err != nil {
				t.Fatal(err)
			}
			if status := <-answered; status != http.StatusOK {
				t.Fatalf("the assignment ends with %d", status)
			}
			if _, _, owner := f.lead(t, "vera@visitor.example"); owner == nil || *owner != rita {
				t.Fatalf("owner = %v, want the colleague", owner)
			}
		})
	}
}

// waitUntilBlockedBy returns once another backend waits for a lock on roles that
// this very transaction holds. Tests beside it have waiters of their own.
func waitUntilBlockedBy(t *testing.T, holder pgx.Tx) {
	t.Helper()
	for range 10_000 {
		var waiting bool
		if err := holder.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM pg_locks
			WHERE locktype = 'advisory' AND NOT granted AND pg_backend_pid() = ANY (pg_blocking_pids(pid)))`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
	}
	t.Fatal("the assignment never waited for the lock on roles")
}
