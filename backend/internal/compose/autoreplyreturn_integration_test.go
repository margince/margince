// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// An out-of-office reply with a return day moves one planned call attempt.
// It is the next attempt of the seller who sent the answered mail. A
// bounce flagging the address is held by integration/bouncestop_integration_test.go.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const miraAddress = "mira@buyer.example"

// seedAttempt files an open task for the contact that a call nobody answered planned.
func seedAttempt(t *testing.T, e *integration.Env, assignee, contact ids.UUID, due time.Time, unanswered bool, links ...ids.UUID) ids.UUID {
	t.Helper()
	owner := integration.OwnerConn(t)
	task := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, due_at, due_has_time, assignee_id, is_done, occurred_at, source, captured_by)
		VALUES ($1, 'task', 'Call again', '`+due.Format(time.RFC3339)+`', true, '`+assignee.String()+`', false, now(), 'manual', 'human:x')`)
	integration.LinkActivity(t, owner, task, "contact", contact)
	for _, deal := range links {
		integration.LinkActivity(t, owner, task, "deal", deal)
	}
	if unanswered {
		call := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by, call_outcome, source_activity_id)
			VALUES ($1, 'call', 'Call: no answer', now(), 'manual', 'human:x', 'not_reached', '`+task.String()+`')`)
		integration.LinkActivity(t, owner, call, "contact", contact)
	}
	return task
}

// seedSentMail files a mail of ours that a seat sent to the address. It carries
// the Message-ID a reply would name, and is filed on the contact and the deals.
func seedSentMail(t *testing.T, sender ids.UUID, messageID, to string, contact ids.UUID, deals ...ids.UUID) ids.UUID {
	t.Helper()
	owner := integration.OwnerConn(t)
	mail := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by, direction, counterparty_email)
		VALUES ($1, 'email', 'Hello', now(), 'manual', 'human:x', 'outbound', '`+to+`')`)
	integration.LinkActivity(t, owner, mail, "contact", contact)
	for _, deal := range deals {
		integration.LinkActivity(t, owner, mail, "deal", deal)
	}
	if _, err := owner.Exec(context.Background(), `INSERT INTO comms_outbound (activity_id, user_id, provider, message_id, recipients, subject, body, consent_purpose)
		VALUES ($1, $2, 'gmail', $3, to_jsonb(ARRAY[$4::text]), 'Hello', 'Hello', 'transactional')`, mail, sender, messageID, to); err != nil {
		t.Fatal(err)
	}
	return mail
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

func seedMira(t *testing.T, e *integration.Env, name string) ids.UUID {
	t.Helper()
	mira, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{
		FullName: name, Source: "manual",
		Emails: []contacts.ContactEmailInput{{Email: miraAddress, EmailType: "work", IsPrimary: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(mira.Id)
}

func replyOf(t *testing.T, back time.Time, answers ...string) connector.AutoReplyReport {
	t.Helper()
	return connector.AutoReplyReport{From: "Mira@Buyer.example", SentAt: clocktest.Now(t).UTC().Add(time.Minute), ReturnsOn: back, Answers: answers}
}

func TestAnOutOfOfficeReplyMovesThePlannedAttemptToTheReturnDay(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	mira := seedMira(t, e, "Mira Buyer")
	other, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{FullName: "Other Buyer", Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	tomorrow := clocktest.Now(t).UTC().Add(24 * time.Hour).Truncate(time.Hour)
	back := clocktest.Now(t).UTC().AddDate(0, 0, 14).Truncate(24 * time.Hour)
	seedSentMail(t, e.Rep1, "sent1@myco.test", miraAddress, mira)
	planned := seedAttempt(t, e, e.Rep1, mira, tomorrow, true)
	later := seedAttempt(t, e, e.Rep1, mira, tomorrow.Add(time.Hour), true)
	plain := seedAttempt(t, e, e.Rep1, mira, tomorrow, false)
	others := seedAttempt(t, e, e.Rep1, ids.UUID(other.Id), tomorrow, true)

	sink := newBounceSink(e.Pool, nil)
	if err := sink.RecordAutoReply(connectorOf(e), replyOf(t, back, "forged@nowhere")); err != nil {
		t.Fatal(err)
	}
	if at, _ := dueOf(t, planned); !at.Equal(tomorrow) {
		t.Fatalf("a reply answering no mail we sent moved the attempt to %v", at)
	}
	readOnly := e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
		RoleKeys: []string{"viewer"}, RowScope: principal.RowScopeTeam,
		Objects: map[string]principal.ObjectGrant{"activity": {Read: true}},
	})
	real := replyOf(t, back, "sent1@myco.test")
	if err := sink.RecordAutoReply(readOnly, real); err != nil {
		t.Fatalf("a seat that cannot write failed the capture: %v", err)
	}
	if at, _ := dueOf(t, planned); !at.Equal(tomorrow) {
		t.Fatalf("a seat that cannot write moved the attempt to %v", at)
	}
	if err := sink.RecordAutoReply(connectorOf(e), real); err != nil {
		t.Fatalf("recording the out-of-office reply: %v", err)
	}
	if subject := e.WsScalar(t, `SELECT subject FROM activity WHERE id = $1`, planned); !strings.Contains(subject, "Out of office until") {
		t.Fatalf("the moved attempt says nothing of why: %q", subject)
	}
	if at, hasTime := dueOf(t, planned); !at.Equal(back) || hasTime {
		t.Fatalf("the planned attempt is due %v (time of day %v), want the return day %v", at, hasTime, back)
	}
	if at, _ := dueOf(t, later); !at.Equal(tomorrow.Add(time.Hour)) {
		t.Fatalf("a second attempt moved to %v, only the next one moves", at)
	}
	if at, _ := dueOf(t, plain); !at.Equal(tomorrow) {
		t.Fatalf("a task no call attempt planned moved to %v", at)
	}
	if at, _ := dueOf(t, others); !at.Equal(tomorrow) {
		t.Fatalf("another contact's attempt moved to %v", at)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM activity WHERE kind IN ('email','message') AND direction = 'inbound'`); n != 0 {
		t.Fatalf("the out-of-office reply left %d mail rows on the timeline", n)
	}
	subject := e.WsScalar(t, `SELECT subject FROM activity WHERE id = $1`, planned)
	if err := sink.RecordAutoReply(connectorOf(e), real); err != nil {
		t.Fatal(err)
	}
	if again := e.WsScalar(t, `SELECT subject FROM activity WHERE id = $1`, planned); again != subject {
		t.Fatalf("a replayed reply changed the title from %q to %q", subject, again)
	}
}

