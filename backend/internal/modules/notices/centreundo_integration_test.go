// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package notices

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestUndoRestoresExactlyWhatThePressSettled(t *testing.T) {
	t.Parallel()
	e := setupNotices(t)
	reader := e.asUser(e.recipient)
	if _, err := e.store.SaveNotificationPreference(reader, classAutomation, DeliveryOff); err != nil {
		t.Fatalf("switching a class off: %v", err)
	}
	readBefore := e.seedNotice(t, e.recipient, "Read before the press")
	if err := e.store.MarkRead(reader, readBefore); err != nil {
		t.Fatalf("settling one notice: %v", err)
	}
	shown := e.seedNotice(t, e.recipient, "On the badge")
	ownMove := e.seedOwnStageMove(t)
	muted, err := e.store.Create(e.engineCtx(), NewNotice{Recipient: e.recipient, Kind: "automation", Subject: "Muted"})
	if err != nil {
		t.Fatalf("raising the muted notice: %v", err)
	}
	wasUnread := e.unreadIDs(t, e.recipient)

	press := e.markAllRead(t, e.recipient)
	if press.Shown != 1 {
		t.Errorf("the press shows %d notices marked read, want the 1 on the badge", press.Shown)
	}
	arrived := e.seedNotice(t, e.recipient, "Arrived after the press")
	e.undo(t, e.recipient, press.ID)

	want := sortedIDs(append(slices.Clone(wasUnread), arrived))
	if got := e.unreadIDs(t, e.recipient); !slices.Equal(got, want) {
		t.Errorf("unread after the undo: %v, want %v (shown %s, own move %s, muted %s, arrived since %s) without %s, read before",
			got, want, shown, ownMove, muted, arrived, readBefore)
	}
	// The notice that arrived since was unread before the undo too.
	entry := e.newestSeatEntry(t, e.recipient)
	if entry.unreadBefore != 1 || entry.unreadAfter != 4 || entry.count != 3 || entry.undid != press.ID.String() {
		t.Errorf("the undo's audit entry is %+v, want 1 unread before, 4 after, 3 moved, undoing %s", entry, press.ID)
	}
	if n := e.count(t, `
		SELECT count(*) FROM event_outbox
		 WHERE envelope->>'type' = 'notice.read' AND envelope->'entity'->>'id' = $1`, e.recipient.String()); n != 1 {
		t.Errorf("%d notice.read events, want only the one the single settle announced", n)
	}
}

func TestASecondUndoMovesNothingAndIsNotAudited(t *testing.T) {
	t.Parallel()
	e := setupNotices(t)
	kept := e.seedNotice(t, e.recipient, "Read again after the undo")
	e.seedNotice(t, e.recipient, "Left unread")
	press := e.markAllRead(t, e.recipient)
	e.undo(t, e.recipient, press.ID)
	if err := e.store.MarkRead(e.asUser(e.recipient), kept); err != nil {
		t.Fatalf("settling one notice again: %v", err)
	}
	unread, entries := e.unreadIDs(t, e.recipient), e.seatEntries(t, e.recipient)

	e.undo(t, e.recipient, press.ID)

	if got := e.unreadIDs(t, e.recipient); !slices.Equal(got, unread) {
		t.Errorf("a second undo left %v unread, want %v", got, unread)
	}
	if got := e.seatEntries(t, e.recipient); got != entries {
		t.Errorf("a second undo wrote %d audit entries, want none", got-entries)
	}
}

func TestTwoUndosAtOnceMoveTheSetOnce(t *testing.T) {
	t.Parallel()
	e := setupNotices(t)
	for range 5 {
		e.seedNotice(t, e.recipient, "Settled together")
	}
	want := e.unreadIDs(t, e.recipient)
	press := e.markAllRead(t, e.recipient)
	before := e.seatEntries(t, e.recipient)

	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { errs[i] = e.store.UndoMarkAllRead(e.asUser(e.recipient), press.ID) })
	}
	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		t.Fatalf("undoing one press several times at once: %v", err)
	}
	if got := e.unreadIDs(t, e.recipient); !slices.Equal(got, want) {
		t.Errorf("unread after the undos: %v, want %v", got, want)
	}
	if got := e.seatEntries(t, e.recipient) - before; got != 1 {
		t.Errorf("the undos wrote %d audit entries, want the 1 that moved the set", got)
	}
}

