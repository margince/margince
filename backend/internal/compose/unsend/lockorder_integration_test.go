// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package unsend_test

// A withdrawal and a thread merge that meet on one waiting mail. The mail that
// links the two threads is captured in the merge's own transaction.

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/multitracer"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	repMailbox      = "rep@fable.test"
	strangerAddress = "architect@planner.test"
	earlierThread   = "opener@buyer.test"
	answeredMail    = "question@buyer.test"

	holdMail       = `SELECT 1 FROM activity WHERE id = (SELECT activity_id FROM comms_outbound) FOR UPDATE`
	holdQueuedSend = `SELECT 1 FROM river_job WHERE kind = '` + sendJobKind + `' FOR UPDATE`
)

// deadlockCount sees a deadlock that a retry goes on to hide.
type deadlockCount struct{ seen atomic.Int32 }

func (*deadlockCount) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}

func (d *deadlockCount) TraceQueryEnd(_ context.Context, _ *pgx.Conn, end pgx.TraceQueryEndData) {
	if storekit.IsDeadlock(end.Err) {
		d.seen.Add(1)
	}
}

// threadedSend is a waiting reply to a captured mail, in a thread that a mail
// naming both conversations merges into an earlier one.
type threadedSend struct {
	fixture
	pool      *pgxpool.Pool
	deadlocks *deadlockCount
}

func newThreadedSend(t *testing.T) threadedSend {
	t.Helper()
	now := clocktest.Now(t)
	connected := func(e *integration.Env) ids.UUID { return seedSendingMailbox(t, e, repMailbox) }
	s := threadedSend{deadlocks: &deadlockCount{}}
	s.fixture = newFixtureAnswering(t, connected, func(e *integration.Env, _ ids.UUID) ids.UUID {
		for _, raw := range [][]byte{
			mailToRep(buyerAddress, now.AddDate(0, 0, -2), earlierThread, ""),
			mailToRep(buyerAddress, now.AddDate(0, 0, -1), answeredMail, ""),
		} {
			if err := captureMail(t, e, e.Pool, raw)(); err != nil {
				t.Fatalf("capturing the buyer's mail: %v", err)
			}
		}
		return ids.MustParse(e.WsScalar(t, `SELECT id::text FROM activity WHERE source_id = $1`, answeredMail))
	})
	s.assertThread(t, answeredMail)

	pool, err := testdb.OwnPoolWith(t.Context(), testdb.For(t).AppDSN, func(cfg *pgxpool.Config) {
		cfg.ConnConfig.Tracer = multitracer.New(cfg.ConnConfig.Tracer, s.deadlocks)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s.pool = pool
	return s
}

func mailToRep(from string, sent time.Time, id, references string) []byte {
	return []byte("From: " + from + "\r\nTo: " + repMailbox + "\r\nSubject: Retrofit quote\r\n" +
		"Date: " + sent.UTC().Format(time.RFC1123Z) + "\r\nMessage-ID: <" + id + ">\r\n" + references + "\r\nHello.\r\n")
}

// captureMail files raw as the rep's own Gmail mailbox does.
func captureMail(t *testing.T, e *integration.Env, pool *pgxpool.Pool, raw []byte) func() error {
	t.Helper()
	parsed, err := mailmap.Parse(raw, repMailbox)
	if err != nil {
		t.Fatalf("parsing the captured mail: %v", err)
	}
	seat := principal.WithActor(principal.WithCorrelationID(context.Background(), ids.NewV7()), principal.Principal{
		Type: principal.PrincipalConnector, ID: "connector:gmail", UserID: e.Rep1, OnBehalfOf: e.Rep1,
		Scopes: principal.NewScopeSet(principal.ScopeRead), Permissions: integration.AdminPerms,
	})
	sink := compose.NewCaptureSink(pool, compose.CaptureConfig{})
	return func() error {
		_, err := sink.Upsert(seat, parsed.ToRecord("gmail", raw))
		return err
	}
}

func (s threadedSend) withdrawal() func() error {
	svc := compose.NewUnsend(s.pool, s.send)
	return func() error {
		_, err := svc.CancelSending(s.rep, s.scheduled)
		return err
	}
}

func (s threadedSend) merge(t *testing.T, from string) func() error {
	t.Helper()
	return captureMail(t, s.e, s.pool, mailToRep(from, clocktest.Now(t), "link@planner.test",
		"References: <"+earlierThread+"> <"+answeredMail+">\r\n"))
}

func startRacer(write func() error) (<-chan error, <-chan struct{}) {
	result, returned := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(returned)
		result <- write()
	}()
	return result, returned
}

// meet stops first at the row hold locks, starts second, and lets both go once
// second waits too. beforeRelease runs in between.
func (s threadedSend) meet(t *testing.T, hold string, first, second func() error, beforeRelease func(testdb.Prober)) {
	t.Helper()
	holder, observer := integration.FreshOwnerConn(t), integration.FreshOwnerConn(t)
	held, err := holder.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release := sync.OnceFunc(func() {
		if err := held.Rollback(context.Background()); err != nil {
			t.Errorf("releasing the held row: %v", err)
		}
	})
	t.Cleanup(release)
	if tag, err := held.Exec(t.Context(), hold); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("holding the row the first path stops at: %v, %v", tag, err)
	}
	pid := int32(holder.PgConn().PID())
	firstResult, firstReturned := startRacer(first)
	testdb.AwaitQueuedBehind(t, observer, pid, 1, firstReturned, "the first path")
	secondResult, secondReturned := startRacer(second)
	testdb.AwaitQueuedBehind(t, observer, pid, 2, secondReturned, "the second path")
	beforeRelease(observer)
	release()
	if err := <-firstResult; err != nil {
		t.Errorf("the first path: %v", err)
	}
	if err := <-secondResult; err != nil {
		t.Errorf("the second path: %v", err)
	}
}

