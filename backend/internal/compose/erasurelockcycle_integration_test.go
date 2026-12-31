// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A contact erasure that Postgres aborts to break a lock cycle still erases
// the contact. Both rivals hold a delivery the erasure is about to scrub.
// The report fence forms no cycle with the home reviews or the captured
// originals, because every eraser takes the fence before either.

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/database/storekit/deadlocktest"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// eraseLosingTo stops the erasure at the row hold locks and starts rival, which must then
// wait for the erasure. Let go, the erasure closes the cycle and is the one aborted.
func eraseLosingTo(t *testing.T, e *integration.Env, contact ids.UUID, hold string, held ids.UUID, rival func() error) {
	t.Helper()
	pool, deadlocks := deadlocktest.CountingPool(t)
	holder, observer := integration.FreshOwnerConn(t), integration.FreshOwnerConn(t)
	holding, err := holder.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release := sync.OnceFunc(func() {
		if err := holding.Rollback(context.Background()); err != nil {
			t.Errorf("releasing the held row: %v", err)
		}
	})
	t.Cleanup(release)
	if tag, err := holding.Exec(t.Context(), hold, held); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("holding the row the erasure stops at: %v, %v", tag, err)
	}
	erased, returned := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(returned)
		erased <- ComposedEraser(pool, blobstore.NewMemory()).EraseContact(e.Admin(), contact, "subject request")
	}()
	testdb.AwaitQueuedBehind(t, observer, int32(holder.PgConn().PID()), 1, returned, "the erasure")
	rivalDone := make(chan error, 1)
	go func() { rivalDone <- rival() }()
	deadlocktest.AwaitPastCheck(t, observer, 2)
	release()
	if err := <-rivalDone; err != nil {
		t.Errorf("the rival: %v", err)
	}
	if err := <-erased; err != nil {
		t.Errorf("the erasure: %v", err)
	}
	if aborted := deadlocks.Seen(); aborted != 1 {
		t.Errorf("Postgres aborted the erasure %d times, want once and then a run that meets no cycle", aborted)
	}
	if name := e.WsScalar(t, `SELECT full_name FROM contact WHERE id = $1`, contact); name != "Erased Subject" {
		t.Errorf("the contact is still named %q after the erasure", name)
	}
}

func TestAnErasureThatLosesToATaskSettlementStillErases(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seat := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)
	var contact, task, note ids.UUID
	sent := stagePartyReply(t, e, func(recipient string) {
		contact = ids.MustParse(e.WsScalar(t, `SELECT contact_id::text FROM contact_email WHERE email = $1`, recipient))
		log := func(in activities.LogActivityInput) ids.UUID {
			in.Source, in.Links = "manual", []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}}
			logged, _, err := e.Activities.LogActivity(seat, in)
			if err != nil {
				t.Fatal(err)
			}
			return ids.UUID(logged.Id)
		}
		task = log(activities.LogActivityInput{Kind: "task", Subject: new("Send a quote"), AssigneeID: new(ids.From[ids.UserKind](e.Rep1))})
		note = log(activities.LogActivityInput{Kind: "note", Subject: new("Asked for a quote")})
	})
	delivery := ids.MustParse(e.WsScalar(t, `SELECT id::text FROM comms_outbound WHERE activity_id = $1`, sent))
	db := InstallationDB(e.Pool)
	if err := comms.NewStore(db, func() time.Time { return clocktest.Now(t) }, sentIdentity(db)).RecordSent(sendWorkerScope(seat), delivery, connector.SendReceipt{ProviderMessageID: "prov-1"}); err != nil {
		t.Fatal(err)
	}
	system := principal.SystemActing(e.Admin(), activities.RequestSettlementActor)
	settled := 0
	// The erasure locks the timeline in id order: the task, then the held note, then the mail.
	eraseLosingTo(t, e, contact, `SELECT 1 FROM activity WHERE id = $1 FOR UPDATE`, note, func() error {
		return db.Tx(system, func(tx pgx.Tx) (err error) {
			settled, err = activities.NewStore(db).CompleteContactTasksAnsweredByTx(system, tx, ids.From[ids.ActivityKind](sent))
			return err
		})
	})
	if done := e.WsScalar(t, `SELECT is_done::text FROM activity WHERE id = $1`, task); settled != 1 || done != "true" {
		t.Errorf("the settlement closed %d tasks and the task's is_done = %s, want it closed", settled, done)
	}
	if left := e.WsScalar(t, `SELECT recipients::text FROM comms_outbound WHERE id = $1`, delivery); left != "[]" {
		t.Errorf("the delivery still names %s after the erasure", left)
	}
}