func TestEachPressIsUndoneByItsOwnID(t *testing.T) {
	t.Parallel()
	e := setupNotices(t)
	e.seedNotice(t, e.recipient, "Settled twice")
	first := e.markAllRead(t, e.recipient)
	e.undo(t, e.recipient, first.ID)
	e.seedNotice(t, e.recipient, "Settled once")
	want := e.unreadIDs(t, e.recipient)
	second := e.markAllRead(t, e.recipient)
	if second.ID == first.ID {
		t.Fatalf("both presses answered %s", first.ID)
	}

	e.undo(t, e.recipient, first.ID)
	if got := e.unreadIDs(t, e.recipient); len(got) != 0 {
		t.Errorf("the first press's id reopened %v, which the second press settled", got)
	}
	e.undo(t, e.recipient, second.ID)
	if got := e.unreadIDs(t, e.recipient); !slices.Equal(got, want) {
		t.Errorf("the second press's undo left %v unread, want %v", got, want)
	}
}

func TestAnUndoneNoticeIsNotMailedAgain(t *testing.T) {
	t.Parallel()
	e := setupNotices(t)
	mailed := e.seedNotice(t, e.recipient, "Already mailed")
	if _, claimed, err := e.store.ClaimEmailAttempt(e.engineCtx(), mailed); err != nil || !claimed {
		t.Fatalf("claiming the notice's one email: claimed=%v, err=%v", claimed, err)
	}
	press := e.markAllRead(t, e.recipient)
	e.undo(t, e.recipient, press.ID)

	if got := e.unreadIDs(t, e.recipient); !slices.Equal(got, []ids.UUID{mailed}) {
		t.Fatalf("unread after the undo: %v, want the mailed notice %s", got, mailed)
	}
	if _, claimed, err := e.store.ClaimEmailAttempt(e.engineCtx(), mailed); err != nil || claimed {
		t.Errorf("claiming the undone notice's email: claimed=%v, err=%v; its one email was already spent", claimed, err)
	}
}

func TestUndoRefusesWhatIsNotTheReadersOwnPress(t *testing.T) {
	t.Parallel()
	e := setupNotices(t)
	reader := e.asUser(e.recipient)
	e.seedNotice(t, e.recipient, "Mine")
	e.seedNotice(t, e.other, "Theirs")
	mine, theirs := e.markAllRead(t, e.recipient), e.markAllRead(t, e.other)
	if _, err := e.store.SaveNotificationPreference(reader, classAutomation, DeliveryOff); err != nil {
		t.Fatalf("changing a setting: %v", err)
	}
	var otherEntry ids.UUID
	if err := e.owner.QueryRow(context.Background(), `
		SELECT id FROM audit_log
		 WHERE entity_type = 'user' AND entity_id = $1 AND after->>'read_all' IS NULL
		 ORDER BY occurred_at DESC LIMIT 1`, e.recipient).Scan(&otherEntry); err != nil {
		t.Fatalf("finding an audit entry that is no press: %v", err)
	}

	for _, tc := range []struct {
		name  string
		ctx   context.Context
		press ids.UUID
		want  error
	}{
		{"an unknown id", reader, ids.NewV7(), apperrors.ErrNotFound},
		{"a colleague's press", reader, theirs.ID, apperrors.ErrNotFound},
		{"an audit entry that is no press", reader, otherEntry, apperrors.ErrNotFound},
		{"an agent with no user it acts for", e.asAgentFor(e.recipient), mine.ID, apperrors.ErrPermissionDenied},
		{"the automation engine", e.engineCtx(), mine.ID, apperrors.ErrPermissionDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := e.store.UndoMarkAllRead(tc.ctx, tc.press)
			if !errors.Is(err, tc.want) {
				t.Errorf("UndoMarkAllRead = %v, want %v", err, tc.want)
			}
			// The client reads a miss's words, and they may not tell the misses apart.
			if errors.Is(tc.want, apperrors.ErrNotFound) && err != nil && err.Error() != apperrors.ErrNotFound.Error() {
				t.Errorf("the miss says %q, want %q", err, apperrors.ErrNotFound)
			}
		})
	}
	for _, seat := range []ids.UserID{e.recipient, e.other} {
		if got := e.unreadIDs(t, seat); len(got) != 0 {
			t.Errorf("a refused undo reopened %v", got)
		}
	}
}

