// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A contact erasure and a rival that holds a delivery the erasure is about to
// scrub. Postgres aborts one of them to break the cycle, and both still finish.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit/deadlocktest"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// loseLockCycle stops loser at the row hold locks and starts rival, which must then wait
// for loser. Let go, loser closes the cycle and is the one Postgres aborts. Loser runs on
// the pool it is given, and one abort is all its retry may need.
func loseLockCycle(t *testing.T, hold string, held ids.UUID, loser func(*pgxpool.Pool) error, rival func() error) {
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
		t.Fatalf("holding the row the loser stops at: %v, %v", tag, err)
	}
	lost, returned := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(returned)
		lost <- loser(pool)
	}()
	testdb.AwaitQueuedBehind(t, observer, int32(holder.PgConn().PID()), 1, returned, "the loser")
	rivalDone := make(chan error, 1)
	go func() { rivalDone <- rival() }()
	deadlocktest.AwaitPastCheck(t, observer, 2)
	release()
	if err := <-rivalDone; err != nil {
		t.Errorf("the rival: %v", err)
	}
	if err := <-lost; err != nil {
		t.Errorf("the loser: %v", err)
	}
	if n := deadlocks.Seen(); n != 1 {
		t.Errorf("Postgres aborted the loser %d times, want once: a second time means the two take later locks in opposite orders", n)
	}
}

func eraseLosingTo(t *testing.T, e *integration.Env, contact ids.UUID, hold string, held ids.UUID, rival func() error) {
	t.Helper()
	loseLockCycle(t, hold, held, func(pool *pgxpool.Pool) error { return eraseSubject(e, pool, contact) }, rival)
	wantErased(t, e, contact)
}

func eraseSubject(e *integration.Env, pool *pgxpool.Pool, contact ids.UUID) error {
	return ComposedEraser(pool, blobstore.NewMemory()).EraseContact(e.Admin(), contact, "subject request")
}

func wantErased(t *testing.T, e *integration.Env, contact ids.UUID) {
	t.Helper()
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

// noticedLead is a website lead whose notice went out to an address a contact also holds.
type noticedLead struct {
	e             *integration.Env
	contact, lead ids.UUID
	messageID     string
}

func setupNoticedLead(t *testing.T) noticedLead {
	t.Helper()
	l := setupNoticeLane(t)
	if err := l.accept(l.stage(t, annaOnTheTeamPage)); err != nil {
		t.Fatalf("accepting the website lead: %v", err)
	}
	contact := l.e.SeedContact(t, "Anna Muster", &l.e.Rep1)
	addContactEmail(t, l.e, contact, annasAddress)
	return noticedLead{
		e: l.e, contact: contact,
		lead:      ids.MustParse(l.e.WsScalar(t, `SELECT id::text FROM lead WHERE source_system = 'siteread'`)),
		messageID: l.e.WsScalar(t, `SELECT message_id FROM comms_outbound WHERE template_key = 'privacy_notice'`),
	}
}

func (n noticedLead) bounce(pool *pgxpool.Pool) error {
	return newBounceSink(pool, blobstore.NewMemory()).RecordBounce(n.e.Admin(), connector.BounceReport{
		MessageID: n.messageID, Recipient: annasAddress, Kind: connector.BounceHard,
	})
}

func TestAnErasureThatLosesToABouncedNoticeStillErases(t *testing.T) {
	t.Parallel()
	n := setupNoticedLead(t)
	eraseLosingTo(t, n.e, n.contact, `SELECT 1 FROM lead WHERE id = $1 FOR UPDATE`, n.lead, func() error { return n.bounce(n.e.Pool) })
	for what, query := range map[string]string{
		"lead":        `SELECT count(*) FROM lead WHERE source_system = 'siteread'`,
		"notice mail": `SELECT count(*) FROM comms_outbound WHERE template_key = 'privacy_notice'`,
	} {
		if left := n.e.WsCount(t, query); left != 0 {
			t.Errorf("%d %s rows left after the notice bounced, want 0", left, what)
		}
	}
}

func TestABouncedNoticeThatLosesToAnErasureIsStillRead(t *testing.T) {
	t.Parallel()
	n := setupNoticedLead(t)
	// The bounce has marked the mail when it stops at the notice's own record.
	loseLockCycle(t, `SELECT 1 FROM lead_privacy_notice WHERE lead_id = $1 FOR UPDATE`, n.lead, n.bounce,
		func() error { return eraseSubject(n.e, n.e.Pool, n.contact) })
	wantErased(t, n.e, n.contact)
	if named := n.e.WsCount(t, `SELECT count(*) FROM lead WHERE source_system = 'siteread' AND email IS NOT NULL`); named != 0 {
		t.Errorf("%d website leads still hold the erased address, want 0", named)
	}
}
