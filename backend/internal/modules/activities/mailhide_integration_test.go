// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (e *factsEnv) hider() context.Context {
	ctx := principal.WithCorrelationID(context.Background(), ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.user.String(), UserID: e.user, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects:  map[string]principal.ObjectGrant{"activity": {Read: true, Update: true}},
			RowScope: principal.RowScopeAll,
		},
	})
}

func (e *factsEnv) hiddenAt(t *testing.T, id ids.UUID) (hidden, byHider bool) {
	t.Helper()
	if err := e.owner.QueryRow(context.Background(),
		`SELECT hidden_at IS NOT NULL, hidden_by IS NOT NULL FROM activity WHERE id = $1`, id).Scan(&hidden, &byHider); err != nil {
		t.Fatal(err)
	}
	return hidden, byHider
}

func (e *factsEnv) ownedBy(t *testing.T, id, seat ids.UUID) {
	t.Helper()
	e.exec(t, `INSERT INTO capture_import (activity_id, user_id, posture_at_import) VALUES ($1, $2, 'shared')`, id, seat)
}

// Only the owner of the mailbox hides or restores a thread. A reply on it is
// hidden too but carries no hider. A colleague who owns another copy of the
// thread key can neither see its subject nor restore it.
func TestOnlyTheMailboxOwnerChangesAThreadAndAReplyCarriesNoHider(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.hider()
	first := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t1', subject = 'visible to the owner' WHERE id = $1`, first)
	stranger := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t1' WHERE id = $1`, stranger)
	e.ownedBy(t, first, e.user)

	if _, err := e.store.HideMailThread(ctx, "hide-t1", "newsletter"); err != nil {
		t.Fatalf("the owner hiding the thread: %v", err)
	}
	if hidden, _ := e.hiddenAt(t, stranger); hidden {
		t.Error("a message another mailbox owns was hidden by a colleague")
	}
	reply := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t1' WHERE id = $1`, reply)
	e.ownedBy(t, reply, e.user)
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		return inheritHiddenThread(ctx, tx, ids.ActivityID{UUID: reply}, LogActivityInput{Kind: "email", ThreadKey: "hide-t1"})
	}); err != nil {
		t.Fatalf("inheriting the hidden thread: %v", err)
	}
	if hidden, byHider := e.hiddenAt(t, reply); !hidden || byHider {
		t.Errorf("reply hidden=%v hiddenByHider=%v, want hidden with no hider", hidden, byHider)
	}

	if _, err := e.store.RestoreMailThread(ctx, "hide-t1"); err != nil {
		t.Fatalf("the owner restoring: %v", err)
	}
	for _, id := range []ids.UUID{first, reply} {
		if hidden, _ := e.hiddenAt(t, id); hidden {
			t.Errorf("message %s is still hidden after the restore", id)
		}
	}
}

// A reader who owns none of a thread cannot hide it.
func TestAColleagueWhoOwnsNoMessageOfAThreadCannotHideIt(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	first := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t2' WHERE id = $1`, first)

	if _, err := e.store.HideMailThread(e.hider(), "hide-t2", ""); err == nil {
		t.Fatal("a colleague who owns no message of the thread hid it for the team")
	}
	if hidden, _ := e.hiddenAt(t, first); hidden {
		t.Error("the thread was hidden")
	}
}

