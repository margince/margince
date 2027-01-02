// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// heldForALogo is a thread as the verdict left it while every image held it:
// an ordinary answer resolved to unsure through the engine's own writer.
type heldForALogo struct {
	mail, reply, question ids.UUID
}

type logoCase struct {
	key, subject string
	kind         string
	confidence   float64
	files        []threadFile
	replyFiles   []threadFile
	// before and open change the mail before and while its question stands,
	// after once it is resolved.
	before, open, after func(t *testing.T, e *integration.Env, blob blobstore.Store, mail, question ids.UUID)
}

func seedHeldForALogo(t *testing.T, e *integration.Env, blob blobstore.Store, c logoCase) heldForALogo {
	t.Helper()
	subject := c.subject
	if subject == "" {
		subject = "Review"
	}
	out := heldForALogo{mail: seedHeldThreadMail(t, e, c.key, "client@example.test", subject)}
	for _, f := range c.files {
		e.CaptureMailFile(t, blob, out.mail, f.name, f.mime, f.body)
	}
	if c.before != nil {
		c.before(t, e, blob, out.mail, ids.Nil)
	}
	out.question = seedThreadQuestion(t, e, c.key, out.mail)
	if c.open != nil {
		c.open(t, e, blob, out.mail, out.question)
	}
	out.reply = seedHeldThreadMail(t, e, c.key, "client@example.test", "Re: "+subject)
	for _, f := range c.replyFiles {
		e.CaptureMailFile(t, blob, out.reply, f.name, f.mime, f.body)
	}
	engine := NewConfidentialityVerdictEngine(e.Pool, &alwaysOrdinaryBrain{}, slog.Default())
	ctx := engine.workspaceCtx(context.Background())
	claimed, err := engine.threads.ClaimDue(ctx, 1)
	if err != nil || len(claimed) != 1 || claimed[0].ID != out.question {
		t.Fatalf("claiming %s: %v %v", c.key, claimed, err)
	}
	kind, confidence := c.kind, c.confidence
	if kind == "" {
		kind = confidentialityOrdinary
	}
	if confidence == 0 {
		confidence = .95
	}
	if err := engine.apply(ctx, claimed[0], capture.VerdictUnsure, kind, confidence); err != nil {
		t.Fatalf("resolving %s: %v", c.key, err)
	}
	if c.after != nil {
		c.after(t, e, blob, out.mail, out.question)
	}
	return out
}

type logoChange = func(t *testing.T, e *integration.Env, blob blobstore.Store, mail, question ids.UUID)

// stored writes state no writer of the product can reach from a test.
func storedChange(query string) logoChange {
	return func(t *testing.T, e *integration.Env, _ blobstore.Store, mail, question ids.UUID) {
		t.Helper()
		if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), query,
				pgx.NamedArgs{"mail": mail, "question": question, "user": e.Rep1})
			return err
		}); err != nil {
			t.Fatalf("changing the stored state: %v", err)
		}
	}
}

// restoredBody rewrites the mail through the body restore's own writer.
func restoredBody(t *testing.T, e *integration.Env, _ blobstore.Store, mail, _ ids.UUID) {
	t.Helper()
	ctx := principal.SystemActing(principal.WithCorrelationID(context.Background(), ids.NewV7()), "system:datatask-test")
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		r := activities.MailBodyRestoration{Activity: mail, Body: "a text nobody judged", Completeness: "complete"}
		if err := tx.QueryRow(ctx, `SELECT version, body FROM activity WHERE id = $1`, mail).
			Scan(&r.Version, &r.StoredBody); err != nil {
			return err
		}
		restored, _, err := activities.RestoreMailBodyTx(ctx, tx, r)
		if err == nil && !restored {
			t.Error("the body was not restored")
		}
		return err
	}); err != nil {
		t.Fatalf("restoring the body: %v", err)
	}
}

func lateLogo(t *testing.T, e *integration.Env, blob blobstore.Store, mail, _ ids.UUID) {
	t.Helper()
	e.CaptureMailFile(t, blob, mail, "late.png", "image/png", pngOfSize(800))
}

const staffCostBody = `Minh Tran | Senior developer | 2450
Lan Pham | Developer | 1980
Duc Le | Tester | 1500`

func estimateLogoHeld(ctx context.Context, t *testing.T, e *integration.Env) int64 {
	t.Helper()
	return estimateThreadHolds(ctx, t, e, logoHeldThreadsDataTask(e.Pool))
}

