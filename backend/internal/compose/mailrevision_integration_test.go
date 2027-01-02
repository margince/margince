// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"
	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func revisionContext(t *testing.T) context.Context {
	t.Helper()
	reg, err := config.NewRegistry([]config.Any{capture.RequireMailRevision, capture.QueueMail, capture.AssessMail, activities.ShowMailAttention, activities.ShowMailSuggestions})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(reg, config.Sources{Environ: []string{capture.RequireMailRevision.Env() + "=true", capture.QueueMail.Env() + "=true", capture.AssessMail.Env() + "=true", activities.ShowMailAttention.Env() + "=true", activities.ShowMailSuggestions.Env() + "=true"}})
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
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE capture_import SET mail_due_at=now()+interval '1 hour' WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": ordinary})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	blob := blobstore.NewMemory()
	e.CaptureMailFile(t, blob, sensitive, "invite.ics", "text/plain", []byte("BEGIN:VCALENDAR\r\nCOMMENT:Review pay\r\nEND:VCALENDAR"))
	brain := &scriptedConfidentialityBrain{ownerDSN: testdb.For(t).OwnerDSN, kind: confidentialityOrdinary, confidence: 0.99, id: question}
	engine := NewConfidentialityVerdictEngine(e.Pool, brain, slog.Default()).WithObjectStore(blob)
	if err := engine.RunWorkspace(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if activityAudience(t, e, ordinary) != "workspace" || activityAudience(t, e, sensitive) != "participants" || threadStatus(t, e, question) != capture.VerdictPending {
		t.Fatal("ordinary message must open alone and queue the unread reply")
	}
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		leases, err := capture.PendingOwnerMail(ctx, tx)
		if err != nil {
			return err
		}
		if len(leases) != 0 {
			return errors.New("refreshed unfinished thread")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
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

func TestMailRevisionChecksTheCommittedBodyAfterWaiting(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := revisionContext(t)
	id := seedHeldThreadMail(t, e, "edit", "customer@example.test", "Schedule")
	seedThreadQuestion(t, e, "edit", id)
	engine := NewConfidentialityVerdictEngine(e.Pool, nil, slog.Default())
	ws := engine.workspaceCtx(ctx)
	rows, err := engine.threads.ClaimDue(ws, 1)
	if err != nil || len(rows) != 1 || !rows[0].HasMailRevision() {
		t.Fatalf("claim for review: %d %v", len(rows), err)
	}
	check := func() (string, error) {
		var status string
		err := database.WithTx(ws, e.Pool, func(tx pgx.Tx) error {
			var checkErr error
			status, checkErr = rows[0].CheckedMailStatus(ws, tx, capture.VerdictCleared)
			return checkErr
		})
		return status, err
	}
	if got, err := check(); err != nil || got != capture.VerdictCleared {
		t.Fatalf("original mail: %q %v", got, err)
	}
	done := make(chan struct{})
	var got string
	var readErr error
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE activity SET body='Salary details' WHERE id=@id`, pgx.StrictNamedArgs{"id": id}); err != nil {
			return err
		}
		go func() {
			defer close(done)
			got, readErr = check()
		}()
		waitForLockWaiter(t, done, `'tuple', 'transactionid'`, "the privacy check did not wait for the edit")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	<-done
	if readErr != nil || got != capture.VerdictUnsure {
		t.Fatalf("concurrent edit: %q %v", got, readErr)
	}
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE activity SET body='the message body' WHERE id=@id`, pgx.StrictNamedArgs{"id": id})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := check(); err != nil || got != capture.VerdictCleared {
		t.Fatalf("restored mail: %q %v", got, err)
	}
	restrict(t, e, id)
	if got, err := check(); err != nil || got != capture.VerdictUnsure {
		t.Fatalf("held mail: %q %v", got, err)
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
	exec := func(sql string) { t.Helper(); e.WsExec(t, sql, args) }
	e.WsExec(t, `UPDATE capture_import SET user_id=@admin WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": id, "admin": e.AdminUser})
	exec(`UPDATE activity SET audience='workspace',audience_reason=NULL,sender_is_machine=true,body='Uncertain message' WHERE id=@id`)
	queue := func() { exec(`UPDATE capture_import SET mail_due_at=now()-interval '1 second' WHERE activity_id=@id`) }
	queue()
	drain := func(paused bool) {
		t.Helper()
		if err := drainOwnerMail(ctx, db, nil, func(*database.DB) bool { return paused }); err != nil {
			t.Fatal(err)
		}
	}
	drain(true)
	if leases, err := capture.DueOwnerMail(ctx, db, idleMailPool); err != nil || len(leases) != 1 {
		t.Fatalf("paused leases %d, err %v", len(leases), err)
	}
	drain(false)
	queue()
	drain(false)
	if e.WsCount(t, `SELECT count(*) FROM capture_import WHERE activity_id=@id AND mail_due_at>now()`, args) != 1 {
		t.Fatal("disabled route lost work")
	}
	exec(`UPDATE activity SET body='A file was shared with you.' WHERE id=@id`)
	queue()
	leases, err := capture.DueOwnerMail(ctx, db, idleMailPool)
	if err != nil || len(leases) != 1 {
		t.Fatalf("due leases %d, err %v", len(leases), err)
	}
	exec(`UPDATE capture_import SET mail_due_at=mail_due_at-interval '1 second' WHERE activity_id=@id`)
	if err := processOwnerMail(ctx, db, identityServiceFor(db), e.Activities, nil, leases[0]); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("expected reschedule conflict, got %v", err)
	}
	if e.WsCount(t, `SELECT count(*) FROM activity_mail_assessment WHERE activity_id=@id`, args) != 0 {
		t.Fatal("lost checkpoint committed a prediction")
	}
	drain(false)
	queue()
	drain(false)
	if n := e.WsCount(t, `SELECT count(*) FROM activity_mail_assessment m JOIN capture_import i ON i.activity_id=m.activity_id AND i.user_id=m.reader_id WHERE i.activity_id=@id AND i.mail_due_at IS NULL AND m.version=1 AND m.work='automation'`, args); n != 1 {
		t.Fatalf("expected one checkpoint, got %d", n)
	}

	exec(`UPDATE activity SET body='',subject='' WHERE id=@id`)
	queue()
	drain(false)
	assertQueue := func(waiting bool) {
		t.Helper()
		var parked, ready bool
		if err := db.Tx(ctx, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT mail_waiting,coalesce(mail_due_at<=now(),false) FROM capture_import WHERE activity_id=@id`, args).Scan(&parked, &ready)
		}); err != nil || parked != waiting || ready == waiting {
			t.Fatalf("waiting=%t ready=%t err=%v", parked, ready, err)
		}
	}
	assertQueue(true)
	exec(`UPDATE activity SET subject='Fwd: Estimate',body=E'\n---------- Forwarded message ---------\nFrom: Vendor <vendor@example.test>\nDate: Monday\nSubject: Estimate\n\nPlease pay me.' WHERE id=@id`)
	drain(false)
	assertQueue(true)
	drain(false)
	assertQueue(true)
	exec(`UPDATE activity SET subject='Review', body='New message' WHERE id=@id`)
	assertQueue(false)
	exec(`UPDATE activity SET body_completeness='partial' WHERE id=@id`)
	drain(false)
	assertQueue(true)
	exec(`UPDATE activity SET body_completeness='complete' WHERE id=@id`)
	assertQueue(false)
	exec(`UPDATE activity SET archived_at=now() WHERE id=@id`)
	assertQueue(true)
	exec(`UPDATE activity SET archived_at=NULL WHERE id=@id`)
	assertQueue(false)
	exec(`UPDATE activity SET hidden_at=now() WHERE id=@id`)
	assertQueue(true)
	exec(`UPDATE activity SET archived_at=now() WHERE id=@id`)
	exec(`UPDATE activity SET hidden_at=NULL WHERE id=@id`)
	assertQueue(true)
	exec(`UPDATE activity SET archived_at=NULL WHERE id=@id`)
	assertQueue(false)
	exec(`UPDATE capture_import SET mail_due_at=NULL WHERE activity_id=@id`)
	exec(`UPDATE activity SET hidden_at=now() WHERE id=@id`)
	exec(`UPDATE activity SET hidden_at=NULL WHERE id=@id`)
	if e.WsCount(t, `SELECT count(*) FROM capture_import WHERE activity_id=@id AND NOT mail_waiting AND mail_due_at IS NULL`, args) != 1 {
		t.Fatal("hiding assessed mail queued it again")
	}
}