func TestAnErasureThatLosesToABouncedNoticeStillErases(t *testing.T) {
	t.Parallel()
	l, bounce := setupBouncingNotice(t)
	e := l.e
	contact := e.SeedContact(t, "Anna Muster", &e.Rep1)
	addContactEmail(t, e, contact, annasAddress)
	lead := ids.MustParse(e.WsScalar(t, `SELECT id::text FROM lead WHERE source_system = 'siteread'`))
	eraseLosingTo(t, e, contact, `SELECT 1 FROM lead WHERE id = $1 FOR UPDATE`, lead, func() error { return bounce(e.Pool) })
	assertNoticeAndLeadGone(t, e)
}

// setupBouncingNotice sends a website lead its notice and returns the hard bounce of it.
func setupBouncingNotice(t *testing.T) (*noticeLaneEnv, func(*pgxpool.Pool) error) {
	t.Helper()
	l := setupNoticeLane(t)
	if err := l.accept(l.stage(t, annaOnTheTeamPage)); err != nil {
		t.Fatalf("accepting the website lead: %v", err)
	}
	messageID := l.e.WsScalar(t, `SELECT message_id FROM comms_outbound WHERE template_key = 'privacy_notice'`)
	return l, func(pool *pgxpool.Pool) error {
		return newBounceSink(pool, blobstore.NewMemory()).RecordBounce(l.e.Admin(), connector.BounceReport{
			MessageID: messageID, Recipient: annasAddress, Kind: connector.BounceHard,
		})
	}
}

func assertNoticeAndLeadGone(t *testing.T, e *integration.Env) {
	t.Helper()
	for what, query := range map[string]string{
		"lead":        `SELECT count(*) FROM lead WHERE source_system = 'siteread'`,
		"notice mail": `SELECT count(*) FROM comms_outbound WHERE template_key = 'privacy_notice'`,
	} {
		if n := e.WsCount(t, query); n != 0 {
			t.Errorf("%d %s rows left after the notice bounced, want 0", n, what)
		}
	}
}

// runBehindTheReportFence starts eraser while another transaction holds the report fence. Once
// eraser waits, that transaction runs lockNext, as a purge would. Both must get through.
func runBehindTheReportFence(t *testing.T, e *integration.Env, eraser func() error, lockNext func(context.Context, pgx.Tx) error) {
	t.Helper()
	observer := integration.FreshOwnerConn(t)
	done, returned := make(chan error, 1), make(chan struct{})
	started := false
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		if err := storekit.FenceMessagePurge(e.Admin(), tx); err != nil {
			return err
		}
		started = true
		go func() {
			defer close(returned)
			done <- eraser()
		}()
		testdb.AwaitQueuedBehind(t, observer, int32(tx.Conn().PgConn().PID()), 1, returned, "the eraser")
		return lockNext(e.Admin(), tx)
	}); err != nil {
		t.Errorf("the transaction that held the report fence: %v", err)
	}
	if !started {
		return
	}
	if err := <-done; err != nil {
		t.Errorf("the eraser that waited for the report fence: %v", err)
	}
}

func TestABouncedNoticeTakesTheReportFenceBeforeTheHomeReviews(t *testing.T) {
	t.Parallel()
	l, bounce := setupBouncingNotice(t)
	// This fence also forgets the home reviews, which locks them.
	runBehindTheReportFence(t, l.e, func() error { return bounce(l.e.Pool) }, storekit.FenceReportProjection)
	assertNoticeAndLeadGone(t, l.e)
}

func TestAContactErasureTakesTheReportFenceBeforeTheOriginals(t *testing.T) {
	t.Parallel()
	l, _ := setupBouncingNotice(t)
	e := l.e
	contact := e.SeedContact(t, "Anna Muster", &e.Rep1)
	addContactEmail(t, e, contact, annasAddress)
	pool, deadlocks := deadlocktest.CountingPool(t)
	runBehindTheReportFence(t, e, func() error {
		return ComposedEraser(pool, blobstore.NewMemory()).EraseContact(e.Admin(), contact, "subject request")
	}, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `SELECT 1 FROM raw_capture FOR UPDATE`)
		if err == nil && tag.RowsAffected() == 0 {
			t.Error("no original to lock, so the erasure had none to freeze")
		}
		return err
	})
	if aborted := deadlocks.Seen(); aborted != 0 {
		t.Errorf("Postgres aborted the erasure %d times, want none", aborted)
	}
}

func TestANoiseRedactionTakesTheReportFenceBeforeTheHomeReviews(t *testing.T) {
	t.Parallel()
	e, noise, redact := setupHiddenNoise(t)
	runBehindTheReportFence(t, e, func() error { return redact(e.Pool) }, storekit.FenceReportProjection)
	// The sweep logs a message it could not redact and reports success.
	if n := countIn(t, e, `SELECT count(*) FROM activity WHERE id = $1 AND body IS NULL`, noise); n != 1 {
		t.Error("the message kept its text after the sweep")
	}
}