// Hiding mail never takes it out of the availability retention relies on.
func TestHiddenMailStaysReachableByARetentionGate(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	id := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t3', hidden_at = now() WHERE id = $1`, id)
	var reachable bool
	if err := e.owner.QueryRow(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM activity a WHERE a.id = $1 AND `+auth.ActivityAvailableClause("a")+`)`, id).Scan(&reachable); err != nil {
		t.Fatal(err)
	}
	if !reachable {
		t.Error("a hidden message is outside the availability retention and erasure use")
	}
}

// A restricted message on a hidden thread is out of reach of its owner.
// Its thread cannot be restored through it, and its subject is never listed.
func TestARestrictedMessageOnAHiddenThreadIsNeitherListedNorRestored(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.hider()
	id := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `INSERT INTO activity_retention_evidence (activity_id, basis, qualified_at, decided_by_name, reason)
		VALUES ($1, 'controller_pin', now(), 'Controller', 'statutory retention under test')`, id)
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t4', subject = 'held for retention', hidden_at = now(), hidden_by = $2,
		       archived_at = now(), restricted_at = now(), restricted_reason = 'statutory retention',
		       restricted_until = now() + interval '1 year', retention_class = 'commercial_correspondence', retention_class_at = now()
		 WHERE id = $1`, id, e.user)
	e.ownedBy(t, id, e.user)

	if threads, err := e.store.ListHiddenMail(ctx, "", 10); err != nil || len(threads) != 0 {
		t.Fatalf("hidden list = %v, %v, want nothing", threads, err)
	}
	if _, err := e.store.RestoreMailThread(ctx, "hide-t4"); err == nil {
		t.Fatal("the owner restored a restricted message")
	}
}

// A hide queues behind a capture that holds the thread's lock. It then sees
// the reply that capture committed. The reply cannot stay visible on a hidden thread.
func TestAHideWaitsForACaptureHoldingTheThreadAndThenHidesItsReply(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.hider()
	first := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-race' WHERE id = $1`, first)
	e.ownedBy(t, first, e.user)
	reply := e.seed(t, capturedRow{kind: "email"})
	e.ownedBy(t, reply, e.user)

	locked, release := make(chan struct{}), make(chan struct{})
	captured, hidden := make(chan error, 1), make(chan error, 1)
	var once sync.Once
	letGo := func() { once.Do(func() { close(release) }) }
	t.Cleanup(func() {
		letGo()
		<-captured
	})
	go func() {
		captured <- e.store.tx(ctx, func(tx pgx.Tx) error {
			if err := storekit.WaitThreadKeysTx(ctx, tx, []string{"hide-race"}); err != nil {
				return err
			}
			close(locked)
			<-release
			_, err := tx.Exec(ctx, `UPDATE activity SET thread_key = 'hide-race' WHERE id = $1`, reply)
			return err
		})
	}()
	select {
	case <-locked:
	case err := <-captured:
		t.Fatalf("the capture failed before it held the thread: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the capture never took the thread lock")
	}
	go func() {
		_, err := e.store.HideMailThread(ctx, "hide-race", "")
		hidden <- err
	}()
	e.waitForAdvisoryLockWaiter(t, hidden)
	letGo()
	if err := <-captured; err != nil {
		t.Fatalf("the capture: %v", err)
	}
	if err := <-hidden; err != nil {
		t.Fatalf("the hide: %v", err)
	}
	if isHidden, _ := e.hiddenAt(t, reply); !isHidden {
		t.Error("the reply captured while the hide waited stayed visible on a hidden thread")
	}
}

// waitForAdvisoryLockWaiter returns once a backend waits on an advisory lock,
// and fails if the hide finishes first or no backend waits before the deadline.
func (e *factsEnv) waitForAdvisoryLockWaiter(t *testing.T, hidden chan error) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-hidden:
			t.Fatalf("the hide finished without waiting for the capture (err %v)", err)
		default:
		}
		var waiting bool
		if err := e.owner.QueryRow(context.Background(),
			`SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
			   AND pid IN (SELECT pid FROM pg_stat_activity WHERE datname = current_database()))`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the hide never waited for the thread lock")
}

// A reviewed page over the limit is refused before any thread lock is queued.
func TestAnOversizedActivationIsRefusedBeforeItWaitsForThreadLocks(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := principal.WithActor(e.hider(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.user.String(), UserID: e.user, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"},
			Objects:  map[string]principal.ObjectGrant{"data_task": {Read: true, Update: true}},
			RowScope: principal.RowScopeAll,
		},
	})
	keys := make([]string, MailHidePageMax+1)
	for i := range keys {
		keys[i] = "oversized-" + strconv.Itoa(i)
	}
	if _, err := e.store.ActivateMailHide(ctx, false, MailHideScopeThread, keys, "stale", ""); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("an oversized activation: got %v, want an invalid argument", err)
	}
}