func TestMailHiddenBeforeItsTurnLeavesTheQueue(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
	e.GrantRole(t, e.AdminUser, "admin")
	id := seedHeldThreadMail(t, e, "hidden", "robot@example.test", "Notice")
	args := pgx.StrictNamedArgs{"id": id}
	e.WsExec(t, `UPDATE activity SET hidden_at=now() WHERE id=@id`, args)
	e.WsExec(t, `UPDATE capture_import SET mail_waiting=false,mail_due_at=now()-interval '1 second' WHERE activity_id=@id`, args)
	leases, err := capture.DueOwnerMail(ctx, InstallationDB(e.Pool), idleMailPool)
	if err != nil || len(leases) != 0 {
		t.Fatalf("hidden mail leased %d times, err %v", len(leases), err)
	}
	if e.WsCount(t, `SELECT count(*) FROM capture_import WHERE activity_id=@id AND mail_waiting AND mail_due_at IS NULL`, args) != 1 {
		t.Fatal("hidden mail stayed due")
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

func TestMailRevisionReadsPastThePreviewOrKeepsTheHold(t *testing.T) {
	t.Parallel()
	const last = "final line of the proposal"
	const private = "Minh Tran | Senior developer | 2450"
	body := strings.Repeat("é", capture.MaxCapturedBodyChars+1)
	file := strings.Repeat("a", confidentialityDocumentChars+1)
	for _, tc := range []struct{ name, body, file, tail, status string }{
		{"body", body + last, "", last, capture.VerdictCleared},
		{"private body", body + private, "", private, capture.VerdictHeld},
		{"long attachment", "See attached", file + last, last, capture.VerdictCleared},
		{"excessive body", strings.Repeat("a", 64000) + last, "", "", capture.VerdictUnsure},
		{"excessive attachment", "See attached", strings.Repeat("b", confidentialityCVChars+1) + last, "", capture.VerdictUnsure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := integration.Setup(t)
			ctx := revisionContext(t)
			mail := seedHeldThreadMail(t, e, "revision", "buyer@example.test", "Delivery")
			question := seedThreadQuestion(t, e, "revision", mail)
			if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `UPDATE activity SET body=@body,body_completeness='complete' WHERE id=@id`, pgx.StrictNamedArgs{"body": tc.body, "id": mail})
				return err
			}); err != nil {
				t.Fatal(err)
			}
			blob := blobstore.NewMemory()
			if tc.file != "" {
				e.CaptureMailFile(t, blob, mail, "proposal.txt", "text/plain", []byte(tc.file))
			}
			brain := &salaryReadingBrain{}
			engine := NewConfidentialityVerdictEngine(e.Pool, brain, slog.Default()).WithObjectStore(blob)
			if err := engine.RunWorkspace(ctx, 1); err != nil {
				t.Fatal(err)
			}
			if len(brain.prompts) != 1 || (tc.tail == "" && strings.Contains(brain.prompts[0], last)) ||
				(tc.tail != "" && !strings.Contains(brain.prompts[0], tc.tail)) {
				t.Fatal("unexpected evidence boundary")
			}
			if got := threadStatus(t, e, question); got != tc.status {
				t.Fatalf("status %q, want %q", got, tc.status)
			}
			if open := activityAudience(t, e, mail) == "workspace"; open != (tc.status == capture.VerdictCleared) {
				t.Fatalf("workspace visibility %t", open)
			}
		})
	}
}