func (s threadedSend) assertThread(t *testing.T, want string) {
	t.Helper()
	if got := s.e.WsScalar(t, `SELECT a.thread_key || ' ' || o.thread_key FROM comms_outbound o JOIN activity a ON a.id = o.activity_id`); got != want+" "+want {
		t.Errorf("the mail and its delivery are in threads %q, want both in %q", got, want)
	}
}

func (s threadedSend) assertWithdrawnAndMerged(t *testing.T) {
	t.Helper()
	if row := s.read(t); row.Status != activities.ScheduledStatusCancelled {
		t.Errorf("the scheduled message reads %q, want cancelled", row.Status)
	}
	if got := s.e.WsScalar(t, `SELECT o.status || ' ' || (a.archived_at IS NOT NULL)::text FROM comms_outbound o JOIN activity a ON a.id = o.activity_id`); got != "parked true" {
		t.Errorf("delivery status and mail archived = %q, want the send withdrawn", got)
	}
	s.assertThread(t, earlierThread)
}

func TestWithdrawingASendAndMergingItsThreadNeverDeadlock(t *testing.T) {
	t.Parallel()
	for _, order := range []string{"merge first", "withdrawal first"} {
		t.Run(order, func(t *testing.T) {
			t.Parallel()
			s := newThreadedSend(t)
			hold, first, second := holdMail, s.merge(t, strangerAddress), s.withdrawal()
			if order == "withdrawal first" {
				hold, first, second = holdQueuedSend, second, first
			}
			s.meet(t, hold, first, second, func(testdb.Prober) {})
			if seen := s.deadlocks.seen.Load(); seen != 0 {
				t.Errorf("Postgres broke %d deadlocks, want none", seen)
			}
			s.assertWithdrawnAndMerged(t)
		})
	}
}

// The buyer's own mail locks their contact row before the merge, and archiving
// the withdrawn mail locks it after.
func TestAWithdrawalThatLosesToTheRecipientsNewMailStillStopsTheSend(t *testing.T) {
	t.Parallel()
	s := newThreadedSend(t)
	s.meet(t, holdQueuedSend, s.withdrawal(), s.merge(t, buyerAddress), func(observer testdb.Prober) {
		// A waiter looks for a deadlock once, so a merge that has already looked leaves the withdrawal to lose.
		testdb.WaitForContention(t, nil, "", "the merge never waited past its own deadlock check", func(ctx context.Context) (looked bool, err error) {
			err = observer.QueryRow(ctx, `SELECT count(*) = 2 FROM pg_locks l JOIN pg_stat_activity a USING (pid)
				WHERE a.datname = current_database() AND NOT l.granted
				  AND clock_timestamp() - l.waitstart > 1.5 * current_setting('deadlock_timeout')::interval`).Scan(&looked)
			return looked, err
		})
	})
	if seen := s.deadlocks.seen.Load(); seen != 1 {
		t.Errorf("Postgres broke %d deadlocks, want the one the withdrawal retries", seen)
	}
	s.assertWithdrawnAndMerged(t)
}
