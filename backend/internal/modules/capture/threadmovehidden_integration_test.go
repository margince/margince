// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

const hiddenThread = "hidden-first@thread.example"

// hiddenQuestions is one classified seat, a colleague, and a ledger whose clock
// the test moves.
type hiddenQuestions struct {
	t               *testing.T
	pool            *pgxpool.Pool
	store           *ThreadVerdictStore
	seat, colleague ids.UUID
	at              time.Time
}

func newHiddenQuestions(t *testing.T) *hiddenQuestions {
	t.Helper()
	ctx, pool := meetingTenureEnv(t)
	h := &hiddenQuestions{
		t: t, pool: pool, seat: ids.NewV7(), colleague: ids.NewV7(), at: clocktest.Now(t),
		store: NewThreadVerdictStore(database.BindTo(pool, ids.From[ids.WorkspaceKind](tenantOf(ctx, t)))),
	}
	h.store.UseClock(func() time.Time { return h.at })
	for _, user := range []ids.UUID{h.seat, h.colleague} {
		h.exec(`INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Seat')`, user, user.String()+"@seat.example")
		h.exec(`INSERT INTO capture_connection (user_id, provider, status, credential_ref, mail_posture)
			VALUES ($1, 'gmail', 'connected', 'vault:test', 'classified')`, user)
	}
	return h
}

func (h *hiddenQuestions) tx(fn func(ctx context.Context, tx pgx.Tx) error) {
	h.t.Helper()
	ctx := context.Background()
	if err := database.WithTx(ctx, h.pool, func(tx pgx.Tx) error { return fn(ctx, tx) }); err != nil {
		h.t.Fatal(err)
	}
}

func (h *hiddenQuestions) exec(sql string, args ...any) {
	h.t.Helper()
	h.tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
}

// mail stores one held mail that importer received on thread.
func (h *hiddenQuestions) mail(thread, subject string, importer ids.UUID) ids.UUID {
	h.t.Helper()
	id := ids.NewV7()
	h.exec(`INSERT INTO activity (id, kind, subject, body, direction, source_system, source_id, source,
			captured_by, counterparty_email, thread_key, audience, audience_reason)
		VALUES ($1, 'email', $2, $3, 'inbound', 'gmail', $4, 'gmail:' || $4,
			'connector:gmail', 'buyer@counterparty.example', $5, 'participants', 'pending_verdict')`,
		id, subject, "Text of "+subject, id.String(), thread)
	h.exec(`INSERT INTO capture_import (activity_id, user_id, posture_at_import) VALUES ($1, $2, 'classified')`, id, importer)
	h.exec(`INSERT INTO attachment (entity_type, entity_id, filename, storage_key, source, captured_by)
		VALUES ('activity', $1, $2, $3, 'gmail', 'connector:gmail')`, id, subject+".pdf", "key/"+id.String())
	return id
}

// ask opens the seat's question as capture does, or leaves the open one as it is.
func (h *hiddenQuestions) ask(thread string, about ids.UUID) {
	h.t.Helper()
	h.tx(func(ctx context.Context, tx pgx.Tx) error {
		return h.store.EnsureTx(ctx, tx, thread, h.seat, about, h.at.Add(-time.Minute))
	})
}

func (h *hiddenQuestions) hide(mail ids.UUID) {
	h.t.Helper()
	h.exec(`UPDATE activity SET hidden_at = now() WHERE id = $1`, mail)
}

// restrictContactOf links the mail to a contact under a processing restriction.
func (h *hiddenQuestions) restrictContactOf(mail ids.UUID) {
	h.t.Helper()
	contact := ids.NewV7()
	h.exec(`INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Restricted Contact', 'manual', 'human:test')`, contact)
	h.exec(`INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`, mail, contact)
	h.exec(`INSERT INTO communication_suppression (contact_id, kind, source, captured_by, decided_by_level)
		VALUES ($1, 'processing_restriction', 'manual', 'human:test', 'subject')`, contact)
}

func (h *hiddenQuestions) restore(mail ids.UUID) {
	h.t.Helper()
	h.exec(`UPDATE activity SET hidden_at = NULL WHERE id = $1`, mail)
}

// claim answers the one claimed question, or false when none is.
func (h *hiddenQuestions) claim() (PendingThread, bool) {
	h.t.Helper()
	claimed, err := h.store.ClaimDue(context.Background(), 10)
	if err != nil {
		h.t.Fatal(err)
	}
	if len(claimed) > 1 {
		h.t.Fatalf("claimed %d questions, want at most one", len(claimed))
	}
	if len(claimed) == 0 {
		return PendingThread{}, false
	}
	return claimed[0], true
}

