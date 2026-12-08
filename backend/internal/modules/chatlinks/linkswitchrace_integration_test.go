// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatlinks

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A Dispact link still in its transaction when an administrator switches the
// service away from Dispact is ended by the switch. No live link is left on
// the archived connection, and the record links again on the new service.
func TestADispactLinkInFlightDuringAServiceSwitchIsEndedByIt(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	ctx := context.Background()
	connection := linkConnection(t, e)

	// The second session holds the lock insertLink takes after it checked the
	// connection, so the link waits there.
	gate := lockSession(t)
	if _, err := gate.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, connection.String()+":team-acme"); err != nil {
		t.Fatal(err)
	}
	linked := startLink(e)
	waitForLockWait(t, e, "advisory", linked)

	admin := switchAdmin(e)
	selected, err := e.store.SelectMessengerProvider(admin, "slack")
	if err != nil {
		t.Fatal(err)
	}
	archived := archiveInSession(t, connection)
	waitForLockWait(t, e, "transactionid", linked)
	if err := gate.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := linked.wait(); err != nil {
		t.Fatalf("the link that started first = %v, want it to commit", err)
	}
	if err := <-archived; err != nil {
		t.Fatalf("archive the connection: %v", err)
	}
	if err := e.store.EndProviderLinks(admin, "dispact", selected); err != nil {
		t.Fatal(err)
	}
	requireNoLinkOnTheArchivedConnection(admin, t, e)
}

// A Dispact link that starts while the switch archives the connection waits
// for the archive and is then refused as not connected.
func TestADispactLinkStartedDuringAServiceSwitchIsRefused(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	ctx := context.Background()
	connection := linkConnection(t, e)

	archive := lockSession(t)
	if _, err := archive.Exec(ctx, `SELECT id FROM channel_connection WHERE id=$1 FOR UPDATE`, connection); err != nil {
		t.Fatal(err)
	}
	if _, err := archive.Exec(ctx, `UPDATE channel_connection SET status='disconnected', archived_at=now() WHERE id=$1`, connection); err != nil {
		t.Fatal(err)
	}
	linked := startLink(e)
	waitForLockWait(t, e, "transactionid", linked)
	if err := archive.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := linked.wait(); !errors.Is(err, ErrBotNotConnected) {
		t.Fatalf("a link that waited for the archive = %v, want ErrBotNotConnected", err)
	}
	requireNoLinkOnTheArchivedConnection(switchAdmin(e), t, e)
}

func linkConnection(t *testing.T, e *linkEnv) ids.UUID {
	t.Helper()
	var connection ids.UUID
	if err := e.owner.QueryRow(context.Background(), `SELECT id FROM channel_connection`).Scan(&connection); err != nil {
		t.Fatal(err)
	}
	return connection
}

// lockSession is a transaction on its own connection, rolled back at cleanup
// unless the test commits it.
func lockSession(t *testing.T) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, testdb.For(t).OwnerDSN)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("rolling back the lock session: %v", err)
		}
		if err := conn.Close(ctx); err != nil {
			t.Errorf("closing the lock session: %v", err)
		}
	})
	return tx
}

// linkRun is a Link call on its own goroutine. done closes when it returned.
type linkRun struct {
	done chan struct{}
	err  error
}

func (r *linkRun) wait() error {
	<-r.done
	return r.err
}

func startLink(e *linkEnv) *linkRun {
	no := false
	run := &linkRun{done: make(chan struct{})}
	go func() {
		defer close(run.done)
		_, run.err = e.store.Link(e.seat(e.rep), RecordDeal, e.deal, LinkRequest{Mode: ModeExisting, Channel: "team-acme", SummarizeHistory: &no})
	}()
	return run
}

// archiveInSession runs what capture's archiveDisconnected does to the row, on
// its own connection, and reports when it committed.
func archiveInSession(t *testing.T, connection ids.UUID) <-chan error {
	t.Helper()
	archive := lockSession(t)
	done := make(chan error, 1)
	go func() {
		ctx := context.Background()
		if _, err := archive.Exec(ctx, `SELECT id FROM channel_connection WHERE id=$1 AND archived_at IS NULL FOR UPDATE`, connection); err != nil {
			done <- err
			return
		}
		if _, err := archive.Exec(ctx, `UPDATE channel_connection SET status='disconnected', archived_at=now() WHERE id=$1`, connection); err != nil {
			done <- err
			return
		}
		done <- archive.Commit(ctx)
	}()
	return done
}

// waitForLockWait returns once a session waits on a lock of the kind.
func waitForLockWait(t *testing.T, e *linkEnv, kind string, linked *linkRun) {
	t.Helper()
	testdb.WaitForContention(t, linked.done, "the link finished before the "+kind+" wait it should meet",
		"no session waited on a "+kind+" lock", func(ctx context.Context) (bool, error) {
			var waiting bool
			err := e.owner.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE NOT granted AND locktype = $1)`, kind).Scan(&waiting)
			return waiting, err
		})
}

func switchAdmin(e *linkEnv) context.Context {
	return e.seatWith(e.rep, principal.RowScopeAll, map[string]principal.ObjectGrant{"channel_connection": {Read: true, Delete: true}})
}

func requireNoLinkOnTheArchivedConnection(admin context.Context, t *testing.T, e *linkEnv) {
	t.Helper()
	if live := e.count(t, `SELECT count(*) FROM chat_link l JOIN channel_connection c ON c.id = l.connection_id
		WHERE l.archived_at IS NULL AND c.archived_at IS NOT NULL`); live != 0 {
		t.Fatalf("live links on an archived connection: %d", live)
	}
	providers, err := e.store.MessengerProviders(admin)
	if err != nil || slices.Contains(providers, "dispact") {
		t.Fatalf("providers in use = %v, %v; want no dispact", providers, err)
	}
}
