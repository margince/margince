// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	loggedThread  = "log-race"
	loggedAddress = "buyer@customer.example"
)

func (e *factsEnv) logger() context.Context {
	ctx := e.hider()
	actor, _ := principal.Actor(ctx)
	actor.Permissions.Objects = map[string]principal.ObjectGrant{"activity": {Create: true, Read: true, Update: true}}
	return principal.WithActor(ctx, actor)
}

func (e *factsEnv) loggedReply(answers *ids.UUID) LogActivityInput {
	subject := "logged by hand"
	in := LogActivityInput{Kind: "email", Subject: &subject, Source: "manual", CounterpartyEmail: loggedAddress, InReplyTo: answers}
	if answers == nil {
		in.ThreadKey = loggedThread
	}
	return in
}

func (e *factsEnv) mailToHide(t *testing.T) ids.UUID {
	t.Helper()
	first := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = $2, counterparty_email = $3 WHERE id = $1`, first, loggedThread, loggedAddress)
	e.ownedBy(t, first, e.user)
	return first
}

// waitFor returns once a backend of this database waits for a lock of the type.
func (e *factsEnv) waitFor(t *testing.T, lockType string, returned <-chan struct{}, who string) {
	t.Helper()
	testdb.WaitForContention(t, returned, who+" finished without waiting", who+" never waited",
		func(ctx context.Context) (bool, error) {
			var waiting bool
			err := e.owner.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks l
				  JOIN pg_stat_activity a ON a.pid = l.pid
				 WHERE NOT l.granted AND l.locktype = $1 AND a.datname = current_database())`, lockType).Scan(&waiting)
			return waiting, err
		})
}

// inBackground runs one racer. The channel closes when it returns, and the
// answer is safe to read after that.
func inBackground(t *testing.T, run func() error) (returned <-chan struct{}, answer *error) {
	t.Helper()
	done, err := make(chan struct{}), new(error)
	go func() {
		defer close(done)
		*err = run()
	}()
	t.Cleanup(func() { <-done })
	return done, err
}

// holdOpen runs write in a transaction that stays open until commit is called.
func (e *factsEnv) holdOpen(ctx context.Context, t *testing.T, write func(pgx.Tx) error) (commit func()) {
	t.Helper()
	written, release := make(chan struct{}), make(chan struct{})
	returned, err := inBackground(t, func() error {
		return e.store.tx(ctx, func(tx pgx.Tx) error {
			if err := write(tx); err != nil {
				return err
			}
			close(written)
			<-release
			return nil
		})
	})
	open := true
	commit = func() {
		if open {
			open = false
			close(release)
		}
		<-returned
		if *err != nil {
			t.Errorf("the held transaction: %v", *err)
		}
	}
	t.Cleanup(commit)
	select {
	case <-written:
	case <-returned:
		t.Fatalf("the held transaction failed before it was open: %v", *err)
	}
	return commit
}

// logDuringHide logs an email while a real hide of its thread is still open. It
// lets the hide finish once the log waits for it, and answers what the log said.
func (e *factsEnv) logDuringHide(ctx context.Context, t *testing.T, first ids.UUID, in LogActivityInput) (ids.UUID, error) {
	t.Helper()
	// The hide holds its thread and then waits for this row, so it stays open.
	letHideFinish := e.holdOpen(ctx, t, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT 1 FROM activity WHERE id = $1 FOR UPDATE`, first)
		return err
	})
	hidden, hideErr := inBackground(t, func() error {
		_, err := e.store.HideMailThread(ctx, loggedThread, "")
		return err
	})
	t.Cleanup(letHideFinish) // Runs before the racer is awaited, so a failure cannot leave it blocked.
	e.waitFor(t, "transactionid", hidden, "the hide")

	var reply ids.UUID
	logged, logErr := inBackground(t, func() error {
		out, _, err := e.store.LogActivity(ctx, in)
		reply = ids.UUID(out.Id)
		return err
	})
	t.Cleanup(letHideFinish)
	e.waitFor(t, "advisory", logged, "the log")
	letHideFinish()

	<-hidden
	<-logged
	if *hideErr != nil {
		t.Fatalf("the hide: %v", *hideErr)
	}
	return reply, *logErr
}

func TestAnEmailLoggedDuringAHideWaitsAndIsHidden(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.logger()
	first := e.mailToHide(t)

	reply, err := e.logDuringHide(ctx, t, first, e.loggedReply(nil))

	if err != nil {
		t.Fatalf("the log: %v", err)
	}
	for _, id := range []ids.UUID{first, reply} {
		if got, _ := e.hiddenAt(t, id); !got {
			t.Errorf("message %s stayed visible on the hidden thread", id)
		}
	}
}

func TestAReplyLoggedDuringAHideWaitsAndIsRefusedOnceItsMailIsHidden(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.logger()
	first := e.mailToHide(t)

	_, err := e.logDuringHide(ctx, t, first, e.loggedReply(&first))

	var refused *ThreadFieldError
	if !errors.As(err, &refused) || refused.Field != fieldInReplyTo {
		t.Errorf("the log = %v, want the replied mail refused as unreadable", err)
	}
}

func TestAHideDuringALoggedEmailWaitsAndHidesIt(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.logger()
	first := e.mailToHide(t)
	var reply ids.UUID
	commitLog := e.holdOpen(ctx, t, func(tx pgx.Tx) error {
		out, _, err := e.store.LogActivityTx(ctx, tx, e.loggedReply(nil))
		reply = ids.UUID(out.Id)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO capture_import (activity_id, user_id, posture_at_import) VALUES ($1, $2, 'shared')`, reply, e.user)
		return err
	})

	hidden, hideErr := inBackground(t, func() error {
		_, err := e.store.HideMailThread(ctx, loggedThread, "")
		return err
	})
	t.Cleanup(commitLog)
	e.waitFor(t, "advisory", hidden, "the hide")
	commitLog()

	<-hidden
	if *hideErr != nil {
		t.Fatal(*hideErr)
	}
	for _, id := range []ids.UUID{first, reply} {
		if got, _ := e.hiddenAt(t, id); !got {
			t.Errorf("message %s stayed visible on the hidden thread", id)
		}
	}
}
