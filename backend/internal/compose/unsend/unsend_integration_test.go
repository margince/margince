// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package unsend_test

// "Try again now" and "Cancel sending" on a fired message whose delivery has
// not reached the provider. The message is scheduled, fired and staged by the
// writers production runs. So the delivery row, its queued job and the saved
// copy are the ones a sender's message leaves.

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/unsend"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	buyerAddress  = "buyer@buyer.test"
	grantedPhrase = "Fixture: the subject was shown this sentence and agreed to it."
	sendJobKind   = "comms_send_email"
)

// noAlarm arms nothing: each case fires the message itself.
type noAlarm struct{}

func (noAlarm) ScheduleTx(context.Context, pgx.Tx, ids.UUID, time.Time) error { return nil }

// fixture is a rep's scheduled reply that fired and waits for its first attempt.
type fixture struct {
	e         *integration.Env
	svc       *unsend.Service
	send      compose.SendPath
	rep       context.Context
	anchor    ids.ActivityID
	scheduled ids.UUID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	return newFixtureSentFrom(t, nil)
}

// newFixtureSentFrom schedules the reply from the mailbox pick seeds, under
// the production mailbox pre-flight. A nil pick leaves the mailbox unchosen.
func newFixtureSentFrom(t *testing.T, pick func(e *integration.Env) ids.UUID) fixture {
	t.Helper()
	return newFixtureAnswering(t, pick, func(e *integration.Env, contact ids.UUID) ids.UUID {
		return seedInboundMail(t, e, contact)
	})
}

func seedInboundMail(t *testing.T, e *integration.Env, contact ids.UUID) ids.UUID {
	t.Helper()
	anchor := ids.NewV7()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(context.Background(), `
			INSERT INTO activity (id, kind, direction, subject, occurred_at, source, captured_by)
			VALUES ($1, 'email', 'inbound', 'Retrofit quote', now(), 'manual', 'human:x')`, anchor); err != nil {
			return err
		}
		_, err := tx.Exec(context.Background(), `
			INSERT INTO activity_link (id, activity_id, entity_type, contact_id)
			VALUES ($1, $2, 'contact', $3)`, ids.NewV7(), anchor, contact)
		return err
	}); err != nil {
		t.Fatalf("seed the thread: %v", err)
	}
	return anchor
}

// newFixtureAnswering schedules the reply to the mail seedAnchor files for the buyer.
func newFixtureAnswering(
	t *testing.T, pick func(e *integration.Env) ids.UUID, seedAnchor func(e *integration.Env, contact ids.UUID) ids.UUID,
) fixture {
	t.Helper()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)
	inserter, err := jobs.NewInserter(e.Pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("jobs.NewInserter: %v", err)
	}
	send := compose.SendPath{PublicBaseURL: "https://mail.example.test", Delivery: compose.NewDeliveryStager(e.Pool, inserter)}
	var from ids.UUID
	if pick != nil {
		from = pick(e)
		send.SendAuthority = compose.MailAuthorityForTest(compose.CaptureRegistryWithoutConnectorsForTest(e.Pool, keyvault.NewMemory()))
	}
	svc := compose.NewUnsend(e.Pool, send)
	if svc == nil {
		t.Fatal("NewUnsend returned no service for a delivery machinery that holds a runner")
	}
	f := fixture{e: e, svc: svc, send: send, rep: e.As(e.Rep1, []ids.UUID{e.Team1}, integration.SchedulerPerms)}
	e.WsExec(t, `INSERT INTO role_assignment (role_id, user_id) SELECT r.id, $1 FROM role r WHERE r.key = 'rep'`, e.Rep1)

	contact := e.SeedContact(t, "Buyer Contact", &e.Rep1)
	e.WsExec(t, `INSERT INTO contact_email (contact_id, email, email_type, is_primary, source, captured_by) VALUES ($1, $2, 'work', true, 'manual', 'human:x')`, contact, buyerAddress)
	consents := consent.NewStore(compose.InstallationDB(e.Pool))
	purpose, err := consents.CreatePurpose(e.Admin(), "newsletter", "Newsletter", false, "")
	if err != nil {
		t.Fatalf("create the purpose: %v", err)
	}
	wording := grantedPhrase
	if _, err := consents.Record(e.Admin(), consent.RecordInput{
		ContactID: ids.From[ids.ContactKind](contact), PurposeID: purpose.ID, NewState: "granted", PolicyText: &wording,
	}); err != nil {
		t.Fatalf("grant consent: %v", err)
	}
	f.anchor = ids.From[ids.ActivityKind](seedAnchor(e, contact))

	later := activities.SendSchedule{At: clocktest.Now(t).Add(2 * time.Hour), TZ: "Europe/Berlin"}
	out, err := f.svc.Sends.SendOrSchedule(f.rep, activities.FromActivity(f.anchor), activities.SendEmailInput{
		Recipients: []string{buyerAddress}, Subject: "Retrofit quote", Body: "Here is the quote.",
		HTMLBody: "<p>Here is the quote.</p>", ConsentPurpose: "newsletter", FromConnection: from,
	}, &later, compose.NewBounceResend(e.Pool, send).Gate, send.Delivery, noAlarm{})
	if err != nil || out.Scheduled == nil {
		t.Fatalf("scheduling the message: %+v, %v", out, err)
	}
	f.scheduled = out.Scheduled.ID
	e.WsExec(t, `UPDATE scheduled_send SET scheduled_at = now() - interval '1 minute' WHERE id = $1`, f.scheduled)
	if err := compose.DriveScheduledSendForTest(context.Background(), e.Pool, e.WS, f.scheduled,
		compose.SendOrigin{PublicBaseURL: "https://mail.example.test"}); err != nil {
		t.Fatalf("firing the message: %v", err)
	}
	return f
}