func (h *hiddenQuestions) wantAsked(step string, want ids.UUID) PendingThread {
	h.t.Helper()
	got, ok := h.claim()
	if !ok || got.ActivityID != want {
		h.t.Fatalf("%s: claimed = %v about %s, want a question about %s", step, ok, got.ActivityID, want)
	}
	return got
}

func (h *hiddenQuestions) wantNoneAsked(step string) {
	h.t.Helper()
	if got, ok := h.claim(); ok {
		h.t.Fatalf("%s: a question about %s (%q) was claimed, want none", step, got.ActivityID, got.Subject)
	}
}

// fail returns a claimed question as a check that reached the model and failed.
func (h *hiddenQuestions) fail(claimed PendingThread) {
	h.t.Helper()
	if err := h.store.Defer(context.Background(), claimed, 0, CauseTimeout, false); err != nil {
		h.t.Fatal(err)
	}
}

// question reads the mail and the spent tries of the seat's question.
func (h *hiddenQuestions) question(thread string) (about ids.UUID, attempts int) {
	h.t.Helper()
	h.tx(func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT first_activity_id, attempts FROM capture_thread_verdict
			WHERE thread_key = $1 AND user_id = $2`, thread, h.seat).Scan(&about, &attempts)
	})
	return about, attempts
}

func TestAQuestionAboutHiddenMailIsAskedAboutVisibleMailOfItsThread(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	first := h.mail(hiddenThread, "First", h.seat)
	h.ask(hiddenThread, first)
	h.hide(first)
	second := h.mail(hiddenThread, "Second", h.seat)
	h.ask(hiddenThread, second)
	h.mail(hiddenThread, "Third", h.seat)

	got := h.wantAsked("a thread with hidden and visible mail", second)
	if got.Subject != "Second" || got.Body != "Text of Second" {
		t.Errorf("the classifier reads %q / %q, want the visible mail", got.Subject, got.Body)
	}
	if !slices.Equal(got.Attachments, []string{"Second.pdf"}) || len(got.Documents) != 1 || got.Documents[0].Filename != "Second.pdf" {
		t.Errorf("the classifier reads the files %v and documents %+v, want only those of the visible mail", got.Attachments, got.Documents)
	}
}

func TestAMergedThreadIsAskedAboutItsVisibleHalf(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	const joined = "joined@thread.example"
	first := h.mail(hiddenThread, "First", h.seat)
	h.ask(hiddenThread, first)
	h.hide(first)
	visible := h.mail(joined, "Visible", h.seat)
	h.tx(func(ctx context.Context, tx pgx.Tx) error {
		if err := ThreadVerdictMergeTx(ctx, tx, hiddenThread, joined); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE activity SET thread_key = $1 WHERE thread_key = $2`, joined, hiddenThread)
		return err
	})

	h.wantAsked("a merged thread", visible)
}

func TestAThreadWithOnlyHiddenMailWaitsAndSpendsNoTry(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	first := h.mail(hiddenThread, "First", h.seat)
	h.ask(hiddenThread, first)
	h.hide(first)

	for range 2 {
		h.wantNoneAsked("only hidden mail")
	}
	if about, attempts := h.question(hiddenThread); about != first || attempts != 0 {
		t.Fatalf("the question is about %s with %d tries, want %s with none", about, attempts, first)
	}
	h.restore(first)
	h.wantAsked("the mail returned", first)
}

func TestAQuestionNeverMovesToMailThatIsNotTheSeatsToAskAbout(t *testing.T) {
	t.Parallel()
	for name, other := range map[string]func(h *hiddenQuestions){
		"archived": func(h *hiddenQuestions) {
			h.exec(`UPDATE activity SET archived_at = now() WHERE id = $1`, h.mail(hiddenThread, "Archived", h.seat))
		},
		"restricted": func(h *hiddenQuestions) {
			held := h.mail(hiddenThread, "Restricted", h.seat)
			h.exec(`INSERT INTO activity_retention_evidence (activity_id, basis, qualified_at, decided_by_name, reason)
				VALUES ($1, 'controller_pin', now(), 'Records', 'litigation hold')`, held)
			h.exec(`UPDATE activity SET archived_at = now(), restricted_at = now(), restricted_reason = 'litigation hold',
				restricted_until = now() + interval '1 year', retention_class = 'commercial_correspondence',
				retention_class_at = now() WHERE id = $1`, held)
		},
		"imported by a colleague only": func(h *hiddenQuestions) { h.mail(hiddenThread, "Colleague", h.colleague) },
		"hidden too":                   func(h *hiddenQuestions) { h.hide(h.mail(hiddenThread, "Hidden", h.seat)) },
		"in another thread":            func(h *hiddenQuestions) { h.mail("other@thread.example", "Other", h.seat) },
		"already answered": func(h *hiddenQuestions) {
			h.exec(`UPDATE capture_import SET verdict_status = 'cleared' WHERE activity_id = $1`, h.mail(hiddenThread, "Cleared", h.seat))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHiddenQuestions(t)
			first := h.mail(hiddenThread, "First", h.seat)
			h.ask(hiddenThread, first)
			h.hide(first)
			other(h)

			h.wantNoneAsked(name)
			if about, _ := h.question(hiddenThread); about != first {
				t.Fatalf("the question moved to %s, want it to wait at %s", about, first)
			}
		})
	}
}