func TestANoticeTakenBackSinceThePressStaysHiddenAfterUndo(t *testing.T) {
	t.Parallel()
	e := setupNotices(t)
	const key = "team:taken-back-since"
	takenBack, err := e.store.Create(e.engineCtx(), NewNotice{
		Recipient: e.recipient, Kind: KindMeetingTeamRequest, Subject: "Ada added you to the booking link", DedupeKey: key,
	})
	if err != nil {
		t.Fatalf("raising the notice: %v", err)
	}
	live := e.seedNotice(t, e.recipient, "Still asked")
	press := e.markAllRead(t, e.recipient)
	if err := e.store.db.Tx(e.engineCtx(), func(tx pgx.Tx) error {
		_, err := e.store.Retract(e.engineCtx(), tx, key)
		return err
	}); err != nil {
		t.Fatalf("taking the notice back: %v", err)
	}
	e.undo(t, e.recipient, press.ID)

	page, err := e.store.ListFor(e.asUser(e.recipient), 10, "")
	if err != nil {
		t.Fatalf("ListFor: %v", err)
	}
	if got := itemIDs(page); !slices.Equal(got, []ids.UUID{live}) || page.UnreadCount != 1 {
		t.Errorf("the centre lists %v with %d unread, want only %s", got, page.UnreadCount, live)
	}
	if _, claimed, err := e.store.ClaimEmailAttempt(e.engineCtx(), takenBack); err != nil || claimed {
		t.Errorf("claiming the taken-back notice's email: claimed=%v, err=%v; want nothing claimed", claimed, err)
	}
}

func TestAnUndoLeavesAnAnnouncementHandedOverSinceThePress(t *testing.T) {
	t.Parallel()
	e := setupNotices(t)
	announce := func(key, subject string) NewNotice {
		return NewNotice{Recipient: e.recipient, Kind: KindApprovalPending, Subject: subject, DedupeKey: key}
	}
	for _, key := range []string{"approval:read-again", "approval:waiting"} {
		if _, err := e.store.Create(e.engineCtx(), announce(key, "Asked first")); err != nil {
			t.Fatalf("raising %s: %v", key, err)
		}
	}
	plain := e.seedNotice(t, e.recipient, "Never handed over")
	press := e.markAllRead(t, e.recipient)
	readAgain := e.handOverAndBack(t, announce("approval:read-again", "Asked again"))
	waiting := e.handOverAndBack(t, announce("approval:waiting", "Asked again"))
	if err := e.store.MarkRead(e.asUser(e.recipient), readAgain); err != nil {
		t.Fatalf("settling the notice handed back: %v", err)
	}

	e.undo(t, e.recipient, press.ID)

	if got, want := e.unreadIDs(t, e.recipient), sortedIDs([]ids.UUID{plain, waiting}); !slices.Equal(got, want) {
		t.Errorf("unread after the undo: %v, want %v without %s, read since", got, want, readAgain)
	}
	if entry := e.newestSeatEntry(t, e.recipient); entry.count != 1 || entry.unreadBefore != 1 {
		t.Errorf("the undo's audit entry is %+v, want only the notice nobody handed over moved", entry)
	}
	if n := e.count(t, `
		SELECT count(*) FROM notice
		 WHERE recipient_user_id = $1 AND subject = 'Asked again' AND retracted_at IS NULL`, e.recipient); n != 2 {
		t.Errorf("%d announcements stand as the hand-over wrote them, want 2", n)
	}
}