func TestTheLogoTaskOpensThreadsALogoAloneHeldAndRunsOnce(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	blob := blobstore.NewMemory()
	ctx := principal.SystemActing(revisionContext(t), "system:datatask-test")
	logo := []threadFile{mailLogo}
	opens := seedHeldForALogo(t, e, blob, logoCase{key: "opens", files: logo, replyFiles: logo})
	held := map[string]logoCase{
		"image at the ceiling": {files: []threadFile{mailLogo, {"photo.png", "image/png", pngOfSize(storekit.InlineMailImageCeiling)}}},
		"private image name":   {files: []threadFile{mailLogo, {"invoice.png", "image/png", pngOfSize(900)}}},
		"another file":         {files: []threadFile{mailLogo, {"offer.pdf", "application/pdf", []byte("%PDF-1.4 broken")}}},
		"a reply's document":   {files: logo, replyFiles: []threadFile{{"plan.csv", "text/plain", []byte("Plan,March\n")}}},
		"no logo at all":       {},
		"sensitive":            {files: logo, kind: confidentialityPersonnel},
		"below the floor":      {files: logo, confidence: .5},
		"marked confidential":  {files: logo, subject: "Confidential: review"},
		"signing link": {files: logo, before: storedChange(`UPDATE activity
			SET body = 'https://app.hellosign.com/t/0a1b2c3d4e5f' WHERE id = @mail`)},
		"staff costs": {files: logo, before: storedChange(`UPDATE activity SET body = '` + staffCostBody + `' WHERE id = @mail`)},
		"staff costs in a reply": {files: logo, after: storedChange(`UPDATE activity SET body = '` + staffCostBody + `'
			WHERE id <> @mail AND thread_key = 'staff costs in a reply'`)},
		"cut mail":                {files: logo, before: storedChange(`UPDATE activity SET body_completeness = 'partial' WHERE id = @mail`)},
		"longer than the preview": {files: logo, before: storedChange(`UPDATE activity SET body = repeat('x ', 900) WHERE id = @mail`)},
		"edited while open":       {files: logo, open: restoredBody},
		"an edit begun before the question": {files: logo, after: storedChange(`INSERT INTO audit_log
			(actor_type, actor_id, action, entity_type, entity_id, after, occurred_at)
			SELECT 'system', 'system:test', 'update', 'activity', @mail, '{"body": "changed"}', created_at - interval '1 minute'
			  FROM capture_thread_verdict WHERE id = @question`)},
		"a participant put back": {files: logo, after: storedChange(`INSERT INTO audit_log
			(actor_type, actor_id, action, entity_type, entity_id, after, evidence)
			VALUES ('system', 'system:test', 'activity_relink', 'activity', @mail, '{"entity_type": "contact"}', '{"reason": "own_address_released"}')`)},
		"edited after the verdict": {files: logo, after: restoredBody},
		"a file added later":       {files: logo, after: lateLogo},
		"withheld file":            {files: logo, after: storedChange(`UPDATE attachment SET bytes_withheld = true, storage_key = '' WHERE activity_id = @mail`)},
		"owner kept it":            {files: logo, after: storedChange(`UPDATE capture_thread_verdict SET status = 'held_by_owner' WHERE id = @question`)},
		"owner shared":             {files: logo, after: storedChange(`UPDATE capture_thread_verdict SET status = 'shared_by_owner' WHERE id = @question`)},
	}
	seeded := map[string]heldForALogo{}
	for name, c := range held {
		c.key = name
		seeded[name] = seedHeldForALogo(t, e, blob, c)
	}
	for _, id := range []ids.UUID{opens.mail, opens.reply} {
		if got := activityAudience(t, e, id); got != "participants" {
			t.Fatalf("a seeded message is %q, want participants", got)
		}
	}

	task := logoHeldThreadsDataTask(e.Pool)
	task.Steps[0].Limit, task.Steps[0].MinLimit = 2, 1
	runMachineAddressTask(ctx, t, e, task)

	if got := threadStatus(t, e, opens.question); got == capture.VerdictUnsure {
		t.Fatalf("the logo-only thread is still %q", got)
	}
	if got := activityAudience(t, e, opens.mail); got != "workspace" {
		t.Fatalf("the judged mail is %q, want workspace", got)
	}
	// Under revision checks a reply is read by its own check, never by the task.
	if got := activityAudience(t, e, opens.reply); got != "participants" {
		t.Fatalf("the unread reply is %q, want participants", got)
	}
	for name, s := range seeded {
		for _, id := range []ids.UUID{s.mail, s.reply} {
			if got := activityAudience(t, e, id); got != "participants" {
				t.Errorf("%s: a message is %q, want participants", name, got)
			}
		}
	}
	audits := func() int {
		return e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_type = 'activity' AND entity_id = $1`, opens.mail)
	}
	before := audits()
	if before == 0 || e.WsCount(t, `SELECT count(*) FROM event_outbox WHERE envelope->'entity'->>'id' = $1::text`, opens.mail) == 0 {
		t.Fatal("the opening wrote no audit row or no event")
	}

	// A replay from the start, as a lost cursor gives, changes nothing.
	if err := database.WithTx(datatask.Acting(ctx, task.ID), e.Pool, func(tx pgx.Tx) error {
		out, err := task.Steps[0].Batch(datatask.Acting(ctx, task.ID), tx, datatask.BatchIn{Limit: 100})
		if out.Changed != 0 {
			t.Errorf("the replay changed %d threads", out.Changed)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if after := audits(); after != before {
		t.Fatalf("a second run raised the audit rows from %d to %d", before, after)
	}
}

func TestTheLogoTaskLeavesAMailboxThatNowHoldsEverything(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	blob := blobstore.NewMemory()
	ctx := principal.SystemActing(e.Admin(), "system:datatask-test")
	s := seedHeldForALogo(t, e, blob, logoCase{
		key: "posture", files: []threadFile{mailLogo},
		after: storedChange(`UPDATE capture_connection SET mail_posture = 'held' WHERE user_id = @user`),
	})
	if got := estimateLogoHeld(ctx, t, e); got != 0 {
		t.Fatalf("estimate = %d, want 0", got)
	}
	runMachineAddressTask(ctx, t, e, logoHeldThreadsDataTask(e.Pool))
	if got := activityAudience(t, e, s.mail); got != "participants" {
		t.Fatalf("the mail is %q, want participants", got)
	}
}

// Without revision checks a live verdict covers a seen sender's replies. The
// task cannot tell whether such a reply once got a worse answer of its own.
func TestTheLogoTaskLeavesEveryReplyToItsOwnCheck(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	blob := blobstore.NewMemory()
	ctx := principal.SystemActing(withoutRevisionChecks(t), "system:datatask-test")
	s := seedHeldForALogo(t, e, blob, logoCase{key: "covered", files: []threadFile{mailLogo}, replyFiles: []threadFile{mailLogo}})
	runMachineAddressTask(ctx, t, e, logoHeldThreadsDataTask(e.Pool))
	if got := activityAudience(t, e, s.mail); got != "workspace" {
		t.Errorf("the judged mail is %q, want workspace", got)
	}
	if got := activityAudience(t, e, s.reply); got != "participants" {
		t.Errorf("the reply is %q, want participants", got)
	}
	if got := threadStatus(t, e, s.question); got != capture.VerdictPending {
		t.Errorf("the question is %q, want pending at the reply", got)
	}
}

// heldMailbox gives the seat a second mailbox that holds everything.
const heldMailbox = `INSERT INTO capture_connection (user_id, provider, status, credential_ref, mail_posture)
	VALUES (@user, 'imap', 'connected', 'vault:test', 'held')`

func TestTheLogoTaskLeavesAThreadAnAlwaysHeldMailboxDelivered(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	blob := blobstore.NewMemory()
	ctx := principal.SystemActing(withoutRevisionChecks(t), "system:datatask-test")
	logo := []threadFile{mailLogo}
	cases := map[string]heldForALogo{
		"reply held at import": seedHeldForALogo(t, e, blob, logoCase{
			key: "held at import", files: logo,
			after: storedChange(`UPDATE capture_import i SET posture_at_import = 'held' FROM activity a
				WHERE a.id = i.activity_id AND a.thread_key = 'held at import' AND a.id <> @mail`),
		}),
	}
	storedChange(heldMailbox)(t, e, blob, ids.Nil, ids.Nil)
	cases["reply from a mailbox that holds now"] = seedHeldForALogo(t, e, blob, logoCase{
		key: "holds now", files: logo,
		after: storedChange(`UPDATE capture_import i SET delivered_by = ARRAY[(SELECT ` + storekit.MailboxMarkSQL("c") + `
				FROM capture_connection c WHERE c.user_id = @user AND c.mail_posture = 'held')]
			FROM activity a WHERE a.id = i.activity_id AND a.thread_key = 'holds now' AND a.id <> @mail`),
	})
	runMachineAddressTask(ctx, t, e, logoHeldThreadsDataTask(e.Pool))
	for name, s := range cases {
		if got := threadStatus(t, e, s.question); got != capture.VerdictUnsure {
			t.Errorf("%s: the thread is %q, want unsure", name, got)
		}
		for _, id := range []ids.UUID{s.mail, s.reply} {
			if got := activityAudience(t, e, id); got != "participants" {
				t.Errorf("%s: a message is %q, want participants", name, got)
			}
		}
	}
}

// A split conversation inherits its answer, which names a mail of the old one.
func TestTheLogoTaskLeavesAnAnswerCarriedFromAnotherThread(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	blob := blobstore.NewMemory()
	ctx := principal.SystemActing(revisionContext(t), "system:datatask-test")
	s := seedHeldForALogo(t, e, blob, logoCase{key: "before the split", files: []threadFile{mailLogo}})
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		if err := capture.CarryThreadVerdictsTx(ctx, tx, "before the split", "after the split"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE activity SET thread_key = 'after the split' WHERE id = $1`, s.mail)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	runMachineAddressTask(ctx, t, e, logoHeldThreadsDataTask(e.Pool))
	if got := activityAudience(t, e, s.mail); got != "participants" {
		t.Fatalf("the mail is %q, want participants", got)
	}
}