func TestAQuestionSkipsMailAboutARestrictedContact(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	first := h.mail(hiddenThread, "First", h.seat)
	h.ask(hiddenThread, first)
	h.hide(first)
	h.restrictContactOf(h.mail(hiddenThread, "Restricted", h.seat))

	h.wantNoneAsked("only mail about a restricted contact is visible")
	if about, _ := h.question(hiddenThread); about != first {
		t.Fatalf("the question moved to %s, want it to wait at %s", about, first)
	}
	h.wantAsked("a later mail is about nobody restricted", h.mail(hiddenThread, "Third", h.seat))
}

func TestAQuestionLeavesMailWhoseContactIsRestrictedLater(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	first := h.mail(hiddenThread, "First", h.seat)
	h.ask(hiddenThread, first)
	h.restrictContactOf(first)

	h.wantNoneAsked("the only mail is about a restricted contact")
	if about, attempts := h.question(hiddenThread); about != first || attempts != 0 {
		t.Fatalf("the question is about %s with %d tries, want %s with none", about, attempts, first)
	}
	h.wantAsked("the thread also holds eligible mail", h.mail(hiddenThread, "Second", h.seat))
}

func TestAFailedMoveLeavesTheOtherQuestionsToBeAsked(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	blocked := h.mail(hiddenThread, "First", h.seat)
	h.ask(hiddenThread, blocked)
	h.hide(blocked)
	h.mail(hiddenThread, "Second", h.seat)
	const movable, plain = "movable@thread.example", "plain@thread.example"
	hidden := h.mail(movable, "First", h.seat)
	h.ask(movable, hidden)
	h.hide(hidden)
	want := []ids.UUID{h.mail(movable, "Second", h.seat), h.mail(plain, "Visible", h.seat)}
	h.ask(plain, want[1])
	if _, err := ownerConn(t).Exec(t.Context(), `ALTER TABLE capture_thread_verdict ADD CONSTRAINT test_refuses_the_move
		CHECK (thread_key <> '`+hiddenThread+`' OR first_activity_id = '`+blocked.String()+`')`); err != nil {
		t.Fatal(err)
	}

	claimed, err := h.store.ClaimDue(t.Context(), 10)
	if err != nil {
		t.Fatalf("a move that failed stopped the pass: %v", err)
	}
	got := map[ids.UUID]bool{}
	for _, c := range claimed {
		got[c.ActivityID] = true
	}
	if len(got) != len(want) || !got[want[0]] || !got[want[1]] {
		t.Fatalf("asked about %v, want %v", got, want)
	}

	ended, end := context.WithCancel(t.Context())
	end()
	if _, err := h.store.ClaimDue(ended, 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("an ended pass returned %v, want the cancellation", err)
	}
}

func TestALiveClaimKeepsItsMailAndAStaleAnswerIsRefused(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	first := h.mail(hiddenThread, "First", h.seat)
	h.ask(hiddenThread, first)
	stale := h.wantAsked("the first mail", first)
	h.hide(first)
	second := h.mail(hiddenThread, "Second", h.seat)

	h.wantNoneAsked("a worker still holds the question")
	if about, _ := h.question(hiddenThread); about != first {
		t.Fatalf("the question moved to %s under a live claim", about)
	}

	h.at = h.at.Add(threadVerdictLease + time.Minute)
	if err := h.store.moveBarredQuestions(context.Background(), h.at, 10); err != nil {
		t.Fatal(err)
	}
	if about, _ := h.question(hiddenThread); about != second {
		t.Fatalf("after the lease the question is about %s, want %s", about, second)
	}
	resolve := func(claimed PendingThread) (won bool) {
		h.tx(func(ctx context.Context, tx pgx.Tx) (err error) {
			won, err = h.store.ResolveAs(ctx, tx, claimed, VerdictCleared, "ordinary", 0.9, nil, "")
			return err
		})
		return won
	}
	if resolve(stale) {
		t.Fatal("an answer about the hidden mail landed on the question about the visible one")
	}
	if !resolve(h.wantAsked("the lease ended", second)) {
		t.Fatal("the answer about the visible mail was refused")
	}
}