func TestMailRevisionAttachmentBoundaries(t *testing.T) {
	t.Parallel()
	var longPDF bytes.Buffer
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddPage()
	pdf.SetFont("Helvetica", "", 10)
	pdf.MultiCell(0, 5, strings.Repeat("Proposal ", confidentialityCVChars/8), "", "L", false)
	if err := pdf.Output(&longPDF); err != nil {
		t.Fatal(err)
	}
	const calendar = "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nSUMMARY:Review\r\n"
	const end = "\r\nEND:VEVENT\r\nEND:VCALENDAR"
	for _, tc := range []struct {
		name, file, mime string
		raw              []byte
		status           string
	}{
		{"schedule", "invite.ics", "text/plain", []byte(calendar + "COMMENT:Discuss delivery" + end), capture.VerdictCleared},
		{"folded private note", "invite.ics", "text/plain", []byte(calendar + "COMMENT:Minh Tran | Senior devel\r\n oper | 2450" + end), capture.VerdictHeld},
		{"nested file", "invite.ics", "text/plain", []byte(calendar + "ATTACH:another.pdf" + end), capture.VerdictUnsure},
		{"too much PDF text", "proposal.pdf", "application/pdf", longPDF.Bytes(), capture.VerdictUnsure},
		{"image", "photo.png", "image/png", make([]byte, storekit.InlineMailImageCeiling), capture.VerdictUnsure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := integration.Setup(t)
			mail := seedHeldThreadMail(t, e, "file", "client@example.test", "Review")
			question := seedThreadQuestion(t, e, "file", mail)
			blob := blobstore.NewMemory()
			e.CaptureMailFile(t, blob, mail, tc.file, tc.mime, tc.raw)
			brain := &salaryReadingBrain{}
			engine := NewConfidentialityVerdictEngine(e.Pool, brain, slog.Default()).WithObjectStore(blob)
			if err := engine.RunWorkspace(revisionContext(t), 1); err != nil {
				t.Fatal(err)
			}
			if got := threadStatus(t, e, question); got != tc.status {
				t.Fatalf("status %q want %q", got, tc.status)
			}
			if open := activityAudience(t, e, mail) == "workspace"; open != (tc.status == capture.VerdictCleared) {
				t.Fatalf("workspace visibility %t", open)
			}
		})
	}
}