func (f fixture) read(t *testing.T) activities.ScheduledSend {
	t.Helper()
	row, err := f.svc.Sends.GetScheduledSend(f.rep, f.scheduled)
	if err != nil {
		t.Fatalf("reading the scheduled message: %v", err)
	}
	return row
}

func (f fixture) sendJobs(t *testing.T, state string) int {
	t.Helper()
	return f.e.WsCount(t, `SELECT count(*) FROM river_job WHERE kind = $1 AND state::text = $2`, sendJobKind, state)
}

func TestAFiredMessageThatHasNotLeftReadsItsAttemptsAndTheLadder(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.e.WsExec(t, `UPDATE comms_outbound SET attempts = 3, reason = 'transient fault, will retry: the provider could not be reached'`)

	row := f.read(t)
	if row.Status != activities.ScheduledStatusReleased || row.DeliveryStatus != "in_progress" {
		t.Fatalf("row reads %q %q, want released and in progress", row.Status, row.DeliveryStatus)
	}
	if row.DeliveryAttempts != 3 || row.DeliveryMaxAttempts != 10 || row.DeliveryHandoverStarted ||
		row.DeliveryLastFault != "transient fault, will retry: the provider could not be reached" {
		t.Errorf("delivery state = attempts %d of %d, handover %v, fault %q",
			row.DeliveryAttempts, row.DeliveryMaxAttempts, row.DeliveryHandoverStarted, row.DeliveryLastFault)
	}
}

