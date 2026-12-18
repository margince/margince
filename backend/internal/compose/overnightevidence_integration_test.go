// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestOvernightEvidenceSurvivesLegacyKeys(t *testing.T) {
	for _, path := range []string{"direct", "approval"} {
		t.Run(path, func(t *testing.T) {
			e := setupReconcile(t)
			deal := e.SeedDeal(t, "Proposal", e.pipeline, e.open, &e.Rep1)
			kind := "email"
			if path == "approval" {
				kind = "call"
			}
			event := e.seedInteraction(t, deal, kind, "Proposal", 1)
			reader := e.As(e.Rep1, []ids.UUID{e.Team1}, reconcilePerms)
			if path == "approval" {
				approval, _ := e.stageLegacyFollowUp(t, deal, event)
				if _, err := e.svc.Decide(reader, approval, true, nil); err != nil {
					t.Fatal(err)
				}
			} else if err := e.reconcile(); err != nil {
				t.Fatal(err)
			}
			var task ids.UUID
			if err := e.owner.QueryRow(t.Context(), `SELECT id FROM activity WHERE source_activity_id=@event AND source_system='overnight-reconcile'`, pgx.NamedArgs{"event": event}).Scan(&task); err != nil {
				t.Fatal(err)
			}
			read := func(want bool) {
				t.Helper()
				row, err := e.Activities.GetActivity(reader, ids.From[ids.ActivityKind](task), storekit.LiveOnly)
				if err != nil {
					t.Fatal(err)
				}
				if want && (row.SourceActivityId == nil || ids.UUID(*row.SourceActivityId) != event) || !want && row.SourceActivityId != nil {
					t.Fatalf("source %v, expected evidence visible %t", row.SourceActivityId, want)
				}
			}
			read(true)
			if _, err := e.owner.Exec(t.Context(), `UPDATE activity SET source_activity_id=NULL WHERE id=@task`, pgx.NamedArgs{"task": task}); err != nil {
				t.Fatal(err)
			}
			read(true)
			found, err := e.Activities.FollowUpPromises(reader, []ids.UUID{event})
			if err != nil || len(found) != 1 || found[0].ID != task || !found[0].Review {
				t.Fatalf("legacy review beyond the cut: %v, %v", found, err)
			}
			if _, err := e.owner.Exec(t.Context(), `UPDATE activity SET archived_at=now() WHERE id=@event`, pgx.NamedArgs{"event": event}); err != nil {
				t.Fatal(err)
			}
			read(false)
		})
	}
}

func TestOvernightEvidenceArchivedBeforeApproval(t *testing.T) {
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Archived call", e.pipeline, e.open, &e.Rep1)
	event := e.seedInteraction(t, deal, "call", "Discovery", 1)
	approval, _ := e.stageLegacyFollowUp(t, deal, event)
	if _, err := e.owner.Exec(t.Context(), `UPDATE activity SET archived_at=now() WHERE id=@event`, pgx.NamedArgs{"event": event}); err != nil {
		t.Fatal(err)
	}
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, reconcilePerms)
	if _, err := e.svc.Decide(reader, approval, true, nil); err != nil {
		t.Fatal(err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM activity WHERE source_id=@key AND source_activity_id IS NULL AND assignee_id=@holder`, pgx.NamedArgs{"key": approval.String(), "holder": e.Rep1}); n != 1 {
		t.Fatalf("got %d assigned reviews without inaccessible evidence", n)
	}
}
