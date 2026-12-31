// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/search"
	kevents "github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The embedder gets a task's text only where it would get the mail the task quotes.
func TestATaskIsNotEmbeddedWhenItsMailMayNotBe(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		mail    string
		request bool
		want    int
	}{
		"open mail":                      {mail: `INSERT INTO activity (id, kind, body, occurred_at, source, captured_by) VALUES ($1, 'email', $2, now(), 'gmail', 'connector:gmail:x')`, want: 1},
		"held mail":                      {mail: `INSERT INTO activity (id, kind, body, occurred_at, source, captured_by, audience) VALUES ($1, 'email', $2, now(), 'gmail', 'connector:gmail:x', 'participants')`},
		"hidden mail":                    {mail: `INSERT INTO activity (id, kind, body, occurred_at, source, captured_by, hidden_at) VALUES ($1, 'email', $2, now(), 'gmail', 'connector:gmail:x', now())`},
		"archived mail behind a request": {request: true, mail: `INSERT INTO activity (id, kind, body, occurred_at, source, captured_by, archived_at) VALUES ($1, 'email', $2, now(), 'gmail', 'connector:gmail:x', now())`},
	} {
		t.Run(name, func(t *testing.T) {
			e := SetupSearch(t)
			ctx := context.Background()
			mail := e.SeedID(t, tc.mail, heldMailBody)
			task := e.SeedID(t, `INSERT INTO activity (id, kind, subject, body, occurred_at, source, captured_by, source_activity_id)
				VALUES ($1, 'task', 'Reply', $2, now(), 'manual', 'human:x', $3)`, heldMailBody, mail)
			if tc.request {
				if _, err := e.Owner.Exec(ctx, `UPDATE activity SET source_system='email_request', source_id=$2 WHERE id=$1`, task, mail.String()); err != nil {
					t.Fatal(err)
				}
			}
			embedder := ai.NewFakeClient()
			gen := search.NewEmbedGen(e.Store, fakeEmbedder(t, embedder))
			if err := gen.HandleEvent(ctx, kevents.Envelope{
				EventID: ids.NewV7(), Type: "activity.captured", Entity: kevents.EntityRef{Type: "activity", ID: task},
			}); err != nil {
				t.Fatal(err)
			}
			// A refused text can still leave no vector after it was sent.
			if calls := len(embedder.Calls()); calls != tc.want {
				t.Errorf("the embedder was asked %d times, want %d", calls, tc.want)
			}
			var vectors int
			if err := e.Owner.QueryRow(ctx, `SELECT count(*) FROM embedding WHERE entity_type='activity' AND entity_id=$1`, task).Scan(&vectors); err != nil {
				t.Fatal(err)
			}
			if vectors != tc.want {
				t.Errorf("the task has %d vectors, want %d", vectors, tc.want)
			}
		})
	}
}
