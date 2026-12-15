// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// Only a database read exercises the grants shared by the trace and the scheduled pass.

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// traceReadClock is fixed so "settled" is a property of the fixture rather than
// of how long the test took.
var traceReadClock = time.Date(2026, 6, 4, 9, 0, 0, 0, time.UTC)

// Capture links mail to a contact. A direct company link would bypass the
// single-account check the trace must exercise.
func seedConversation(
	t *testing.T, e *integration.Env, company ids.UUID, key string, at time.Time, audience string,
) ids.UUID {
	t.Helper()
	owner := integration.OwnerConn(t)
	contact := e.SeedContact(t, key+" contact", &e.Rep1)
	if _, err := owner.Exec(context.Background(),
		`INSERT INTO relationship (kind, contact_id, company_id, source, captured_by)
		 VALUES ('employment', $1, $2, 'manual', 'human:x')`, contact, company); err != nil {
		t.Fatal(err)
	}
	id := ids.NewV7()
	if _, err := owner.Exec(context.Background(), `
		INSERT INTO activity (id, kind, direction, subject, body, thread_key,
		                      occurred_at, created_at, source, captured_by, audience)
		VALUES ($1, 'email', 'inbound', 'Renewal', 'Happy to continue.', $2, $3, $3,
		        'gmail', 'connector:gmail', $4)`,
		id, key, at, audience); err != nil {
		t.Fatal(err)
	}
	integration.LinkActivity(t, owner, id, "contact", contact)
	return id
}

// offeredKeys collects the threads the pass would read now, as a set.
func offeredKeys(t *testing.T, e *integration.Env) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	as := e.Admin()
	if err := database.WithTx(as, e.Pool, func(tx pgx.Tx) error {
		due, err := dueThreads(as, tx, traceReadClock, 100)
		if err != nil {
			return err
		}
		for _, thread := range due {
			out[thread.Key] = true
		}
		return nil
	}); err != nil {
		t.Fatalf("listing the due threads: %v", err)
	}
	return out
}

// A settled conversation on one account is on the queue, and the trace says
// every arm of the offer is satisfied. Both halves matter: the second without
// the first would pass over a fixture the pass ignores.
func TestTheTraceAgreesWithTheQueueOnAConversationItWouldRead(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Acme", &e.Rep1)
	const key = "thread-trace-offered"
	activity := seedConversation(t, e, company, key, traceReadClock.Add(-48*time.Hour), "workspace")

	if !offeredKeys(t, e)[key] {
		t.Fatal("the fixture is not on the queue, so nothing below is comparing the two readings")
	}

	reading, err := NewThreadReadings(e.DB(), func() time.Time { return traceReadClock }).
		ReadThread(e.Admin(), key, activity.String())
	if err != nil {
		t.Fatalf("reading the conversation: %v", err)
	}
	if !reading.Known {
		t.Fatal("the trace sees no conversation on a thread the queue just offered")
	}
	for name, satisfied := range map[string]bool{
		"reaches one account": reading.ReachesOneAccount,
		"one body of work":    reading.IsOneBodyOfWork,
		"fully open":          reading.IsFullyOpen,
		"has a named reader":  reading.HasANamedReader,
		"has settled":         reading.HasSettled,
		"has moved":           reading.HasMoved,
	} {
		if !satisfied {
			t.Errorf("the trace reports %q unsatisfied on a conversation the queue offered", name)
		}
	}
	if reading.IsParked || reading.Scanned || reading.Cited {
		t.Errorf("a never-read conversation reports parked=%v scanned=%v cited=%v",
			reading.IsParked, reading.Scanned, reading.Cited)
	}
}

// A conversation still moving is off the queue, and the trace names THAT arm
// rather than reporting it as unread — which is the whole difference between a
// state and a silence.
func TestTheTraceNamesTheArmThatKeptAConversationOffTheQueue(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Acme", &e.Rep1)
	const key = "thread-trace-moving"
	// One minute old against a six-hour settle window.
	activity := seedConversation(t, e, company, key, traceReadClock.Add(-time.Minute), "workspace")

	if offeredKeys(t, e)[key] {
		t.Fatal("a conversation a minute old was offered; the settle window is not in force in this fixture")
	}

	reading, err := NewThreadReadings(e.DB(), func() time.Time { return traceReadClock }).
		ReadThread(e.Admin(), key, activity.String())
	if err != nil {
		t.Fatalf("reading the conversation: %v", err)
	}
	if !reading.Known {
		t.Fatal("the trace sees no conversation on a thread that has one")
	}
	if reading.HasSettled {
		t.Error("the trace reports a conversation settled that the queue refused as still moving")
	}
	if !reading.ReachesOneAccount {
		// The arms are independent, and a fixture that failed two of them would
		// let the rung's first-refusal order hide which one this test is about.
		t.Error("the fixture fails a second arm as well, so it cannot isolate the settle window")
	}
}

