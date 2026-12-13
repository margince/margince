// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// An out-of-office reply with a return day moves the next planned call attempt
// to that day, and nothing else. A bounce flagging the address is held by
// integration/bouncestop_integration_test.go.

import (
	"context"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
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

func dueOf(t *testing.T, id ids.UUID) (time.Time, bool) {
	t.Helper()
	var at time.Time
	var hasTime bool
	if err := integration.OwnerConn(t).QueryRow(context.Background(),
		`SELECT due_at, due_has_time FROM activity WHERE id = $1`, id).Scan(&at, &hasTime); err != nil {
		t.Fatal(err)
	}
	return at, hasTime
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
	tomorrow := clocktest.Now(t).UTC().Add(24 * time.Hour).Truncate(time.Hour)
	back := clocktest.Now(t).UTC().AddDate(0, 0, 14).Truncate(24 * time.Hour)
	integration.SeedIDRow(t, integration.OwnerConn(t), `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by, direction, source_id, counterparty_email)
		VALUES ($1, 'email', 'Hello', now(), 'manual', 'human:x', 'outbound', 'sent1@myco.test', 'mira@buyer.example')`)
	planned := seedAttempt(t, e, ids.UUID(mira.Id), tomorrow, true)
	late := seedAttempt(t, e, ids.UUID(mira.Id), back.Add(48*time.Hour), true)
	plain := seedAttempt(t, e, ids.UUID(mira.Id), tomorrow, false)
	others := seedAttempt(t, e, ids.UUID(other.Id), tomorrow, true)

	sink := newBounceSink(e.Pool, nil)
	report := connector.AutoReplyReport{
		From: "Mira@Buyer.example", SentAt: clocktest.Now(t).UTC(), ReturnsOn: back, Answers: []string{"forged@nowhere"},
	}
	if err := sink.RecordAutoReply(connectorOf(e), report); err != nil {
		t.Fatal(err)
	}
	if at, _ := dueOf(t, planned); !at.Equal(tomorrow) {
		t.Fatalf("a reply answering no mail we sent moved the attempt to %v", at)
	}
	readOnly := e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
		RoleKeys: []string{"viewer"}, RowScope: principal.RowScopeTeam,
		Objects: map[string]principal.ObjectGrant{"activity": {Read: true}},
	})
	report.Answers = []string{"sent1@myco.test"}
	if err := sink.RecordAutoReply(readOnly, report); err != nil {
		t.Fatalf("a seat that cannot write failed the capture: %v", err)
	}
	if at, _ := dueOf(t, planned); !at.Equal(tomorrow) {
		t.Fatalf("a seat that cannot write moved the attempt to %v", at)
	}
	if err := sink.RecordAutoReply(connectorOf(e), report); err != nil {
		t.Fatalf("recording the out-of-office reply: %v", err)
	}

	due := func(id ids.UUID) (time.Time, bool) { return dueOf(t, id) }
	if subject := e.WsScalar(t, `SELECT subject FROM activity WHERE id = $1`, planned); !strings.Contains(subject, "Out of office until") {
		t.Fatalf("the moved attempt says nothing of why: %q", subject)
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
	if n := e.WsCount(t, `SELECT count(*) FROM activity WHERE kind IN ('email','message') AND direction = 'inbound'`); n != 0 {
		t.Fatalf("the out-of-office reply left %d mail rows on the timeline", n)
	}
}

func TestAVersionConflictOnTheMoveDoesNotFailTheCaptureOrStopTheOthers(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	mira, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{
		FullName: "Mira Buyer", Source: "manual",
		Emails: []contacts.ContactEmailInput{{Email: miraAddress, EmailType: "work", IsPrimary: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	soon := clocktest.Now(t).UTC().Add(24 * time.Hour).Truncate(time.Hour)
	back := clocktest.Now(t).UTC().AddDate(0, 0, 14).Truncate(24 * time.Hour)
	owner := integration.OwnerConn(t)
	integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by, direction, source_id, counterparty_email)
		VALUES ($1, 'email', 'Hello', now(), 'manual', 'human:x', 'outbound', 'sent2@myco.test', 'mira@buyer.example')`)
	first := seedAttempt(t, e, ids.UUID(mira.Id), soon, true)
	second := seedAttempt(t, e, ids.UUID(mira.Id), soon.Add(time.Hour), true)
	third := seedAttempt(t, e, ids.UUID(mira.Id), soon.Add(2*time.Hour), true)
	for _, ddl := range []string{
		`CREATE FUNCTION bump_the_second() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN UPDATE activity SET version = version + 1 WHERE id = '` + second.String() + `'; RETURN NEW; END $$`,
		`CREATE TRIGGER bump_the_second AFTER UPDATE ON activity FOR EACH ROW WHEN (NEW.id = '` + first.String() + `') EXECUTE FUNCTION bump_the_second()`,
	} {
		if _, err := owner.Exec(context.Background(), ddl); err != nil {
			t.Fatal(err)
		}
	}
	report := connector.AutoReplyReport{From: miraAddress, SentAt: clocktest.Now(t).UTC(), ReturnsOn: back, Answers: []string{"sent2@myco.test"}}
	if err := newBounceSink(e.Pool, nil).RecordAutoReply(connectorOf(e), report); err != nil {
		t.Fatalf("a version conflict on one attempt failed the capture: %v", err)
	}
	if at, _ := dueOf(t, first); !at.Equal(back) {
		t.Errorf("the first attempt is due %v, want the return day", at)
	}
	if at, _ := dueOf(t, second); !at.Equal(soon.Add(time.Hour)) {
		t.Errorf("the attempt with the version conflict moved to %v", at)
	}
	if at, _ := dueOf(t, third); !at.Equal(back) {
		t.Errorf("the attempt after the conflict is due %v, want the return day", at)
	}
}
