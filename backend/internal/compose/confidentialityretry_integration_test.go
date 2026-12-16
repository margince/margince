// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// wrongIDBrain answers about a thread nobody asked about, so every check fails
// the way the model's real failures do.
type wrongIDBrain struct{}

func (wrongIDBrain) Complete(context.Context, model.Request) (model.Response, error) {
	payload, err := json.Marshal(map[string]any{"results": []map[string]any{
		{"id": "nobody-asked", "verdict": confidentialityOrdinary, "confidence": 0.95},
	}})
	return model.Response{Text: string(payload)}, err
}

func runFailingCheck(t *testing.T, e *integration.Env) *ConfidentialityVerdictEngine {
	t.Helper()
	engine := NewConfidentialityVerdictEngine(e.Pool, wrongIDBrain{}, slog.Default())
	if err := engine.RunWorkspace(context.Background(), 0); err != nil {
		t.Fatalf("a failing check must not fail the pass: %v", err)
	}
	return engine
}

type threadTries struct {
	attempts int
	status   string
	cause    string
	waitDays float64
}

func readTries(t *testing.T, e *integration.Env, id ids.UUID) threadTries {
	t.Helper()
	var got threadTries
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			SELECT attempts, status, coalesce(disposition_reason, ''),
			       coalesce(extract(epoch FROM next_attempt_at - now()) / 86400, 0)
			  FROM capture_thread_verdict WHERE id = $1`, id).
			Scan(&got.attempts, &got.status, &got.cause, &got.waitDays)
	}); err != nil {
		t.Fatalf("reading the tries of a thread: %v", err)
	}
	return got
}

func makeDue(t *testing.T, e *integration.Env, id ids.UUID) {
	t.Helper()
	e.WsExec(t, `UPDATE capture_thread_verdict SET next_attempt_at = now() - interval '1 minute' WHERE id = $1`, id)
}

func TestAFailedThreadCheckIsTriedAgainAfterOneThreeAndSevenDays(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	activity := seedHeldThreadMail(t, e, "thread-retry", "einkauf@kunde.example", "Nachbestellung")
	thread := seedThreadQuestion(t, e, "thread-retry", activity)

	clock := clocktest.Now(t)
	engine := NewConfidentialityVerdictEngine(e.Pool, wrongIDBrain{}, slog.Default())
	engine.now = func() time.Time { return clock }
	pass := func() {
		t.Helper()
		if err := engine.RunWorkspace(context.Background(), 0); err != nil {
			t.Fatalf("a failing check must not fail the pass: %v", err)
		}
	}

	waits := []time.Duration{30 * time.Minute, 24 * time.Hour, 3 * 24 * time.Hour, 7 * 24 * time.Hour}
	for i, wait := range waits {
		pass()
		if got := readTries(t, e, thread); got.attempts != i+1 || got.status != capture.VerdictPending || got.cause != capture.CauseWrongID {
			t.Fatalf("after try %d: %+v, want %d pending with cause wrong_id", i+1, got, i+1)
		}
		clock = clock.Add(wait - time.Second)
		pass()
		if got := readTries(t, e, thread); got.attempts != i+1 {
			t.Fatalf("one second before the next try was due, attempts went %d -> %d", i+1, got.attempts)
		}
		clock = clock.Add(time.Second)
	}

	pass()
	if got := readTries(t, e, thread); got.attempts != capture.ThreadVerdictMaxAttempts {
		t.Fatalf("attempts = %d, want the fifth and last try", got.attempts)
	}
	clock = clock.Add(30 * 24 * time.Hour)
	pass()
	if got := readTries(t, e, thread); got.attempts != capture.ThreadVerdictMaxAttempts {
		t.Fatalf("a sixth try was made: attempts = %d", got.attempts)
	}
	if got := activityAudience(t, e, activity); got != "participants" {
		t.Fatalf("a thread that is still unchecked is %q, want participants", got)
	}
}

func TestACheckThatSucceedsOnARetryOpensTheThread(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	activity := seedHeldThreadMail(t, e, "thread-late", "einkauf@kunde.example", "Nachbestellung")
	thread := seedThreadQuestion(t, e, "thread-late", activity)

	runFailingCheck(t, e)
	e.WsExec(t, `UPDATE capture_thread_verdict SET next_attempt_at = now() - interval '1 minute' WHERE id = $1`, thread)
	runFailingCheck(t, e)
	makeDue(t, e, thread)
	runConfidentiality(t, e, thread, confidentialityOrdinary, 0.95)

	if got := threadStatus(t, e, thread); got != capture.VerdictCleared {
		t.Fatalf("thread status = %q, want cleared by the third try", got)
	}
	if got := activityAudience(t, e, activity); got != "workspace" {
		t.Fatalf("the cleared thread's message is %q, want workspace", got)
	}
}

func exhaust(t *testing.T, e *integration.Env, thread ids.UUID) {
	t.Helper()
	e.WsExec(t, `UPDATE capture_thread_verdict SET attempts = $2, next_attempt_at = now() - interval '1 minute',
	                    updated_at = now() - interval '1 hour' WHERE id = $1`, thread, capture.ThreadVerdictMaxAttempts-1)
	engine := runFailingCheck(t, e)
	e.WsExec(t, `UPDATE capture_thread_verdict SET updated_at = now() - interval '1 hour' WHERE id = $1`, thread)
	if _, err := engine.RetireExhausted(e.Admin()); err != nil {
		t.Fatalf("retiring: %v", err)
	}
	if got := threadStatus(t, e, thread); got != capture.VerdictUnsure {
		t.Fatalf("thread status = %q, want unsure after the last try", got)
	}
}

func noticesTo(t *testing.T, e *integration.Env) map[ids.UUID]int {
	t.Helper()
	out := map[ids.UUID]int{}
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(),
			`SELECT recipient_user_id FROM notice WHERE kind = $1`, noticeKindThreadsUnchecked)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id ids.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			out[id]++
		}
		return rows.Err()
	}); err != nil {
		t.Fatalf("reading the notices: %v", err)
	}
	return out
}

func TestTheOwnerIsToldOnceWhenTheLastTryFails(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	first := seedThreadQuestion(t, e, "thread-a", seedHeldThreadMail(t, e, "thread-a", "a@kunde.example", "Eins"))
	exhaust(t, e, first)

	got := noticesTo(t, e)
	if len(got) != 1 || got[e.Rep1] != 1 {
		t.Fatalf("notices = %v, want exactly one, to the mailbox owner", got)
	}

	second := seedThreadQuestion(t, e, "thread-b", seedHeldThreadMail(t, e, "thread-b", "b@kunde.example", "Zwei"))
	exhaust(t, e, second)
	if got := noticesTo(t, e); got[e.Rep1] != 1 || len(got) != 1 {
		t.Fatalf("a second thread on the same day wrote another notice: %v", got)
	}
}

func TestADepartedOwnersStandInIsToldInTheirPlace(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	thread := seedThreadQuestion(t, e, "thread-left", seedHeldThreadMail(t, e, "thread-left", "a@kunde.example", "Eins"))
	e.WsExec(t, `UPDATE app_user SET status = 'deactivated', mail_standin_user_id = $2 WHERE id = $1`, e.Rep1, e.Rep2)
	exhaust(t, e, thread)

	got := noticesTo(t, e)
	if len(got) != 1 || got[e.Rep2] != 1 {
		t.Fatalf("notices = %v, want exactly one, to the stand-in", got)
	}
}

func TestNobodyIsToldWhenTheDepartedOwnerHasNoStandIn(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	thread := seedThreadQuestion(t, e, "thread-alone", seedHeldThreadMail(t, e, "thread-alone", "a@kunde.example", "Eins"))
	e.WsExec(t, `UPDATE app_user SET status = 'deactivated' WHERE id = $1`, e.Rep1)
	exhaust(t, e, thread)

	if got := noticesTo(t, e); len(got) != 0 {
		t.Fatalf("notices = %v, want none", got)
	}
}

func TestAnUnreadableThreadRetiredWithoutTriesTellsNobody(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	activity := seedHeldThreadMail(t, e, "thread-gone", "a@kunde.example", "Eins")
	thread := seedThreadQuestion(t, e, "thread-gone", activity)
	e.WsExec(t, `DELETE FROM activity WHERE id = $1`, activity)
	e.WsExec(t, `UPDATE capture_thread_verdict SET updated_at = now() - interval '1 hour' WHERE id = $1`, thread)
	engine := NewConfidentialityVerdictEngine(e.Pool, wrongIDBrain{}, slog.Default())
	if _, err := engine.RetireExhausted(e.Admin()); err != nil {
		t.Fatalf("retiring: %v", err)
	}
	if got := noticesTo(t, e); len(got) != 0 {
		t.Fatalf("a thread nothing could read was announced as unchecked: %v", got)
	}
}

func TestThreadsThatRanOutUnderTheOldBoundGetTheLaterTriesOnce(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	old := seedThreadQuestion(t, e, "thread-old", seedHeldThreadMail(t, e, "thread-old", "a@kunde.example", "Alt"))
	spent := seedThreadQuestion(t, e, "thread-spent", seedHeldThreadMail(t, e, "thread-spent", "b@kunde.example", "Neu"))
	e.WsExec(t, `UPDATE capture_thread_verdict SET status = 'unsure', attempts = 2, disposition_reason = $2,
	                    next_attempt_at = NULL, resolved_at = now() WHERE id = $1`, old, capture.ReasonThreadAttemptsExhausted)
	e.WsExec(t, `UPDATE capture_thread_verdict SET status = 'unsure', attempts = $3, disposition_reason = $2,
	                    next_attempt_at = NULL, resolved_at = now() WHERE id = $1`,
		spent, capture.ReasonThreadAttemptsExhausted, capture.ThreadVerdictMaxAttempts)

	task := capture.ThreadRetriesDataTask()
	ctx := principal.SystemActing(e.Admin(), "system:datatask-test")
	e.RunDataTaskUntil(ctx, t, task, func() bool { return readTries(t, e, old).status == capture.VerdictPending })

	got := readTries(t, e, old)
	if got.status != capture.VerdictPending || got.attempts != 2 || got.waitDays < 0 || got.waitDays > 7.01 {
		t.Fatalf("old thread = %+v, want pending with its two spent tries, due within seven days", got)
	}
	if got := readTries(t, e, spent); got.status != capture.VerdictUnsure {
		t.Fatalf("a thread that spent all five tries was reopened: %+v", got)
	}

	e.WsExec(t, `UPDATE capture_thread_verdict SET next_attempt_at = now() + interval '3 days' WHERE id = $1`, old)
	e.RunDataTask(ctx, t, task)
	if again := readTries(t, e, old); again.waitDays < 2.9 {
		t.Fatalf("the task reopened a thread twice: %+v", again)
	}
}

func TestACauseIsCountedInTheBacklogByItsClosedName(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seedThreadQuestion(t, e, "thread-cause", seedHeldThreadMail(t, e, "thread-cause", "a@kunde.example", "Eins"))
	runFailingCheck(t, e)
	backlog, err := capture.ReadThreadBacklog(context.Background(), InstallationDB(e.Pool))
	if err != nil {
		t.Fatalf("reading the backlog: %v", err)
	}
	if backlog.Causes[capture.CauseWrongID] != 1 {
		t.Fatalf("causes = %v, want one wrong_id", backlog.Causes)
	}
}