func TestTheLogoTaskRollsBackWhollyAndRefusesABadCursor(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	blob := blobstore.NewMemory()
	s := seedHeldForALogo(t, e, blob, logoCase{key: "rollback", files: []threadFile{mailLogo}})
	task := logoHeldThreadsDataTask(e.Pool)
	ctx := datatask.Acting(principal.SystemActing(revisionContext(t), "system:datatask-test"), task.ID)
	aborted := errors.New("the ledger write failed")
	err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		out, err := task.Steps[0].Batch(ctx, tx, datatask.BatchIn{Limit: 10})
		if err != nil {
			return err
		}
		if out.Changed != 1 {
			t.Errorf("the batch changed %d threads, want 1", out.Changed)
		}
		return aborted
	})
	if !errors.Is(err, aborted) {
		t.Fatalf("batch = %v", err)
	}
	if got, audience := threadStatus(t, e, s.question), activityAudience(t, e, s.mail); got != capture.VerdictUnsure || audience != "participants" {
		t.Fatalf("after the rollback the thread is %q and the mail %q", got, audience)
	}
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		_, err := task.Steps[0].Batch(ctx, tx, datatask.BatchIn{Limit: 10, Cursor: []byte(`"not an id"`)})
		return err
	}); err == nil {
		t.Fatal("a malformed cursor was accepted")
	}
}