func TestNewMailGetsTheFullScheduleAndHidingInTurnBuysNoTries(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	first := h.mail(hiddenThread, "First", h.seat)
	h.ask(hiddenThread, first)
	for range ThreadVerdictMaxAttempts - 1 {
		h.fail(h.wantAsked("the first mail", first))
	}
	h.hide(first)
	second := h.mail(hiddenThread, "Second", h.seat)

	claimed := h.wantAsked("new mail after the last try", second)
	if claimed.Attempts != 1 {
		t.Fatalf("new mail is on try %d, want its first", claimed.Attempts)
	}
	h.fail(claimed)

	hidden, shown := first, second
	for try := 2; try <= ThreadVerdictMaxAttempts; try++ {
		h.hide(shown)
		h.restore(hidden)
		hidden, shown = shown, hidden
		claimed := h.wantAsked("hiding in turn", shown)
		if claimed.Attempts != try {
			t.Fatalf("the question is on try %d, want %d", claimed.Attempts, try)
		}
		h.fail(claimed)
	}
	h.hide(shown)
	h.restore(hidden)
	h.wantNoneAsked("every try is spent")
}

func TestAMovedQuestionKeepsTheWaitOfItsLastTry(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	first := h.mail(hiddenThread, "First", h.seat)
	second := h.mail(hiddenThread, "Second", h.seat)
	h.ask(hiddenThread, first)
	claimed := h.wantAsked("the first mail", first)
	if err := h.store.Defer(context.Background(), claimed, time.Hour, CauseTimeout, false); err != nil {
		t.Fatal(err)
	}
	h.hide(first)

	h.wantNoneAsked("the wait still runs")
	h.at = h.at.Add(time.Hour + time.Minute)
	if got := h.wantAsked("the wait is over", second); got.Attempts != 2 {
		t.Fatalf("the question is on try %d, want 2", got.Attempts)
	}
}

func TestAClaimMovesNoMoreQuestionsThanItMayTake(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	visible := map[ids.UUID]bool{}
	for _, thread := range []string{"a@thread.example", "b@thread.example", "c@thread.example"} {
		first := h.mail(thread, "First", h.seat)
		h.ask(thread, first)
		h.hide(first)
		visible[h.mail(thread, "Second", h.seat)] = true
	}
	for left := len(visible); left > 0; left-- {
		claimed, err := h.store.ClaimDue(context.Background(), 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(claimed) != 1 || !visible[claimed[0].ActivityID] {
			t.Fatalf("with %d left the claim took %+v, want one visible mail", left, claimed)
		}
		delete(visible, claimed[0].ActivityID)
		var moved int
		h.tx(func(ctx context.Context, tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM capture_thread_verdict v JOIN activity a ON a.id = v.first_activity_id
				WHERE a.hidden_at IS NULL`).Scan(&moved)
		})
		if want := 3 - len(visible); moved != want {
			t.Fatalf("%d questions moved after claiming %d", moved, want)
		}
	}
}

func TestAChatBurstsQuestionStaysAtItsFirstMessage(t *testing.T) {
	t.Parallel()
	h := newHiddenQuestions(t)
	const chat = "chat-thread"
	first, second := h.mail(chat, "First", h.seat), h.mail(chat, "Second", h.seat)
	burst := ids.NewV7()
	h.exec(`UPDATE activity SET kind = 'message', channel_provider = 'telegram' WHERE thread_key = $1`, chat)
	h.exec(`UPDATE capture_import SET burst_id = $1 WHERE activity_id = ANY($2)`, burst, []ids.UUID{first, second})
	h.tx(func(ctx context.Context, tx pgx.Tx) error { return openBurstQuestionTx(ctx, tx, h.seat, burst, first) })
	h.hide(first)
	h.at = h.at.Add(time.Minute)

	h.wantNoneAsked("a burst whose first message is hidden")
	if about, _ := h.question(threadverdict.BurstKey(burst.String())); about != first {
		t.Fatalf("the burst's question moved to %s, want it at %s", about, first)
	}
}
