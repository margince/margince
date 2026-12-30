// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const earlierConversation = "earlier-conversation@preflight.test"

// deadlockCount sees a deadlock that a retry goes on to hide.
type deadlockCount struct {
	inner pgx.QueryTracer
	seen  atomic.Int32
}

func (d *deadlockCount) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return d.inner.TraceQueryStart(ctx, conn, data)
}

func (d *deadlockCount) TraceQueryEnd(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryEndData) {
	if storekit.IsDeadlock(data.Err) {
		d.seen.Add(1)
	}
	d.inner.TraceQueryEnd(ctx, conn, data)
}

// tiedSend is a sent mail that answers two open tasks equally well.
type tiedSend struct {
	recoveryEnv
	answered, open ids.UUID
	echo           []byte
	sink           *capture.Sink
	pool           *pgxpool.Pool
	deadlocks      *deadlockCount
	modelCalls     *atomic.Int32
}

func setupTiedSend(t *testing.T) tiedSend {
	t.Helper()
	p := setupSendingMailbox(t)
	task := func(title string) ids.UUID {
		return uuidOf(t, createdID(t, p.AppEnv, "/v1/activities", AnyMap{
			"kind": "task", "subject": title, "assignee_id": p.user,
			"links": []AnyMap{{"entity_type": "contact", "entity_id": p.contactID}},
		}))
	}
	s := tiedSend{answered: task("Send a quote"), open: task("Send the terms"), deadlocks: &deadlockCount{}, modelCalls: &atomic.Int32{}}
	s.recoveryEnv = p.stageSend(t)
	s.echo = s.sendRefusingReadBack(t, http.StatusTooManyRequests, "rateLimitExceeded").transmitted(t)

	pool, err := testdb.OwnPoolWith(t.Context(), testdb.For(t).AppDSN, func(cfg *pgxpool.Config) {
		s.deadlocks.inner = cfg.ConnConfig.Tracer
		cfg.ConnConfig.Tracer = s.deadlocks
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s.pool, s.sink = pool, compose.NewCaptureSink(pool, compose.CaptureConfig{})
	return s
}

// settlement is the admission of the sent mail's recipients, which ends in the settlement of its tasks.
func (s tiedSend) settlement(t *testing.T) func() error {
	seat := s.ownMailbox(t)
	return func() error { return s.sink.AdmitActivityParties(seat, ids.From[ids.ActivityKind](s.activity)) }
}

// comparison judges the queued tie. during runs inside the model call.
func (s tiedSend) comparison(t *testing.T, during func() error) func() error {
	t.Helper()
	if err := s.settlement(t)(); err != nil {
		t.Fatal(err)
	}
	stamp := s.scalar(t, `SELECT args->>'stamp' FROM river_job WHERE kind=$1 AND args->>'activity_id'=$2`, compose.TaskComparisonArgs{}.Kind(), s.activity.String())
	system := principal.SystemActing(s.ownMailbox(t), activities.RequestSettlementActor)
	tasks := activities.NewStore(compose.InstallationDB(s.pool))
	return func() error {
		return tasks.CompareAnswers(system, ids.From[ids.ActivityKind](s.activity), stamp, func([]activities.ComparisonRow) (map[ids.UUID]bool, error) {
			s.modelCalls.Add(1)
			return map[ids.UUID]bool{s.answered: true}, during()
		})
	}
}

// rekey captures the seat's own copy of the send under the identity the provider gave it.
func (s tiedSend) rekey(t *testing.T) func() error {
	t.Helper()
	seat, echo := s.ownMailbox(t), sentRecord(t, sendingMailbox, s.echo, gmailSentID)
	return func() error {
		_, err := s.sink.Upsert(seat, echo)
		return err
	}
}

// merge captures a reply that names the send and a mail of an earlier conversation.
func (s tiedSend) merge(t *testing.T) func() error {
	t.Helper()
	seat := s.ownMailbox(t)
	earlier := []byte("From: " + sendingMailbox + "\r\nTo: buyer@preflight.test\r\nSubject: Inbound question\r\n" +
		"Date: " + clocktest.Now(t).AddDate(0, 0, -2).UTC().Format(time.RFC1123Z) + "\r\nMessage-ID: <" + earlierConversation + ">\r\n\r\nHello.\r\n")
	if _, err := s.sink.Upsert(seat, sentRecord(t, sendingMailbox, earlier, "gmail-msg-earlier")); err != nil {
		t.Fatal(err)
	}
	raw := replyFrom(s.minted, earlierConversation)
	parsed, err := mailmap.Parse(raw, sendingMailbox)
	if err != nil {
		t.Fatal(err)
	}
	reply := parsed.ToRecord("gmail", raw)
	return func() error {
		_, err := s.sink.Upsert(seat, reply)
		return err
	}
}

func startQueued(t *testing.T, release func(), write func() error) (<-chan error, <-chan struct{}) {
	t.Helper()
	result, returned := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(returned)
		result <- write()
	}()
	t.Cleanup(func() {
		release()
		<-returned
	})
	return result, returned
}

// overlap is two paths meeting on one mail. hold locks held and stops first before second
// starts. passes says second may return while first is still held.
type overlap struct {
	hold          string
	held          []ids.UUID
	first, second func() error
	passes        bool
}

const (
	holdRows = `SELECT 1 FROM activity WHERE id=ANY(@held) FOR UPDATE`
	// A key share stops the comparison's lock on the mail and no update of it.
	holdKeys = `SELECT 1 FROM activity WHERE id=ANY(@held) FOR KEY SHARE`
)

func (s tiedSend) run(t *testing.T, meeting overlap) {
	t.Helper()
	holder, observer := FreshOwnerConn(t), FreshOwnerConn(t)
	tx, err := holder.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release := sync.OnceFunc(func() {
		if err := tx.Rollback(context.Background()); err != nil {
			t.Errorf("releasing the held rows: %v", err)
		}
	})
	if _, err := tx.Exec(t.Context(), meeting.hold, pgx.StrictNamedArgs{"held": meeting.held}); err != nil {
		t.Fatal(err)
	}
	pid := int32(holder.PgConn().PID())
	firstResult, firstReturned := startQueued(t, release, meeting.first)
	testdb.AwaitQueuedBehind(t, observer, pid, 1, firstReturned, "the first path")
	secondResult, secondReturned := startQueued(t, release, meeting.second)
	testdb.WaitForContention(t, nil, "", "the second path neither waited nor returned", func(ctx context.Context) (bool, error) {
		select {
		case <-secondReturned:
			if !meeting.passes {
				t.Error("the second path returned without waiting, so the two never met")
			}
			return true, nil
		default:
		}
		queued, err := testdb.QueuedBehind(ctx, observer, pid)
		return queued >= 2, err
	})
	release()
	if err := <-firstResult; err != nil {
		t.Errorf("the first path: %v", err)
	}
	if err := <-secondResult; err != nil {
		t.Errorf("the second path: %v", err)
	}
	s.assertNoDeadlock(t)
}

func (s tiedSend) assertNoDeadlock(t *testing.T) {
	t.Helper()
	if seen := s.deadlocks.seen.Load(); seen != 0 {
		t.Errorf("Postgres broke %d lock cycles, want none", seen)
	}
}

func TestSettlingTasksAndRewritingTheirMailNeverDeadlock(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"settlement", "comparison"} {
		for _, rival := range []string{"rekey", "merge"} {
			for _, order := range []string{"first", "second"} {
				t.Run(path+" "+order+" against "+rival, func(t *testing.T) {
					t.Parallel()
					s := setupTiedSend(t)
					// A classified mailbox puts the re-keyed mail under review, and the comparison then waits.
					s.inWorkspace(t, `UPDATE capture_connection SET mail_posture='shared' WHERE user_id=@user`, pgx.StrictNamedArgs{"user": s.user})
					meeting := overlap{hold: holdRows, held: []ids.UUID{s.answered, s.open}, first: s.settlement(t), second: s.rewrite(t, rival)}
					if path == "comparison" {
						meeting.hold, meeting.held, meeting.passes = holdKeys, []ids.UUID{s.activity}, true
						meeting.first = s.comparison(t, func() error { return nil })
					}
					if order == "second" {
						meeting = overlap{hold: holdRows, held: []ids.UUID{s.activity, s.answered, s.open}, first: meeting.second, second: meeting.first}
					}
					s.run(t, meeting)
					s.assertSettled(t, path, 1)
					s.assertRewritten(t, rival)
				})
			}
		}
	}
}