func TestTheApprovalBurstDoesNotTakeAnUndoneNoticeAlreadyMailed(t *testing.T) {
	t.Parallel()
	e := setupNotices(t)
	approval := func(subject string) ids.UUID {
		id, err := e.store.Create(e.engineCtx(), NewNotice{Recipient: e.recipient, Kind: KindApprovalPending, Subject: subject})
		if err != nil {
			t.Fatalf("raising %q: %v", subject, err)
		}
		return id
	}
	firstID, mailed, waiting := approval("First"), approval("Mailed"), approval("Waiting")
	if _, claimed, err := e.store.ClaimEmailAttempt(e.engineCtx(), mailed); err != nil || !claimed {
		t.Fatalf("claiming the notice's one email: claimed=%v, err=%v", claimed, err)
	}
	press := e.markAllRead(t, e.recipient)
	e.undo(t, e.recipient, press.ID)

	first, claimed, err := e.store.ClaimEmailAttempt(e.engineCtx(), firstID)
	if err != nil || !claimed {
		t.Fatalf("claiming the first mail: claimed=%v, err=%v", claimed, err)
	}
	burst, err := e.store.ClaimApprovalBurst(e.engineCtx(), first, time.Hour)
	if err != nil {
		t.Fatalf("claiming the burst: %v", err)
	}
	if len(burst) != 1 || burst[0].Notice.ID != waiting {
		t.Errorf("the burst claimed %+v, want only %s and never %s, mailed before the press", burst, waiting, mailed)
	}
}

// handOverAndBack moves one announcement to a colleague and back again.
func (e *noticeEnv) handOverAndBack(t *testing.T, in NewNotice) ids.UUID {
	t.Helper()
	var back ids.UUID
	if err := e.store.db.Tx(e.engineCtx(), func(tx pgx.Tx) error {
		away := in
		away.Recipient = e.other
		if _, err := e.store.HandOverTx(e.engineCtx(), tx, away); err != nil {
			return err
		}
		var err error
		back, err = e.store.HandOverTx(e.engineCtx(), tx, in)
		return err
	}); err != nil {
		t.Fatalf("handing %s over and back: %v", in.DedupeKey, err)
	}
	return back
}

func (e *noticeEnv) markAllRead(t *testing.T, seat ids.UserID) BulkSettle {
	t.Helper()
	press, err := e.store.MarkAllRead(e.asUser(seat))
	if err != nil || press.ID.IsZero() {
		t.Fatalf("MarkAllRead = %+v, %v; want a press to undo", press, err)
	}
	return press
}

func (e *noticeEnv) undo(t *testing.T, seat ids.UserID, press ids.UUID) {
	t.Helper()
	if err := e.store.UndoMarkAllRead(e.asUser(seat), press); err != nil {
		t.Fatalf("UndoMarkAllRead(%s): %v", press, err)
	}
}

// unreadIDs reads the table, since every read of the store hides some notices.
func (e *noticeEnv) unreadIDs(t *testing.T, seat ids.UserID) []ids.UUID {
	t.Helper()
	rows, err := e.owner.Query(context.Background(),
		`SELECT id FROM notice WHERE recipient_user_id = $1 AND read_at IS NULL`, seat)
	if err != nil {
		t.Fatalf("listing unread notices: %v", err)
	}
	unread, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		t.Fatalf("listing unread notices: %v", err)
	}
	return sortedIDs(unread)
}

func sortedIDs(in []ids.UUID) []ids.UUID {
	slices.SortFunc(in, func(a, b ids.UUID) int { return slices.Compare(a[:], b[:]) })
	return in
}

func (e *noticeEnv) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.owner.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("counting: %v", err)
	}
	return n
}

func (e *noticeEnv) seatEntries(t *testing.T, seat ids.UserID) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM audit_log WHERE entity_type = 'user' AND entity_id = $1`, seat)
}

type undoEntry struct {
	unreadBefore, unreadAfter, count int
	undid                            string
}

func (e *noticeEnv) newestSeatEntry(t *testing.T, seat ids.UserID) undoEntry {
	t.Helper()
	var got undoEntry
	if err := e.owner.QueryRow(context.Background(), `
		SELECT coalesce((before->>'unread')::int, -1), coalesce((after->>'unread')::int, -1),
		       coalesce((after->>'count')::int, -1), coalesce(evidence->>$2, '')
		  FROM audit_log WHERE entity_type = 'user' AND entity_id = $1
		 ORDER BY occurred_at DESC, id DESC LIMIT 1`, seat, storekit.EvidenceKeyUndidAuditLog).
		Scan(&got.unreadBefore, &got.unreadAfter, &got.count, &got.undid); err != nil {
		t.Fatalf("reading the seat's newest audit entry: %v", err)
	}
	return got
}
