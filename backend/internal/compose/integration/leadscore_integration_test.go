// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Behavioral lead-score recompute (formulas-and-rules §3): an activity
// LINKED TO A LEAD re-runs the weighted-signal formula through the
// SYSTEM workflow lane — always on, no automation instance behind it —
// exactly once per event, and an activity with no lead link moves
// nothing.

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/automation"
	"github.com/margince/margince/backend/internal/platform/database"
	kevents "github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestLeadScoreRecomputesFromLinkedActivities(t *testing.T) {
	t.Parallel()
	e := setupTeams(t)
	engine := compose.NewWorkflowEngine(e.DB())
	ctx := e.AsFullUser()

	// A working lead with a decision-maker title from a high-intent
	// origin: fit = 15 + 20 = 35. Inserted with score 0 so the
	// recompute demonstrably rebuilds fit AND behavior.
	leadID := e.SeedID(t, `INSERT INTO lead (id, full_name, email, title, status, source, origin, score, captured_by)
	                     VALUES ($1, 'Vera VP', 'vera@buyer.example', 'VP Sales', 'contacted', 'inbound', 'website', 0, 'human:x')`)

	// An inbound email linked to the lead is one-way evidence.
	subject := "Re: your offer"
	direction := "inbound"
	occurred := time.Now().UTC().Add(-1 * time.Minute)
	store := activities.NewStore(e.DB())
	reply, _, err := store.LogActivity(ctx, activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &direction, OccurredAt: &occurred,
		// A reply scores only when its sender is the lead.
		CounterpartyEmail: "vera@buyer.example",
		Links:             []activities.ActivityLinkInput{{EntityType: "lead", EntityID: leadID}},
		Source:            "manual",
	})
	if err != nil {
		t.Fatalf("logging the lead-linked reply: %v", err)
	}

	eventID := ids.NewV7()
	dispatchActivityCaptured(t, engine, e.WS, eventID, ids.UUID(reply.Id))
	// A message in only one direction cannot establish an exchange.
	if got := currentLeadScore(t, e, leadID); got != 39 {
		t.Fatalf("score after reply = %d, want 39 (one-way message)", got)
	}

	// Redelivery of the SAME event applies nothing twice: one run row,
	// score unchanged, exactly one audited score update.
	dispatchActivityCaptured(t, engine, e.WS, eventID, ids.UUID(reply.Id))
	assertRecomputeRanExactlyOnce(t, e)

	out := "outbound"
	sent, _, err := store.LogActivity(ctx, activities.LogActivityInput{
		Kind: "email", Subject: &subject, Direction: &out, OccurredAt: &occurred, CounterpartyEmail: "vera@buyer.example",
		Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: leadID}}, Source: "manual",
	})
	if err != nil {
		t.Fatal(err)
	}
	dispatchActivityCaptured(t, engine, e.WS, ids.NewV7(), ids.UUID(sent.Id))
	if got := currentLeadScore(t, e, leadID); got != 49 {
		t.Fatalf("two-way exchange = %d, want 49", got)
	}

	// Attendance alone does not establish commercial intent.
	meetingSubject := "Demo"
	meetingAt := time.Now().UTC().Add(-30 * time.Second)
	meeting, _, err := store.LogActivity(ctx, activities.LogActivityInput{
		Kind: "meeting", Subject: &meetingSubject, OccurredAt: &meetingAt,
		Links:  []activities.ActivityLinkInput{{EntityType: "lead", EntityID: leadID}},
		Source: "manual",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Owner.Exec(context.Background(),
		`UPDATE activity SET meeting_status = 'held' WHERE id = $1`, ids.UUID(meeting.Id)); err != nil {
		t.Fatal(err)
	}
	dispatchActivityCaptured(t, engine, e.WS, ids.NewV7(), ids.UUID(meeting.Id))
	if got := currentLeadScore(t, e, leadID); got != 59 {
		t.Fatalf("score after held meeting = %d, want 59", got)
	}

	// An activity with NO lead link changes nothing.
	noteSubject := "internal note"
	note, _, err := store.LogActivity(ctx, activities.LogActivityInput{
		Kind: "note", Subject: &noteSubject, Source: "manual",
	})
	if err != nil {
		t.Fatal(err)
	}
	dispatchActivityCaptured(t, engine, e.WS, ids.NewV7(), ids.UUID(note.Id))
	if got := currentLeadScore(t, e, leadID); got != 59 {
		t.Fatalf("unlinked activity moved the score to %d", got)
	}

	// The recompute emitted the catalog's lead.updated with the score delta.
	var events int
	if err := e.Owner.QueryRow(context.Background(),
		`SELECT count(*) FROM event_outbox WHERE envelope->>'type' = 'lead.updated'
		   AND envelope->'payload'->'changed_fields'->'delta' ? 'score'`).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 3 {
		t.Fatalf("lead.updated score events = %d, want 3 (inbound, exchange, meeting)", events)
	}
}

// dispatchActivityCaptured hands one activity.captured envelope to the
// system workflow lane, the way the relay would deliver it.
func dispatchActivityCaptured(t *testing.T, engine *automation.WorkflowEngine, ws ids.UUID, eventID, activityID ids.UUID) {
	t.Helper()
	if err := engine.HandleEvent(context.Background(), kevents.Envelope{
		EventID: eventID, Type: "activity.captured",
		OccurredAt: time.Now().UTC(),
		Entity:     kevents.EntityRef{Type: "activity", ID: activityID},
	}); err != nil {
		t.Fatal(err)
	}
}

// currentLeadScore reads the lead's score through the owner connection.
func currentLeadScore(t *testing.T, e *teamEnv, leadID ids.UUID) int {
	t.Helper()
	var score int
	if err := e.Owner.QueryRow(context.Background(),
		`SELECT score FROM lead WHERE id = $1`, leadID).Scan(&score); err != nil {
		t.Fatal(err)
	}
	return score
}

// assertRecomputeRanExactlyOnce checks a redelivered event applied
// nothing twice: one workflow run row and exactly one audited lead
// score update.
func assertRecomputeRanExactlyOnce(t *testing.T, e *teamEnv) {
	t.Helper()
	var runs, audits int
	err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(context.Background(),
			`SELECT count(*) FROM workflow_run WHERE handler = 'recompute_lead_score'`).Scan(&runs); err != nil {
			return err
		}
		// Only the SCORE audits: the status ladder's own handler also reads
		// this reply (contacted → engaged) and audits that move.
		return tx.QueryRow(context.Background(),
			`SELECT count(*) FROM audit_log WHERE entity_type = 'lead' AND action = 'update' AND after ? 'score'`).Scan(&audits)
	})
	if err != nil {
		t.Fatal(err)
	}
	if runs != 1 || audits != 1 {
		t.Fatalf("redelivery reran the recompute: %d runs, %d lead audits, want 1/1", runs, audits)
	}
}