// A message limited from the summary's readers takes its thread off the queue,
// and the trace names that arm. This is the one refusal a member is most likely
// to ask about, because nothing else on the screen explains it.
func TestTheTraceNamesALimitedMessageAsTheRefusal(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Acme", &e.Rep1)
	const key = "thread-trace-limited"
	at := traceReadClock.Add(-48 * time.Hour)
	activity := seedConversation(t, e, company, key, at, "workspace")
	seedConversation(t, e, company, key, at.Add(time.Minute), "participants")

	if offeredKeys(t, e)[key] {
		t.Fatal("a thread carrying a limited message was offered")
	}

	reading, err := NewThreadReadings(e.DB(), func() time.Time { return traceReadClock }).
		ReadThread(e.Admin(), key, activity.String())
	if err != nil {
		t.Fatalf("reading the conversation: %v", err)
	}
	if reading.IsFullyOpen {
		t.Error("the trace reports a thread fully open that the queue refused for a limited message")
	}
}

// A thread key nothing was captured under is not a conversation, and the read
// says so rather than answering about an empty aggregate.
func TestATraceReadOfAThreadWithNoConversationIsNotKnown(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	reading, err := NewThreadReadings(e.DB(), func() time.Time { return traceReadClock }).
		ReadThread(e.Admin(), "thread-that-never-existed", ids.NewV7().String())
	if err != nil {
		t.Fatalf("reading the conversation: %v", err)
	}
	if reading.Known {
		t.Error("the trace claims to know a conversation that was never captured")
	}
}

// A promise read from a thread with routine-private mail stays with that mail:
// the dispatch refuses it and the legacy conversion reads nothing.
func TestAPromiseInRoutinePrivateMailIsNeverFiled(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Acme", &e.Rep1)
	at := traceReadClock.Add(-48 * time.Hour)
	cited := map[string]ids.UUID{}
	for _, key := range []string{"thread-shared", "thread-routine"} {
		cited[key] = seedConversation(t, e, company, key, at, "workspace")
	}
	limited := seedConversation(t, e, company, "thread-routine", at.Add(time.Minute), "participants")
	e.WsExec(t, `UPDATE activity SET audience_reason = 'posture' WHERE id = $1`, limited)

	ctx := principal.SystemActing(context.Background(), signalScanActor)
	x := NewSignalExtractor(e.Pool, nil, func() time.Time { return traceReadClock }, slog.Default())
	for key, source := range cited {
		thread := settledThread{Key: key, Messages: []threadMessage{{ID: source, Body: "Happy to continue."}}}
		event := extractedEvent{Kind: extractKindCommitment, MessageID: source.String(), Quote: "Happy to continue."}
		if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
			legacy, err := legacyThread(ctx, tx, legacyCommitment{cited: source})
			if err != nil {
				return err
			}
			_, _, refused := x.emailCommitment(ctx, tx, thread, event, source, traceReadClock)
			if private := key == "thread-routine"; (len(legacy.Messages) == 0) != private ||
				errors.Is(refused, apperrors.ErrNotFound) != private {
				t.Errorf("%s: legacy read %d messages, dispatch err %v", key, len(legacy.Messages), refused)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCalendarMailDoesNotFilePromisesOnReplay(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Acme", &e.Rep1)
	ctx := principal.SystemActing(context.Background(), signalScanActor)
	x := NewSignalExtractor(e.Pool, nil, func() time.Time { return traceReadClock }, slog.Default())
	const key = "calendar"
	at := traceReadClock.Add(-48 * time.Hour)
	invite := seedConversation(t, e, company, key, at, "workspace")
	reply := seedConversation(t, e, company, key, at.Add(time.Hour), "workspace")
	notice := seedConversation(t, e, company, key, at.Add(2*time.Hour), "workspace")
	e.WsExec(t, `UPDATE activity SET counterparty_email='buyer@example.com' WHERE thread_key=$1`, key)
	e.WsExec(t, `UPDATE activity SET calendar_method=CASE WHEN id=$1 THEN 'REQUEST' ELSE 'REPLY' END,
		has_calendar_part=true, body='I will send the offer.' WHERE id IN ($1,$2)`, invite, reply)
	reminder := mailcopy.For(string(mailcopy.English)).MeetingMessage("Renewal", "", "", "https://example.com/meeting", at, at.Add(time.Hour))
	e.WsExec(t, `UPDATE activity SET subject=$2, body=$3 WHERE id=$1`, notice, reminder.Title, reminder.Text)
	err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		thread, err := legacyThread(ctx, tx, legacyCommitment{cited: notice})
		if err != nil {
			return err
		}
		for _, id := range []ids.UUID{invite, notice, reply} {
			message, ok := citedMessage(thread, id)
			if !ok {
				t.Fatalf("missing %v", id)
			}
			quote := "I will send the offer."
			if id == notice {
				quote = "Your meeting is coming up."
			}
			if message.emptyNotice() != (id != reply) {
				t.Errorf("unexpected message content for %v", id)
			}
			event := extractedEvent{Kind: extractKindCommitment, MessageID: id.String(), Quote: quote}
			if id == reply {
				event.RestatedMessageID, event.RestatedQuote = notice.String(), "Your meeting is coming up."
			}
			_, accepted, err := x.emailCommitment(ctx, tx, thread, event, id, traceReadClock)
			if err != nil {
				return err
			}
			if accepted != (id == reply) {
				t.Errorf("%s accepted=%t", message.Subject, accepted)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
