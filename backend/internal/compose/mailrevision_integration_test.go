// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
)

func revisionContext(t *testing.T) context.Context {
	t.Helper()
	reg, err := config.NewRegistry([]config.Any{capture.RequireMailRevision, capture.QueueMail})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(reg, config.Sources{Environ: []string{capture.RequireMailRevision.Env() + "=true", capture.QueueMail.Env() + "=true"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := config.WithBound(t.Context(), cfg)
	if !capture.CheckMailRevisions(ctx) {
		t.Fatal("revision checks disabled")
	}
	return ctx
}

func TestMailRevisionIsolation(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := revisionContext(t)
	ordinary := seedHeldThreadMail(t, e, "meeting", "customer@example.test", "Schedule")
	sensitive := seedHeldThreadMail(t, e, "meeting", "customer@example.test", "Compensation")
	question := seedThreadQuestion(t, e, "meeting", ordinary)
	brain := &scriptedConfidentialityBrain{ownerDSN: testdb.For(t).OwnerDSN, kind: confidentialityOrdinary, confidence: 0.99, id: question}
	engine := NewConfidentialityVerdictEngine(e.Pool, brain, slog.Default())
	if err := engine.RunWorkspace(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if activityAudience(t, e, ordinary) != "workspace" || activityAudience(t, e, sensitive) != "participants" || threadStatus(t, e, question) != capture.VerdictPending {
		t.Fatal("ordinary message must open alone and queue the unread reply")
	}
	if err := NewConfidentialityVerdictEngine(e.Pool, nil, slog.Default()).RunWorkspace(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if activityAudience(t, e, sensitive) != "participants" {
		t.Fatal("outage cleared unread mail")
	}
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE capture_thread_verdict SET next_attempt_at=now()-interval '1 second' WHERE id=@id AND first_activity_id=@sibling`, pgx.StrictNamedArgs{"id": question, "sibling": sensitive})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	brain.kind = confidentialityPersonnel
	if err := engine.RunWorkspace(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if activityAudience(t, e, sensitive) != "participants" || threadStatus(t, e, question) != capture.VerdictHeld {
		t.Fatalf("compensation audience=%s status=%s", activityAudience(t, e, sensitive), threadStatus(t, e, question))
	}
}

func TestMailRevisionChangedDuringInference(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := revisionContext(t)
	id := seedHeldThreadMail(t, e, "changes", "customer@example.test", "Schedule")
	seedThreadQuestion(t, e, "changes", id)
	engine := NewConfidentialityVerdictEngine(e.Pool, nil, slog.Default())
	ws := engine.workspaceCtx(ctx)
	rows, err := engine.threads.ClaimDue(ws, 1)
	if err != nil || len(rows) != 1 {
		t.Fatalf("claim: %d %v", len(rows), err)
	}
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE activity SET body='Salary details' WHERE id=@id`, pgx.NamedArgs{"id": id})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := engine.apply(ws, rows[0], capture.VerdictCleared, confidentialityOrdinary, 0.99); err != nil {
		t.Fatal(err)
	}
	if activityAudience(t, e, id) != "participants" {
		t.Fatal("late clearance published changed mail")
	}
}

func TestMailQueueRecovery(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
	e.GrantRole(t, e.AdminUser, "admin")
	db := InstallationDB(e.Pool)
	id := seedHeldThreadMail(t, e, "notification", "robot@example.test", "Notice")
	args := pgx.StrictNamedArgs{"id": id}
	exec := func(sql string) {
		t.Helper()
		if err := db.Tx(ctx, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, sql, args); return err }); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE capture_import SET user_id=@admin WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": id, "admin": e.AdminUser})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE activity SET audience='workspace',audience_reason=NULL,sender_is_machine=true,body='Uncertain message' WHERE id=@id`)
	queue := func() { exec(`UPDATE capture_import SET mail_due_at=now()-interval '1 second' WHERE activity_id=@id`) }
	queue()
	drain := func(paused bool) {
		t.Helper()
		if err := drainOwnerMail(ctx, db, &mailRoute{}, func(*database.DB) bool { return paused }); err != nil {
			t.Fatal(err)
		}
	}
	drain(true)
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		leases, err := capture.ClaimOwnerMail(ctx, tx)
		if err == nil && len(leases) != 1 {
			t.Errorf("paused leases %d", len(leases))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	drain(false)
	queue()
	drain(false)
	var deferred bool
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT mail_due_at>now() FROM capture_import WHERE activity_id=@id`, args).Scan(&deferred)
	}); err != nil || !deferred {
		t.Fatalf("disabled route lost work: %v", err)
	}
	exec(`UPDATE activity SET body='A file was shared with you.' WHERE id=@id`)
	queue()
	drain(false)
	queue()
	drain(false)
	var n int
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM activity_mail_assessment m JOIN capture_import i ON i.activity_id=m.activity_id AND i.user_id=m.reader_id WHERE i.activity_id=@id AND i.mail_due_at IS NULL AND m.version=1 AND m.work='automation'`, args).Scan(&n)
	}); err != nil || n != 1 {
		t.Fatalf("expected one checkpoint, got %d (%v)", n, err)
	}

	// The queue must not checkpoint an unpriced prediction as completed work.
	exec(`UPDATE activity SET body='The buyer approved the schedule.' WHERE id=@id`)
	queue()
	provider := &mailProvider{choice: "work", action: mailActionNo, confidence: .99, first: "missing_usage"}
	at := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	route := &mailRoute{run: ai.NewMailRun(100000, at, ai.SeedModelRates(at)), cheap: mailStage{"gemini_decision", "gemini-decision-2"}, decide: provider, floor: .95, permit: func(context.Context, mailStage, string, string) bool { return true }}
	if err := drainOwnerMail(ctx, db, route, func(*database.DB) bool { return false }); err != nil {
		t.Fatal(err)
	}
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM activity_mail_assessment m JOIN capture_import i ON i.activity_id=m.activity_id AND i.user_id=m.reader_id WHERE i.activity_id=@id AND i.mail_due_at>now() AND m.version=1 AND m.work='automation'`, args).Scan(&n)
	}); err != nil || n != 1 || provider.asked != 1 || route.run.Spend().Unknown != 1 {
		t.Fatalf("unpriced call changed work or left the queue: rows=%d calls=%d spend=%+v err=%v", n, provider.asked, route.run.Spend(), err)
	}

}

func TestMailRevisionLateAttachment(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := revisionContext(t)
	id := seedHeldThreadMail(t, e, "late", "buyer@example.test", "Quote")
	seedThreadQuestion(t, e, "late", id)
	engine := NewConfidentialityVerdictEngine(e.Pool, nil, slog.Default())
	ws := engine.workspaceCtx(ctx)
	rows, err := engine.threads.ClaimDue(ws, 1)
	if err != nil || len(rows) != 1 {
		t.Fatalf("claim: %d %v", len(rows), err)
	}
	e.CaptureMailFile(t, blobstore.NewMemory(), id, "compensation.pdf", "application/pdf", staffInvoicePDF(t))
	if err := engine.apply(ws, rows[0], capture.VerdictCleared, confidentialityOrdinary, .99); err != nil {
		t.Fatal(err)
	}
	if activityAudience(t, e, id) != "participants" {
		t.Fatal("an attachment arrived after the model read the mail")
	}
}

func TestMailRevisionRequiresEachReaderAndCompleteBody(t *testing.T) {
	t.Parallel()
	for name, partial := range map[string]bool{"two_seats": false, "partial": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := integration.Setup(t)
			ctx := revisionContext(t)
			id := seedHeldThreadMail(t, e, "review", "customer@example.test", "Offer")
			q := seedThreadQuestion(t, e, "review", id)
			if partial {
				if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
					_, err := tx.Exec(ctx, `UPDATE activity SET body_completeness='partial' WHERE id=@id`, pgx.StrictNamedArgs{"id": id})
					return err
				}); err != nil {
					t.Fatal(err)
				}
			} else {
				addImportRowFor(t, e, id, e.Rep2)
			}
			brain := &scriptedConfidentialityBrain{ownerDSN: testdb.For(t).OwnerDSN, kind: confidentialityOrdinary, confidence: .99, id: q}
			if err := NewConfidentialityVerdictEngine(e.Pool, brain, slog.Default()).RunWorkspace(ctx, 1); err != nil {
				t.Fatal(err)
			}
			if activityAudience(t, e, id) != "participants" {
				t.Fatalf("one verdict released mail with partial=%t", partial)
			}
		})
	}
}
