// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestOvernightEvidenceSurvivesLegacyKeys(t *testing.T) {
	t.Parallel()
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
				if move := row.FollowUpMove; !want && move != nil && (move.Basis != nil || move.ActivityId != nil) {
					t.Fatal("withheld source still supplied a conversation")
				}
			}
			owner := func(id ids.UUID) {
				t.Helper()
				e.WsExec(t, `UPDATE deal SET owner_id=@owner WHERE id=@deal`, pgx.NamedArgs{"owner": id, "deal": deal})
			}
			done := func(value bool) {
				t.Helper()
				e.WsExec(t, `UPDATE activity SET is_done=@done,done_at=CASE WHEN @done THEN now() END WHERE id=@task`, pgx.NamedArgs{"done": value, "task": task})
			}
			read(true)
			link := pgx.NamedArgs{"event": event, "deal": deal}
			e.WsExec(t, `UPDATE activity SET audience='participants' WHERE id=@event`, pgx.NamedArgs{"event": event})
			read(false)
			e.WsExec(t, `UPDATE activity SET audience='workspace' WHERE id=@event`, pgx.NamedArgs{"event": event})
			read(true)
			e.WsExec(t, `UPDATE activity_link SET deal_relevance='unrelated',relevance_source='human' WHERE activity_id=@event AND deal_id=@deal`, link)
			read(false)
			e.WsExec(t, `UPDATE activity_link SET deal_relevance=NULL,relevance_source=NULL WHERE activity_id=@event AND deal_id=@deal`, link)
			owner(e.Rep2)
			read(false)
			colleague := e.As(e.Rep2, []ids.UUID{e.Team1}, reconcilePerms)
			cited, err := e.Activities.GetActivity(colleague, ids.From[ids.ActivityKind](task), storekit.LiveOnly)
			if err != nil || cited.SourceActivityId == nil || ids.UUID(*cited.SourceActivityId) != event {
				t.Fatalf("readable historical citation missing: %v", err)
			}
			done(true)
			read(true)
			done(false)
			e.WsExec(t, `UPDATE activity SET source_activity_id=NULL WHERE id=@task`, pgx.NamedArgs{"task": task})
			read(false)
			owner(e.Rep1)
			read(true)
			open, _, err := e.Activities.ListOpenTasks(reader, activities.ListOpenTasksInput{AssigneeID: &e.Rep1})
			if err != nil || len(open) != 1 || open[0].SourceActivityID == nil || *open[0].SourceActivityID != event {
				t.Fatalf("seller day lost the task source: %+v, %v", open, err)
			}
			found, err := e.Activities.FollowUpPromises(reader, []ids.UUID{event})
			if err != nil || len(found) != 1 || found[0].ID != task || !found[0].Review {
				t.Fatalf("legacy review beyond the cut: %v, %v", found, err)
			}
			e.WsExec(t, `UPDATE activity SET archived_at=now() WHERE id=@event`, pgx.NamedArgs{"event": event})
			read(false)
		})
	}
}

func TestOvernightEvidenceArchivedBeforeApproval(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Archived call", e.pipeline, e.open, &e.Rep1)
	event := e.seedInteraction(t, deal, "call", "Discovery", 1)
	approval, _ := e.stageLegacyFollowUp(t, deal, event)
	e.WsExec(t, `UPDATE activity SET archived_at=now() WHERE id=@event`, pgx.NamedArgs{"event": event})
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, reconcilePerms)
	if _, err := e.svc.Decide(reader, approval, true, nil); err != nil {
		t.Fatal(err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM activity WHERE source_id=@key AND source_activity_id IS NULL AND assignee_id=@holder`, pgx.NamedArgs{"key": approval.String(), "holder": e.Rep1}); n != 1 {
		t.Fatalf("got %d assigned reviews without inaccessible evidence", n)
	}
}