func TestAStaleOutOfOfficeReplyMovesNothing(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	mira := seedMira(t, e, "Mira Buyer")
	now := clocktest.Now(t).UTC()
	tomorrow := now.Add(24 * time.Hour).Truncate(time.Hour)
	back := now.AddDate(0, 0, 14).Truncate(24 * time.Hour)
	seedSentMail(t, e.Rep1, "sent3@myco.test", miraAddress, mira)
	planned := seedAttempt(t, e, e.Rep1, mira, tomorrow, true)
	sink := newBounceSink(e.Pool, nil)

	delayed := replyOf(t, now.Add(-24*time.Hour), "sent3@myco.test")
	if err := sink.RecordAutoReply(connectorOf(e), delayed); err != nil {
		t.Fatal(err)
	}
	if at, _ := dueOf(t, planned); !at.Equal(tomorrow) {
		t.Fatalf("a reply whose return day had passed moved the attempt to %v", at)
	}
	sentBefore := replyOf(t, back, "sent3@myco.test")
	sentBefore.SentAt = now.Add(-time.Hour)
	if err := sink.RecordAutoReply(connectorOf(e), sentBefore); err != nil {
		t.Fatal(err)
	}
	if at, _ := dueOf(t, planned); !at.Equal(tomorrow) {
		t.Fatalf("a task made after the reply was sent moved to %v", at)
	}
}