func TestCancelSendingBeforeAnyAttemptParksTheDeliveryAndReturnsTheDraft(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	delivery := ids.MustParse(f.e.WsScalar(t, `SELECT id::text FROM comms_outbound`))
	copyID := f.read(t).ActivityID

	cancelled, err := f.svc.CancelSending(f.rep, f.scheduled)
	if err != nil {
		t.Fatalf("CancelSending: %v", err)
	}
	if cancelled.Status != activities.ScheduledStatusCancelled {
		t.Errorf("row reads %q, want cancelled", cancelled.Status)
	}
	if got := f.e.WsScalar(t, `SELECT status || '/' || (parked_at IS NULL)::text || '/' || reason FROM comms_outbound WHERE id = $1`, delivery); got != "parked/true/"+comms.SenderStoppedReason {
		t.Errorf("delivery = %q, want parked without parked_at and the sender's reason", got)
	}
	if n := f.sendJobs(t, "cancelled"); n != 1 || f.sendJobs(t, "available") != 0 {
		t.Errorf("send jobs: %d cancelled, %d available, want the one queued job cancelled", n, f.sendJobs(t, "available"))
	}
	if f.e.WsScalar(t, `SELECT (archived_at IS NOT NULL)::text FROM activity WHERE id = $1`, copyID) != "true" {
		t.Error("the saved copy written at release is not archived")
	}
	draft, err := f.svc.Sends.GetMailDraft(f.rep, activities.MailDraftAnchor{Type: "activity", ID: f.anchor.UUID})
	if err != nil {
		t.Fatalf("the sender's draft for the anchor: %v", err)
	}
	if draft.Content.Subject != "Retrofit quote" || draft.Content.Body != "Here is the quote." || len(draft.Content.To) != 1 || draft.Content.To[0] != buyerAddress {
		t.Errorf("draft = %+v, want the frozen message", draft.Content)
	}
	if f.e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_type = 'comms_outbound' AND entity_id = $1`, delivery) != 1 {
		t.Error("the stop wrote no audit row for the delivery")
	}

	worker := compose.SendWorkerContext(context.Background(), f.e.WS)
	if _, err := compose.NewMailDeliveryStore(f.e.Pool, nil).Load(worker, delivery); !errors.Is(err, comms.ErrTerminal) {
		t.Errorf("a later job run loads the delivery with %v, want the terminal answer that makes it do nothing", err)
	}
	if _, err := f.svc.CancelSending(f.rep, f.scheduled); !errors.Is(err, activities.ErrSendNotWaiting) {
		t.Errorf("a second cancel = %v, want the not-waiting refusal", err)
	}
}

// seedSendingMailbox connects a Gmail mailbox for the rep that holds the send grant.
func seedSendingMailbox(t *testing.T, e *integration.Env, label string) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	e.WsExec(t, `INSERT INTO capture_connection (id, provider, user_id, status, account_label, provider_scopes)
		VALUES ($1, 'gmail', $2, 'connected', $3, ARRAY['https://www.googleapis.com/auth/gmail.send'])`, id, e.Rep1, label)
	return id
}

func TestACancelledMessageReopensAndGoesOutFromTheMailboxItsSenderChose(t *testing.T) {
	t.Parallel()
	var chosen ids.UUID
	f := newFixtureSentFrom(t, func(e *integration.Env) ids.UUID {
		seedSendingMailbox(t, e, "rep@first.test")
		chosen = seedSendingMailbox(t, e, "rep@second.test")
		return chosen
	})
	if _, err := f.svc.CancelSending(f.rep, f.scheduled); err != nil {
		t.Fatalf("CancelSending: %v", err)
	}
	draft, err := f.svc.Sends.GetMailDraft(f.rep, activities.MailDraftAnchor{Type: "activity", ID: f.anchor.UUID})
	if err != nil {
		t.Fatalf("the sender's draft for the anchor: %v", err)
	}
	if draft.Content.FromConnection != chosen {
		t.Fatalf("the reopened draft goes out from %v, want the chosen mailbox %v", draft.Content.FromConnection, chosen)
	}

	out, err := f.svc.Sends.SendOrSchedule(f.rep, activities.FromActivity(f.anchor), activities.SendEmailInput{
		Recipients: draft.Content.To, Subject: draft.Content.Subject, Body: draft.Content.Body,
		HTMLBody: draft.Content.HTMLBody, ConsentPurpose: "newsletter", FromConnection: draft.Content.FromConnection,
	}, nil, compose.NewBounceResend(f.e.Pool, f.send).Gate, f.send.Delivery, noAlarm{})
	if err != nil || out.Scheduled != nil {
		t.Fatalf("sending the reopened draft: %+v, %v", out, err)
	}
	if got := f.e.WsScalar(t, `SELECT connection_id::text FROM comms_outbound WHERE status = 'pending'`); got != chosen.String() {
		t.Errorf("the new delivery goes out through %q, want the chosen mailbox %s", got, chosen)
	}
}

func TestACancelledMessageWhoseMailboxWasRemovedReopensOnTheAutomaticChoice(t *testing.T) {
	t.Parallel()
	var chosen ids.UUID
	f := newFixtureSentFrom(t, func(e *integration.Env) ids.UUID {
		seedSendingMailbox(t, e, "rep@first.test")
		chosen = seedSendingMailbox(t, e, "rep@second.test")
		return chosen
	})
	f.e.WsExec(t, `UPDATE capture_connection SET status = 'disconnected' WHERE id = $1`, chosen)

	if _, err := f.svc.CancelSending(f.rep, f.scheduled); err != nil {
		t.Fatalf("CancelSending with the chosen mailbox gone: %v", err)
	}
	draft, err := f.svc.Sends.GetMailDraft(f.rep, activities.MailDraftAnchor{Type: "activity", ID: f.anchor.UUID})
	if err != nil {
		t.Fatalf("the sender's draft for the anchor: %v", err)
	}
	if !draft.Content.FromConnection.IsZero() {
		t.Errorf("the reopened draft names the removed mailbox %v, want the automatic choice", draft.Content.FromConnection)
	}
	if got := f.e.WsScalar(t, `SELECT coalesce(from_connection_id::text, 'automatic') FROM mail_draft`); got != "automatic" {
		t.Errorf("the stored draft keeps mailbox %q, want none", got)
	}
}

func TestCancelSendingIsRefusedWhileAnAttemptHoldsTheTransmitLease(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	delivery := ids.MustParse(f.e.WsScalar(t, `SELECT id::text FROM comms_outbound`))
	release, held, err := f.svc.Leases.TryHoldTransmitLease(context.Background(), delivery)
	if err != nil || !held {
		t.Fatalf("taking the lease as an attempt would: held=%v err=%v", held, err)
	}
	defer release(context.Background())

	if _, err := f.svc.CancelSending(f.rep, f.scheduled); !errors.Is(err, activities.ErrSendOnItsWay) {
		t.Fatalf("CancelSending under a held lease = %v, want the on-its-way refusal", err)
	}
	if row := f.read(t); row.Status != activities.ScheduledStatusReleased {
		t.Errorf("row reads %q after a refused cancel, want released", row.Status)
	}
	if got := f.e.WsScalar(t, `SELECT status FROM comms_outbound WHERE id = $1`, delivery); got != "pending" {
		t.Errorf("delivery = %q after a refused cancel, want pending", got)
	}
	if f.sendJobs(t, "available") != 1 {
		t.Error("the queued job changed under a refused cancel")
	}
}

func TestCancelSendingLeavesEverythingAloneWhenTheSenderHoldsADraftThere(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if _, err := f.svc.Sends.SaveMailDraft(f.rep, activities.MailDraftAnchor{Type: "activity", ID: f.anchor.UUID},
		activities.MailDraftContent{To: []string{buyerAddress}, Subject: "Another thought", Body: "Typed meanwhile."}, nil); err != nil {
		t.Fatalf("saving the draft the sender already holds: %v", err)
	}

	if _, err := f.svc.CancelSending(f.rep, f.scheduled); !errors.Is(err, activities.ErrDraftPlaceTaken) {
		t.Fatalf("CancelSending = %v, want the draft-place refusal", err)
	}
	if row := f.read(t); row.Status != activities.ScheduledStatusReleased {
		t.Errorf("row reads %q after a refused cancel, want released", row.Status)
	}
	if got := f.e.WsScalar(t, `SELECT status FROM comms_outbound`); got != "pending" {
		t.Errorf("delivery = %q after a refused cancel, want pending", got)
	}
	if f.sendJobs(t, "available") != 1 {
		t.Error("the queued job was cancelled by a cancel that rolled back")
	}
}

// The marker is written by the dispatcher's own store method, as an attempt
// that reached the provider and lost its answer leaves it.
func TestAHandedOverMessageOffersTryAgainButNotCancel(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	delivery := ids.MustParse(f.e.WsScalar(t, `SELECT id::text FROM comms_outbound`))
	worker := compose.SendWorkerContext(context.Background(), f.e.WS)
	if err := compose.NewMailDeliveryStore(f.e.Pool, nil).MarkHandover(worker, delivery); err != nil {
		t.Fatalf("marking the handover: %v", err)
	}
	f.e.WsExec(t, `UPDATE river_job SET state = 'retryable', attempt = 1, scheduled_at = now() + interval '3 hours' WHERE kind = $1`, sendJobKind)

	if row := f.read(t); !row.DeliveryHandoverStarted || row.DeliveryStatus != "in_progress" {
		t.Fatalf("row reads handover %v, status %q, want a handover started on a delivery still in progress", row.DeliveryHandoverStarted, row.DeliveryStatus)
	}
	if _, err := f.svc.CancelSending(f.rep, f.scheduled); !errors.Is(err, activities.ErrSendOnItsWay) {
		t.Fatalf("CancelSending after the handover = %v, want the on-its-way refusal", err)
	}
	if got := f.e.WsScalar(t, `SELECT status FROM comms_outbound WHERE id = $1`, delivery); got != "pending" {
		t.Errorf("delivery = %q after a refused cancel, want pending", got)
	}
	if _, err := f.svc.RetryNow(f.rep, f.scheduled); err != nil {
		t.Fatalf("RetryNow after the handover = %v, want the queued attempt moved to now", err)
	}
}

func TestTryAgainNowMovesTheQueuedJobAndQueuesNoSecondOne(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.e.WsExec(t, `UPDATE river_job SET state = 'retryable', attempt = 2, scheduled_at = now() + interval '3 hours' WHERE kind = $1`, sendJobKind)

	row, err := f.svc.RetryNow(f.rep, f.scheduled)
	if err != nil {
		t.Fatalf("RetryNow: %v", err)
	}
	if row.Status != activities.ScheduledStatusReleased {
		t.Errorf("row reads %q, want it still released", row.Status)
	}
	if n := f.e.WsCount(t, `SELECT count(*) FROM river_job WHERE kind = $1`, sendJobKind); n != 1 {
		t.Fatalf("%d send jobs after Try again now, want exactly the one that was queued", n)
	}
	if n := f.e.WsCount(t, `SELECT count(*) FROM river_job WHERE kind = $1 AND state::text = 'available' AND scheduled_at <= now()`, sendJobKind); n != 1 {
		t.Errorf("the queued job does not run now: %d available jobs due", n)
	}
}

func TestTryAgainNowIsRefusedWhileAnAttemptRunsAndAfterTheMessageIsStopped(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.e.WsExec(t, `UPDATE river_job SET state = 'running', attempt = 1, attempted_at = now() WHERE kind = $1`, sendJobKind)
	if _, err := f.svc.RetryNow(f.rep, f.scheduled); !errors.Is(err, activities.ErrAttemptRunning) {
		t.Fatalf("RetryNow while an attempt runs = %v, want the attempt-running refusal", err)
	}

	f.e.WsExec(t, `UPDATE river_job SET state = 'available', attempted_at = NULL WHERE kind = $1`, sendJobKind)
	if _, err := f.svc.CancelSending(f.rep, f.scheduled); err != nil {
		t.Fatalf("CancelSending: %v", err)
	}
	if _, err := f.svc.RetryNow(f.rep, f.scheduled); !errors.Is(err, activities.ErrSendNotWaiting) {
		t.Errorf("RetryNow after a cancel = %v, want the not-waiting refusal", err)
	}
}

func TestTryAgainNowQueuesAnAttemptWhenTheRunnerDiscardedTheJob(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.e.WsExec(t, `UPDATE river_job SET state = 'discarded', finalized_at = now() WHERE kind = $1`, sendJobKind)
	if _, err := f.svc.RetryNow(f.rep, f.scheduled); err != nil {
		t.Fatalf("RetryNow with no job left: %v", err)
	}
	if n := f.e.WsCount(t, `SELECT count(*) FROM river_job WHERE kind = $1 AND state::text = 'available'`, sendJobKind); n != 1 {
		t.Errorf("%d available send jobs after Try again now, want the one it queued", n)
	}
}

func TestAnotherUsersFiredMessageAnswersNotFound(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	other := f.e.As(f.e.Rep2, []ids.UUID{f.e.Team1}, integration.SchedulerPerms)
	if _, err := f.svc.CancelSending(other, f.scheduled); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("CancelSending by another user = %v, want not found", err)
	}
	if _, err := f.svc.RetryNow(other, f.scheduled); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("RetryNow by another user = %v, want not found", err)
	}
}

// A message an agent wrote stays the agent's: the seat it wrote for may not
// hurry it or take it back.
func TestAnAgentWrittenMessageIsNeitherRetriedNorCancelledByItsSeat(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.e.WsExec(t, `UPDATE scheduled_send SET principal_kind = 'agent', agent_actor_id = $2 WHERE id = $1`,
		f.scheduled, ids.NewV7())
	if _, err := f.svc.RetryNow(f.rep, f.scheduled); !errors.Is(err, activities.ErrSendNotWaiting) {
		t.Errorf("RetryNow on an agent's message = %v, want the not-waiting refusal", err)
	}
	if _, err := f.svc.CancelSending(f.rep, f.scheduled); !errors.Is(err, activities.ErrSendNotWaiting) {
		t.Errorf("CancelSending on an agent's message = %v, want the not-waiting refusal", err)
	}
	if got := f.e.WsScalar(t, `SELECT status FROM comms_outbound`); got != "pending" {
		t.Errorf("delivery = %q after refused verbs, want pending", got)
	}
}
