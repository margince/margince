// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// An out-of-office reply with a return day moves the next planned call attempt
// to that day, and nothing else. A bounce flagging the address is held by
// integration/bouncestop_integration_test.go.

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const miraAddress = "mira@buyer.example"

// seedAttempt files an open task for the contact that a call nobody answered planned.
func seedAttempt(t *testing.T, e *integration.Env, contact ids.UUID, due time.Time, unanswered bool) ids.UUID {
	t.Helper()
	owner := integration.OwnerConn(t)
	task := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, due_at, due_has_time, assignee_id, is_done, occurred_at, source, captured_by)
		VALUES ($1, 'task', 'Call again', '`+due.Format(time.RFC3339)+`', true, '`+e.Rep1.String()+`', false, now(), 'manual', 'human:x')`)
	integration.LinkActivity(t, owner, task, "contact", contact)
	if unanswered {
		call := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by, call_outcome, source_activity_id)
			VALUES ($1, 'call', 'Call: no answer', now(), 'manual', 'human:x', 'not_reached', '`+task.String()+`')`)
		integration.LinkActivity(t, owner, call, "contact", contact)
	}
	return task
}

func connectorOf(e *integration.Env) context.Context {
	return e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)
}

func TestAnOutOfOfficeReplyMovesThePlannedAttemptToTheReturnDay(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	mira, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{
		FullName: "Mira Buyer", Source: "manual",
		Emails: []contacts.ContactEmailInput{{Email: miraAddress, EmailType: "work", IsPrimary: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	other, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{FullName: "Other Buyer", Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	tomorrow := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Hour)
	back := time.Now().UTC().AddDate(0, 0, 14).Truncate(24 * time.Hour)
	planned := seedAttempt(t, e, ids.UUID(mira.Id), tomorrow, true)
	late := seedAttempt(t, e, ids.UUID(mira.Id), back.Add(48*time.Hour), true)
	plain := seedAttempt(t, e, ids.UUID(mira.Id), tomorrow, false)
	others := seedAttempt(t, e, ids.UUID(other.Id), tomorrow, true)

	sink := newBounceSink(e.Pool, nil)
	if err := sink.RecordAutoReply(connectorOf(e), connector.AutoReplyReport{
		From: "Mira@Buyer.example", SentAt: time.Now().UTC(), ReturnsOn: back,
	}); err != nil {
		t.Fatalf("recording the out-of-office reply: %v", err)
	}

	due := func(id ids.UUID) (time.Time, bool) {
		var at time.Time
		var hasTime bool
		if err := integration.OwnerConn(t).QueryRow(context.Background(),
			`SELECT due_at, due_has_time FROM activity WHERE id = $1`, id).Scan(&at, &hasTime); err != nil {
			t.Fatal(err)
		}
		return at, hasTime
	}
	if at, hasTime := due(planned); !at.Equal(back) || hasTime {
		t.Fatalf("the planned attempt is due %v (time of day %v), want the return day %v", at, hasTime, back)
	}
	if at, _ := due(late); !at.Equal(back.Add(48 * time.Hour)) {
		t.Fatalf("an attempt already after the return day moved to %v", at)
	}
	if at, _ := due(plain); !at.Equal(tomorrow) {
		t.Fatalf("a task no call attempt planned moved to %v", at)
	}
	if at, _ := due(others); !at.Equal(tomorrow) {
		t.Fatalf("another contact's attempt moved to %v", at)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM activity WHERE kind IN ('email','message')`); n != 0 {
		t.Fatalf("the out-of-office reply left %d mail rows on the timeline", n)
	}
}