func TestAnOutOfOfficeReplyMovesOnlyTheAttemptOfTheDealItsMailWasFiledOn(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	mira := seedMira(t, e, "Mira Buyer")
	pipeline, open, _ := integration.DealFixture(t, e)
	dealA := e.SeedDeal(t, "Deal A", pipeline, open, &e.Rep1)
	dealB := e.SeedDeal(t, "Deal B", pipeline, open, &e.Rep1)
	tomorrow := clocktest.Now(t).UTC().Add(24 * time.Hour).Truncate(time.Hour)
	back := clocktest.Now(t).UTC().AddDate(0, 0, 14).Truncate(24 * time.Hour)
	seedSentMail(t, e.Rep1, "sent4@myco.test", miraAddress, mira, dealA)
	onA := seedAttempt(t, e, e.Rep1, mira, tomorrow, true, dealA)
	onB := seedAttempt(t, e, e.Rep1, mira, tomorrow, true, dealB)
	if err := newBounceSink(e.Pool, nil).RecordAutoReply(connectorOf(e), replyOf(t, back, "sent4@myco.test")); err != nil {
		t.Fatal(err)
	}
	if at, _ := dueOf(t, onA); !at.Equal(back) {
		t.Errorf("the attempt on the deal the mail was filed on is due %v, want the return day", at)
	}
	if at, _ := dueOf(t, onB); !at.Equal(tomorrow) {
		t.Errorf("the attempt on another deal moved to %v", at)
	}
}

func TestASharedMailboxMovesOnlyTheSendersAttempt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	mira := seedMira(t, e, "Mira Buyer")
	tomorrow := clocktest.Now(t).UTC().Add(24 * time.Hour).Truncate(time.Hour)
	back := clocktest.Now(t).UTC().AddDate(0, 0, 14).Truncate(24 * time.Hour)
	sink := newBounceSink(e.Pool, nil)

	seedSentMail(t, e.Rep2, "sent5@myco.test", miraAddress, mira)
	theirs := seedAttempt(t, e, e.Rep2, mira, tomorrow, true)
	mine := seedAttempt(t, e, e.Rep1, mira, tomorrow, true)
	if err := sink.RecordAutoReply(connectorOf(e), replyOf(t, back, "sent5@myco.test")); err != nil {
		t.Fatal(err)
	}
	if at, _ := dueOf(t, theirs); !at.Equal(back) {
		t.Errorf("the attempt of the seller who sent the mail is due %v, want the return day", at)
	}
	if at, _ := dueOf(t, mine); !at.Equal(tomorrow) {
		t.Errorf("the attempt of the seat that holds the mailbox moved to %v", at)
	}
}

func TestAMoveTheStoreRefusesDoesNotFailTheCapture(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	mira := seedMira(t, e, "Mira Buyer")
	soon := clocktest.Now(t).UTC().Add(24 * time.Hour).Truncate(time.Hour)
	back := clocktest.Now(t).UTC().AddDate(0, 0, 14).Truncate(24 * time.Hour)
	seedSentMail(t, e.Rep1, "sent2@myco.test", miraAddress, mira)
	first := seedAttempt(t, e, e.Rep1, mira, soon, true)
	owner := integration.OwnerConn(t)
	for _, ddl := range []string{
		`CREATE FUNCTION refuse_the_move() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'version skew'; END $$`,
		`CREATE TRIGGER refuse_the_move BEFORE UPDATE ON activity FOR EACH ROW WHEN (OLD.id = '` + first.String() + `') EXECUTE FUNCTION refuse_the_move()`,
	} {
		if _, err := owner.Exec(context.Background(), ddl); err != nil {
			t.Fatal(err)
		}
	}
	if err := newBounceSink(e.Pool, nil).RecordAutoReply(connectorOf(e), replyOf(t, back, "sent2@myco.test")); err != nil {
		t.Fatalf("a refused move failed the capture: %v", err)
	}
	if at, _ := dueOf(t, first); !at.Equal(soon) {
		t.Fatalf("the refused move left the attempt due %v", at)
	}
}