type narrowReviewLane struct{ *scriptedConfidentialityBrain }

func (narrowReviewLane) PromptWindow() int { return 32 }

func TestMailRevisionCannotTrustACutPrompt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedHeldThreadMail(t, e, "small", "client@example.test", "Review")
	q := seedThreadQuestion(t, e, "small", id)
	lane := narrowReviewLane{&scriptedConfidentialityBrain{ownerDSN: testdb.For(t).OwnerDSN, kind: confidentialityOrdinary, confidence: .99, id: q}}
	if err := NewConfidentialityVerdictEngine(e.Pool, lane, slog.Default()).RunWorkspace(revisionContext(t), 1); err != nil {
		t.Fatal(err)
	}
	if threadStatus(t, e, q) != capture.VerdictUnsure || activityAudience(t, e, id) != "participants" {
		t.Fatal("trusted an opening answer beyond the prompt window")
	}
}

func TestMailRevisionRetractsPersonalContactDespiteUnreadFile(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	const sender = "relative@example.test"
	id := seedHeldThreadMail(t, e, "private", sender, "Birthday")
	q := seedThreadQuestion(t, e, "private", id)
	contact := seedCapturedContact(t, e, sender)
	blob := blobstore.NewMemory()
	e.CaptureMailFile(t, blob, id, "photo.png", "image/png", []byte("unread"))
	lane := &scriptedConfidentialityBrain{ownerDSN: testdb.For(t).OwnerDSN, kind: confidentialityPersonal, confidence: .99, id: q}
	if err := NewConfidentialityVerdictEngine(e.Pool, lane, slog.Default()).WithObjectStore(blob).RunWorkspace(revisionContext(t), 1); err != nil {
		t.Fatal(err)
	}
	if !contactIsArchived(t, e, contact) || threadStatus(t, e, q) != capture.VerdictHeld {
		t.Fatal("incomplete evidence prevented a personal restriction")
	}
}