// A reply from a sender the verdict never saw is read by its own check.
func TestTheLogoTaskLeavesAReplyFromAnUnseenSender(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	blob := blobstore.NewMemory()
	ctx := principal.SystemActing(withoutRevisionChecks(t), "system:datatask-test")
	s := seedHeldForALogo(t, e, blob, logoCase{key: "unseen", files: []threadFile{mailLogo}})
	storedChange(`UPDATE activity SET counterparty_email = 'counsel@example.test'
		WHERE thread_key = 'unseen' AND id <> @mail`)(t, e, blob, s.mail, s.question)
	runMachineAddressTask(ctx, t, e, logoHeldThreadsDataTask(e.Pool))
	if got := activityAudience(t, e, s.mail); got != "workspace" {
		t.Errorf("the judged mail is %q, want workspace", got)
	}
	if got := activityAudience(t, e, s.reply); got != "participants" {
		t.Errorf("the unseen sender's reply is %q, want participants", got)
	}
}

// The logo goes away in a transaction that commits while the task reads it. The
// task waits for that write and then holds the thread.
func TestTheLogoTaskWaitsForALogoThatIsBeingArchived(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	blob := blobstore.NewMemory()
	ctx := principal.SystemActing(revisionContext(t), "system:datatask-test")
	s := seedHeldForALogo(t, e, blob, logoCase{key: "archived meanwhile", files: []threadFile{mailLogo}})
	archiver, err := integration.FreshOwnerConn(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archiver.Exec(ctx, `UPDATE attachment SET archived_at = now() WHERE activity_id = $1`, s.mail); err != nil {
		t.Fatal(err)
	}
	task := logoHeldThreadsDataTask(e.Pool)
	var taskErr error
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		taskErr = database.WithTx(datatask.Acting(ctx, task.ID), e.Pool, func(tx pgx.Tx) error {
			_, err := task.Steps[0].Batch(datatask.Acting(ctx, task.ID), tx, datatask.BatchIn{Limit: 10})
			return err
		})
	}()
	testdb.AwaitQueuedBehind(t, integration.OwnerConn(t), int32(archiver.Conn().PgConn().PID()), 1, returned, "the logo task")
	if err := archiver.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	<-returned
	if taskErr != nil {
		t.Fatal(taskErr)
	}
	if got, audience := threadStatus(t, e, s.question), activityAudience(t, e, s.mail); got != capture.VerdictUnsure || audience != "participants" {
		t.Errorf("after the logo was archived the thread is %q and the mail %q, want it still held", got, audience)
	}
}
