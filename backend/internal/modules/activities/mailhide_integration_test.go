// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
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
	captured, done := make(chan error, 1), make(chan struct{})
	var hideErr error
	workerDone := make(chan struct{})
	var once sync.Once
	letGo := func() { once.Do(func() { close(release) }) }
	t.Cleanup(func() {
		letGo()
		<-workerDone
	})
	go func() {
		defer close(workerDone)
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
	}
	go func() {
		_, hideErr = e.store.HideMailThread(ctx, "hide-race", "")
		close(done)
	}()
	testdb.WaitForContention(t, done, "the hide finished without waiting for the capture",
		"the hide never waited for the thread lock", func(ctx context.Context) (bool, error) {
			var waiting bool
			err := e.owner.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks l
				  JOIN pg_stat_activity a ON a.pid = l.pid
				 WHERE NOT l.granted AND l.locktype = 'advisory' AND a.datname = current_database())`).Scan(&waiting)
			return waiting, err
		})
	letGo()
	if err := <-captured; err != nil {
		t.Fatalf("the capture: %v", err)
	}
	<-done
	if hideErr != nil {
		t.Fatalf("the hide: %v", hideErr)
	}
	if isHidden, _ := e.hiddenAt(t, reply); !isHidden {
		t.Error("the reply captured while the hide waited stayed visible on a hidden thread")
	}
}

// A reviewed page over the limit is refused before any thread lock is queued,
// even when a capture holds one of its threads.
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
	locked, release, workerDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
	held := make(chan error, 1)
	var once sync.Once
	letGo := func() { once.Do(func() { close(release) }) }
	t.Cleanup(func() {
		letGo()
		<-workerDone
	})
	go func() {
		defer close(workerDone)
		held <- e.store.tx(ctx, func(tx pgx.Tx) error {
			if err := storekit.WaitThreadKeysTx(ctx, tx, keys[:1]); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	select {
	case <-locked:
	case err := <-held:
		t.Fatalf("the holder failed before it held the thread: %v", err)
	}
	bounded, cancel := context.WithTimeout(ctx, testdb.ProbeBudget)
	defer cancel()
	_, err := e.store.ActivateMailHide(bounded, false, MailHideScopeThread, keys, "stale", "")
	if !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("an oversized activation while a thread is held: got %v, want an invalid argument before any wait", err)
	}
}

// A list that adds hidden mail marks each hidden message, and a restored one
// loses its mark.
func TestAListWithHiddenMailMarksOnlyTheHiddenMessages(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.hider()
	hidden := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t5' WHERE id = $1`, hidden)
	e.ownedBy(t, hidden, e.user)
	visible := e.seed(t, capturedRow{kind: "email"})
	e.exec(t, `UPDATE activity SET thread_key = 'hide-t6' WHERE id = $1`, visible)

	if _, err := e.store.HideMailThread(ctx, "hide-t5", "newsletter"); err != nil {
		t.Fatalf("the owner hiding the thread: %v", err)
	}
	marks := e.hiddenMarks(ctx, t)
	if mark, listed := marks[hidden]; !listed || mark == nil || !*mark {
		t.Errorf("hidden message listed=%v mail_hidden=%v, want listed and true", listed, mark)
	}
	if mark, listed := marks[visible]; !listed || mark != nil {
		t.Errorf("visible message listed=%v mail_hidden=%v, want listed and absent", listed, mark)
	}

	if _, err := e.store.RestoreMailThread(ctx, "hide-t5"); err != nil {
		t.Fatalf("the owner restoring: %v", err)
	}
	if mark, listed := e.hiddenMarks(ctx, t)[hidden]; !listed || mark != nil {
		t.Errorf("restored message listed=%v mail_hidden=%v, want listed and absent", listed, mark)
	}
}

// hiddenMarks is mail_hidden for each message on a list asked with hidden mail.
func (e *factsEnv) hiddenMarks(ctx context.Context, t *testing.T) map[ids.UUID]*bool {
	t.Helper()
	rows, _, err := e.store.ListActivities(ctx, ListActivitiesInput{IncludeHidden: true})
	if err != nil {
		t.Fatalf("listing with hidden mail: %v", err)
	}
	marks := make(map[ids.UUID]*bool, len(rows))
	for _, row := range rows {
		marks[ids.UUID(row.Id)] = row.MailHidden
	}
	return marks
}

// copyOf files one mailbox's copy of a mail. Copies with one message id fold
// on a collapsed list when they share now, and age says which was filed first.
func (e *factsEnv) copyOf(t *testing.T, now time.Time, message, seat, thread string, age time.Duration) ids.UUID {
	t.Helper()
	id := e.seed(t, capturedRow{kind: "email"})
	source := message + "@customer.test"
	if seat != "" {
		source += connector.MailSeatMarker + seat
	}
	e.exec(t, `UPDATE activity SET source_system = 'email', source_id = $2, thread_key = $3, subject = $4, body = 'Hello',
		       direction = 'inbound', counterparty_email = 'buyer@customer.test', occurred_at = $5, created_at = $6
		 WHERE id = $1`, id, source, thread, message, now.Add(-24*time.Hour), now.Add(-age))
	return id
}

