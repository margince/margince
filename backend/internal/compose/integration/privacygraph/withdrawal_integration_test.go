// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package privacygraph

import (
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// unfoldedTotal is a count no fold of the seeded meetings can produce, so an
// edge that still holds it was not refolded.
const unfoldedTotal = 99

// withdrawal is one colleague with two meetings with one contact and one with
// another. The bystander's edge is marked to show whether a fold touched it.
type withdrawal struct {
	*integration.Env
	erased, subject, bystander ids.UUID
}

func setupWithdrawal(t *testing.T) withdrawal {
	t.Helper()
	w := withdrawal{Env: integration.Setup(t)}
	w.subject, w.bystander = w.SeedContact(t, "Met twice", nil), w.SeedContact(t, "Met elsewhere", nil)
	w.erased = w.meet(t, w.subject, 15)
	w.fold(t, w.erased, w.meet(t, w.subject, 16), w.meet(t, w.bystander, 17))
	w.WsExec(t, `UPDATE graph_interaction_edge SET count_total = $2 WHERE contact_id = $1`, w.bystander, unfoldedTotal)
	return w
}

func (w withdrawal) meet(t *testing.T, contact ids.UUID, day int) ids.UUID {
	t.Helper()
	host := ids.From[ids.UserKind](w.AdminUser)
	meeting, _, err := w.Activities.LogActivity(w.Admin(), activities.LogActivityInput{
		Kind: "meeting", Subject: new("Review"), Body: new("Agreed next steps"), Source: "manual",
		OccurredAt: new(time.Date(2020, 7, day, 12, 0, 0, 0, time.UTC)), MeetingStatus: new("held"), HostUserID: &host,
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	})
	if err != nil {
		t.Fatalf("logging a meeting: %v", err)
	}
	return ids.UUID(meeting.Id)
}

func (w withdrawal) fold(t *testing.T, meetings ...ids.UUID) {
	t.Helper()
	if err := w.DB().Tx(w.Admin(), func(tx pgx.Tx) error {
		return search.RecomputeEdgesForActivities(w.Admin(), tx, meetings)
	}); err != nil {
		t.Fatalf("folding the meetings: %v", err)
	}
}

func (w withdrawal) purge(t *testing.T) {
	t.Helper()
	service := compose.NewRetentionServiceFor(w.DB(), nil, slog.New(slog.DiscardHandler))
	if n, err := service.PurgeActivities(w.Admin(), []ids.UUID{w.erased}, privacy.PurgeMailboxDeletion); err != nil || n != 1 {
		t.Fatalf("the purge destroyed %d activities, err=%v; want 1", n, err)
	}
}

// total is what the colleague's edge to a contact counts, 0 without an edge.
func (w withdrawal) total(t *testing.T, contact ids.UUID) int {
	t.Helper()
	return countGraphRows(t, w.Env, `SELECT coalesce(sum(count_total), 0)::int FROM graph_interaction_edge WHERE contact_id=@contact`,
		pgx.NamedArgs{"contact": contact})
}

func (w withdrawal) wantOnlyTheSubjectRefolded(t *testing.T) {
	t.Helper()
	if got := w.total(t, w.subject); got != 1 {
		t.Errorf("the contact on the activity counts %d meetings, want the 1 that is left", got)
	}
	if got := w.total(t, w.bystander); got != unfoldedTotal {
		t.Errorf("a contact who is not on the activity was refolded to %d", got)
	}
}

// Erasing one activity costs the pairs on it, however many other contacts the
// colleague knows.
func TestErasingAnActivityRefoldsOnlyThePairsOnIt(t *testing.T) {
	t.Parallel()
	w := setupWithdrawal(t)
	w.purge(t)
	w.wantOnlyTheSubjectRefolded(t)
}

// The consumer repeats the correction as narrowly, for one event and a batch.
func TestTheErasureEventRefoldsOnlyThePairsOnTheActivity(t *testing.T) {
	t.Parallel()
	for name, deliver := range map[string]func(*search.GraphEdgeGen, withdrawal, events.Envelope) error{
		"one event": func(g *search.GraphEdgeGen, w withdrawal, env events.Envelope) error {
			return g.HandleEvent(w.Admin(), env)
		},
		"a batch": func(g *search.GraphEdgeGen, w withdrawal, env events.Envelope) error {
			return g.HandleBatch(w.Admin(), []events.Envelope{env, env})
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := setupWithdrawal(t)
			w.WsExec(t, `UPDATE activity SET archived_at = now() WHERE id = $1`, w.erased)
			env := events.Envelope{Type: "retention.applied", Entity: events.EntityRef{Type: "activity", ID: w.erased}}
			if err := deliver(search.NewGraphEdgeGen(search.NewStore(w.DB())), w, env); err != nil {
				t.Fatalf("delivering the erasure event: %v", err)
			}
			w.wantOnlyTheSubjectRefolded(t)
		})
	}
}

// Erasing cancels the activity's unpublished events. One can be the only word
// that it moved to another contact, so the contact it left is corrected too.
func TestErasingAMovedActivityCorrectsTheContactItLeft(t *testing.T) {
	t.Parallel()
	w := setupWithdrawal(t)
	joined := w.SeedContact(t, "Moved to", nil)
	if _, err := w.Activities.RelinkActivity(w.Admin(), ids.From[ids.ActivityKind](w.erased),
		activities.RelinkActivityInput{EntityType: "contact", EntityID: joined, ReplaceExistingOfType: true}); err != nil {
		t.Fatalf("moving the meeting: %v", err)
	}
	if got := w.total(t, w.subject); got != 2 {
		t.Fatalf("the contact the meeting left counts %d before its event is delivered, want the stale 2", got)
	}

	w.purge(t)

	if got := w.total(t, w.subject); got != 1 {
		t.Errorf("the contact the meeting left counts %d meetings, want the 1 that is left", got)
	}
}