// setupHiddenNoise hides one message past its undo window and returns the sweep that redacts it.
func setupHiddenNoise(t *testing.T) (*integration.Env, ids.UUID, func(*pgxpool.Pool) error) {
	t.Helper()
	e := integration.Setup(t)
	noise := seedBulkCapturedMail(t, e, "deals@clearance.example", "spring clearance")
	dispositionID := seedPendingDisposition(t, e, "deals@clearance.example", "clearance.example", noise)
	brain := &scriptedVerdictBrain{ownerDSN: testdb.For(t).OwnerDSN, verdicts: map[string]string{dispositionID.String(): capture.KindSpam}}
	engine := NewCounterpartyVerdictEngine(e.Pool, brain, CaptureConfig{}, slog.Default())
	if err := engine.RunWorkspace(context.Background(), 0); err != nil {
		t.Fatalf("verdict pass: %v", err)
	}
	backdateArchive(t, e, noise)
	return e, noise, func(pool *pgxpool.Pool) error {
		return NewCounterpartyVerdictEngine(pool, brain, CaptureConfig{}, slog.Default()).
			RedactNoiseWorkspace(context.Background(), capture.NoiseUndoWindow, 0)
	}
}

// runWithoutTheLock runs eraser on a pool that gives up on a lock another transaction keeps.
func runWithoutTheLock(t *testing.T, e *integration.Env, keep func(context.Context, pgx.Tx) error, eraser func(*pgxpool.Pool) error) (erased error) {
	t.Helper()
	impatient, err := testdb.OwnPoolWith(t.Context(), testdb.For(t).AppDSN, func(cfg *pgxpool.Config) {
		cfg.ConnConfig.RuntimeParams["lock_timeout"] = "200ms"
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(impatient.Close)
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		if err := keep(e.Admin(), tx); err != nil {
			return err
		}
		erased = eraser(impatient)
		return nil
	}); err != nil {
		t.Fatalf("keeping the lock from the eraser: %v", err)
	}
	return erased
}

func gaveUpOnALock(err error) bool {
	return err != nil && strings.Contains(err.Error(), "lock timeout")
}

func TestABouncedNoticeThatCannotTakeItsLocksKeepsTheLead(t *testing.T) {
	t.Parallel()
	l, bounce := setupBouncingNotice(t)
	e := l.e
	lead := e.WsScalar(t, `SELECT id::text FROM lead WHERE source_system = 'siteread'`)
	for what, keep := range map[string]func(context.Context, pgx.Tx) error{
		"the stops of the lead": func(ctx context.Context, tx pgx.Tx) error { return storekit.LockStopKey(ctx, tx, lead) },
		"the stops of its address": func(ctx context.Context, tx pgx.Tx) error {
			return storekit.LockStopAddresses(ctx, tx, []string{annasAddress}, nil)
		},
		"the report fence": storekit.FenceMessagePurge,
	} {
		if err := runWithoutTheLock(t, e, keep, bounce); !gaveUpOnALock(err) {
			t.Errorf("the bounce without %s ended in %v, want a lock timeout", what, err)
		}
		if n := e.WsCount(t, `SELECT count(*) FROM lead l JOIN lead_privacy_notice n ON n.lead_id = l.id
			WHERE l.email = $1 AND n.state = 'queued'`, annasAddress); n != 1 {
			t.Errorf("%d leads still wait for their notice after a bounce without %s, want 1", n, what)
		}
	}
}

func TestAContactErasureThatCannotTakeTheReportFenceKeepsTheContact(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	contact := e.SeedContact(t, "Anna Muster", &e.Rep1)
	if err := runWithoutTheLock(t, e, storekit.FenceMessagePurge, func(pool *pgxpool.Pool) error {
		return ComposedEraser(pool, blobstore.NewMemory()).EraseContact(e.Admin(), contact, "subject request")
	}); !gaveUpOnALock(err) {
		t.Errorf("the erasure without the report fence ended in %v, want a lock timeout", err)
	}
	if name := e.WsScalar(t, `SELECT full_name FROM contact WHERE id = $1`, contact); name != "Anna Muster" {
		t.Errorf("the contact is named %q after an erasure that failed", name)
	}
}

func TestANoiseRedactionThatCannotTakeTheReportFenceKeepsTheMessage(t *testing.T) {
	t.Parallel()
	e, noise, redact := setupHiddenNoise(t)
	if err := runWithoutTheLock(t, e, storekit.FenceMessagePurge, redact); err != nil {
		t.Errorf("one message the sweep could not redact failed the whole pass: %v", err)
	}
	if n := countIn(t, e, `SELECT count(*) FROM activity WHERE id = $1 AND body IS NOT NULL`, noise); n != 1 {
		t.Error("the message lost its text in a redaction that failed")
	}
}