// A mail hidden in one mailbox and visible in another is two rows, whichever
// copy was filed first. Copies in the same state still fold into one.
func TestAHiddenCopyNeverSharesARowWithAVisibleOne(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.hider()
	now, mine := clocktest.Now(t), e.user.String()
	hiddenFirst := e.copyOf(t, now, "hidden-first", mine, "fold-1", time.Hour)
	visibleSecond := e.copyOf(t, now, "hidden-first", "", "fold-1", time.Minute)
	hiddenSecond := e.copyOf(t, now, "hidden-second", "", "fold-2", time.Minute)
	visibleFirst := e.copyOf(t, now, "hidden-second", "a-colleague", "fold-2", time.Hour)
	bothHidden := e.copyOf(t, now, "both-hidden", mine, "fold-3", time.Hour)
	alsoHidden := e.copyOf(t, now, "both-hidden", "", "fold-3", time.Minute)
	bothVisible := e.copyOf(t, now, "both-visible", mine, "fold-4", time.Hour)
	alsoVisible := e.copyOf(t, now, "both-visible", "", "fold-4", time.Minute)
	for _, id := range []ids.UUID{hiddenFirst, hiddenSecond, bothHidden, alsoHidden} {
		e.ownedBy(t, id, e.user)
	}
	for _, thread := range []string{"fold-1", "fold-2", "fold-3"} {
		if _, err := e.store.HideMailThread(ctx, thread, "newsletter"); err != nil {
			t.Fatalf("hiding %s: %v", thread, err)
		}
	}

	type shown struct {
		hidden bool
		others []ids.UUID
	}
	want := map[ids.UUID]shown{
		hiddenFirst: {hidden: true}, visibleSecond: {},
		hiddenSecond: {hidden: true}, visibleFirst: {},
		bothHidden:  {hidden: true, others: []ids.UUID{alsoHidden}},
		bothVisible: {others: []ids.UUID{alsoVisible}},
	}
	// Under a bound of four of the eight copies the read widens to every candidate.
	for name, bounds := range map[string][]int{"default bound": nil, "a bound that must widen": {4, 0}} {
		rows, _, err := e.store.ListActivities(ctx, ListActivitiesInput{CollapseSeatCopies: true, IncludeHidden: true, foldBounds: bounds})
		if err != nil {
			t.Fatalf("%s: listing: %v", name, err)
		}
		got := map[ids.UUID]shown{}
		for _, row := range rows {
			one := shown{hidden: row.MailHidden != nil && *row.MailHidden}
			for _, id := range derefUUIDs(row.CopyIds) {
				one.others = append(one.others, ids.UUID(id))
			}
			got[ids.UUID(row.Id)] = one
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: rows = %v, want %v", name, got, want)
		}
	}
}

// A page boundary between a hidden copy and a visible one shows each once.
func TestPagingShowsAHiddenCopyAndAVisibleOneOnceEach(t *testing.T) {
	t.Parallel()
	e := setupFacts(t)
	ctx := e.hider()
	now := clocktest.Now(t)
	hidden := e.copyOf(t, now, "paged", e.user.String(), "fold-5", time.Hour)
	visible := e.copyOf(t, now, "paged", "", "fold-5", time.Minute)
	e.ownedBy(t, hidden, e.user)
	if _, err := e.store.HideMailThread(ctx, "fold-5", ""); err != nil {
		t.Fatal(err)
	}
	seen := map[ids.UUID]int{}
	in := ListActivitiesInput{CollapseSeatCopies: true, IncludeHidden: true, Limit: new(1)}
	for range 3 {
		rows, page, err := e.store.ListActivities(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			seen[ids.UUID(row.Id)]++
		}
		if !page.HasMore {
			break
		}
		in.Cursor = &page.NextCursor
	}
	if want := map[ids.UUID]int{hidden: 1, visible: 1}; !reflect.DeepEqual(seen, want) {
		t.Errorf("the walk showed %v, want %v", seen, want)
	}
}

// Hidden invitation mail keeps its own row beside the meeting it belongs to,
// or the thread could not be restored there. The visible mail still folds.
func TestHiddenInvitationMailIsNotFoldedOntoItsMeeting(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	h := e.invitedHistory(t)
	e.exec(t, `UPDATE activity SET thread_key = 'invite-1', source_system = 'email' WHERE id = $1`, h.received)
	e.exec(t, `INSERT INTO capture_import (activity_id, user_id, posture_at_import) VALUES ($1, $2, 'shared')`, h.received, e.rep)
	reader, ok := principal.Actor(e.followUpReader())
	if !ok {
		t.Fatal("the fixture has no reader")
	}
	reader.SeatType = principal.SeatFull
	reader.Permissions.Objects["activity"] = principal.ObjectGrant{Read: true, Update: true}
	ctx := principal.WithActor(e.followUpReader(), reader)
	store := handledStore(e)
	if _, err := store.HideMailThread(ctx, "invite-1", ""); err != nil {
		t.Fatal(err)
	}
	rows, _, err := store.ListActivities(ctx, ListActivitiesInput{
		EntityType: new("contact"), EntityID: &h.contact, CollapseSeatCopies: true, IncludeHidden: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	marked := map[ids.UUID]bool{}
	for _, row := range rows {
		marked[ids.UUID(row.Id)] = row.MailHidden != nil && *row.MailHidden
	}
	if hidden, listed := marked[h.received]; !listed || !hidden {
		t.Errorf("hidden invitation listed=%v mail_hidden=%v, want both", listed, hidden)
	}
	if _, listed := marked[h.sent]; listed {
		t.Error("the visible invitation is its own row beside its meeting")
	}
}