func TestARewriteOfTheMailDuringTheModelCallKeepsTheVerdict(t *testing.T) {
	t.Parallel()
	for _, rival := range []string{"rekey", "merge"} {
		t.Run(rival, func(t *testing.T) {
			t.Parallel()
			s := setupTiedSend(t)
			compare, calls := s.comparison(t, sync.OnceValue(s.rewrite(t, rival))), int32(1)
			err := compare()
			if rival == "rekey" {
				if !errors.Is(err, activities.ErrThreadVerdictPending) {
					t.Fatalf("the copy put the thread under review and the comparison answered %v, want a wait", err)
				}
				s.assertTasks(t, "false")
				s.judgeThread(t, "ordinary")
				err, calls = compare(), 2
			}
			if err != nil {
				t.Fatal(err)
			}
			s.assertRewritten(t, rival)
			s.assertSettled(t, "comparison", calls)
			s.assertNoDeadlock(t)
		})
	}
}

func (s tiedSend) rewrite(t *testing.T, rival string) func() error {
	t.Helper()
	if rival == "merge" {
		return s.merge(t)
	}
	return s.rekey(t)
}

func (s tiedSend) assertSettled(t *testing.T, path string, asked int32) {
	t.Helper()
	if pending := s.scalar(t, `SELECT party_admission_pending::text FROM comms_outbound WHERE id=$1`, s.delivery); pending != "false" {
		t.Error("the settlement did not retire the delivery")
	}
	if queued := s.scalar(t, `SELECT count(*)::text FROM river_job WHERE kind=$1 AND args->>'activity_id'=$2`, compose.TaskComparisonArgs{}.Kind(), s.activity.String()); queued != "1" {
		t.Errorf("%s comparisons are queued, want 1", queued)
	}
	want := "false"
	if path == "comparison" {
		want = "true"
		if calls := s.modelCalls.Load(); calls != asked {
			t.Errorf("the model was asked %d times, want %d", calls, asked)
		}
	}
	s.assertTasks(t, want)
}

func (s tiedSend) assertTasks(t *testing.T, answered string) {
	t.Helper()
	done := `SELECT is_done::text FROM activity WHERE id=$1`
	if got := s.scalar(t, done, s.answered); got != answered {
		t.Errorf("the answered task's is_done=%s, want %s", got, answered)
	}
	if got := s.scalar(t, done, s.open); got != "false" {
		t.Error("the task the mail does not answer was closed")
	}
}

func (s tiedSend) assertRewritten(t *testing.T, rival string) {
	t.Helper()
	if rival == "rekey" {
		s.convergedOnTheSend(t)
		return
	}
	for row, thread := range map[string]string{
		"mail":     s.scalar(t, `SELECT thread_key FROM activity WHERE id=$1`, s.activity),
		"delivery": s.scalar(t, `SELECT thread_key FROM comms_outbound WHERE id=$1`, s.delivery),
	} {
		if thread != earlierConversation {
			t.Errorf("the %s is in thread %q, want the earlier conversation", row, thread)
		}
	}
}