func TestSettledThreadRefreshesOwnerMailAfterPrivacyReview(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)
	first := seedHeldThreadMail(t, e, "review", "buyer@example.test", "Proposal")
	reply := seedHeldThreadMail(t, e, "review", "buyer@example.test", "Approved")
	seedHeldThreadMail(t, e, "review", "buyer@example.test", "Earlier")
	corrected := seedHeldThreadMail(t, e, "review", "buyer@example.test", "Correction")
	original, err := e.Activities.MailSnapshot(reader, corrected)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Activities.CorrectMailWork(reader, corrected, activities.MailDecisionKey{Digest: original.Evidence.Digest}, new("automation")); err != nil {
		t.Fatal(err)
	}
	other := seedHeldThreadMail(t, e, "other", "buyer@example.test", "Separate")
	addImportRowFor(t, e, reply, e.Rep2)
	question := seedThreadQuestion(t, e, "review", first)
	snap, err := e.Activities.MailSnapshot(reader, first)
	if err != nil {
		t.Fatal(err)
	}
	key := activities.MailDecisionKey{Digest: snap.Evidence.Digest}
	if err := e.Activities.SaveMailPrediction(reader, first, key, activities.MailAssessment{Work: "work", Origin: "machine", Reason: "decision"}); err != nil {
		t.Fatal(err)
	}
	var active capture.MailLease
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE capture_import SET mail_due_at=CASE
			WHEN activity_id=@reply AND user_id=@reader THEN now() ELSE now()+interval '1 hour' END
			WHERE activity_id IN (@reply,@other)`,
			pgx.StrictNamedArgs{"reply": reply, "reader": e.Rep1, "other": other}); err != nil {
			return err
		}
		leases, err := capture.PendingOwnerMail(ctx, tx)
		if err != nil {
			return err
		}
		if len(leases) != 1 {
			return fmt.Errorf("claimed %d imports", len(leases))
		}
		active = leases[0]
		return active.Claim(ctx, tx)
	}); err != nil {
		t.Fatal(err)
	}
	brain := &scriptedConfidentialityBrain{ownerDSN: testdb.For(t).OwnerDSN, kind: confidentialityPersonnel, confidence: 0.99, id: question}
	engine := NewConfidentialityVerdictEngine(e.Pool, brain, slog.Default())
	if err := engine.RunWorkspace(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		if err := active.Checkpoint(ctx, tx, capture.FinishMail); !errors.Is(err, apperrors.ErrConflict) {
			return fmt.Errorf("expected checkpoint conflict, got %v", err)
		}
		leases, err := capture.PendingOwnerMail(ctx, tx)
		if err != nil {
			return err
		}
		if len(leases) != 2 {
			return fmt.Errorf("got %d leases, want the finished and in-flight assessments", len(leases))
		}
		for _, l := range leases {
			if l.Reader != e.Rep1 || (l.Activity != first && l.Activity != reply) {
				return fmt.Errorf("unexpected refresh for reader %s activity %s", l.Reader, l.Activity)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestHiddenMailDoesNotHoldBackTheReadersRefresh(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]int{"only hidden mail is left": 1, "visible mail is left too": 0} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := integration.Setup(t)
			ctx := config.WithBound(e.Admin(), config.Bound(revisionContext(t)))
			reader := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)
			hidden := seedHeldThreadMail(t, e, "review", "buyer@example.test", "Withdrawn")
			judged := seedHeldThreadMail(t, e, "review", "buyer@example.test", "Proposal")
			if want == 0 {
				seedHeldThreadMail(t, e, "review", "buyer@example.test", "Undecided")
			}
			question := seedThreadQuestion(t, e, "review", hidden)
			snap, err := e.Activities.MailSnapshot(reader, judged)
			if err != nil {
				t.Fatal(err)
			}
			key := activities.MailDecisionKey{Digest: snap.Evidence.Digest}
			if err := e.Activities.SaveMailPrediction(reader, judged, key, activities.MailAssessment{Work: "work", Origin: "machine", Reason: "decision"}); err != nil {
				t.Fatal(err)
			}
			if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `UPDATE activity SET hidden_at=now() WHERE id=@id`, pgx.StrictNamedArgs{"id": hidden})
				return err
			}); err != nil {
				t.Fatal(err)
			}
			brain := &scriptedConfidentialityBrain{ownerDSN: testdb.For(t).OwnerDSN, kind: confidentialityOrdinary, confidence: 0.99, id: question}
			if err := NewConfidentialityVerdictEngine(e.Pool, brain, slog.Default()).RunWorkspace(ctx, 1); err != nil {
				t.Fatal(err)
			}
			if got, other := activityAudience(t, e, judged), activityAudience(t, e, hidden); got != "workspace" || other != "participants" {
				t.Fatalf("the visible mail is %q and the hidden mail %q", got, other)
			}
			var leases []capture.MailLease
			if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) (err error) {
				leases, err = capture.PendingOwnerMail(ctx, tx)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if len(leases) != want || (want == 1 && leases[0].Activity != judged) {
				t.Fatalf("got the leases %+v, want %d for the mail just judged", leases, want)
			}
		})
	}
}

func TestMailRevisionKeepsSigningLinksPrivateBeforeInference(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedHeldThreadMail(t, e, "signature", "customer@example.test", "Review")
	q := seedThreadQuestion(t, e, "signature", id)
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(e.Admin(), `UPDATE activity SET body='Review https://app.hellosign.com/t/guest' WHERE id=@id`, pgx.StrictNamedArgs{"id": id})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	lane := countingDocumentBrain{calls: &calls}
	if err := NewConfidentialityVerdictEngine(e.Pool, lane, slog.Default()).RunWorkspace(revisionContext(t), 1); err != nil {
		t.Fatal(err)
	}
	if calls != 0 || activityAudience(t, e, id) != "participants" || threadStatus(t, e, q) != capture.VerdictHeld {
		t.Fatal("signing request reached ordinary review")
	}
}
