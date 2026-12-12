// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package unsend_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestSendItAnywayQueuesOneAttemptAndRemembersTheAcknowledgedCopy(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"retryable", "completed"} {
		t.Run(state, func(t *testing.T) {
			var chosen ids.UUID
			f := newFixtureSentFrom(t, func(e *integration.Env) ids.UUID {
				chosen = seedSendingMailbox(t, e, "rep@example.test")
				return chosen
			})
			immediate, err := f.svc.Sends.SendEmail(f.rep, activities.FromActivity(f.anchor), activities.SendEmailInput{Recipients: []string{buyerAddress}, Subject: "Manual retry message", Body: "Here is the quote.", ConsentPurpose: "newsletter", FromConnection: chosen}, compose.NewBounceResend(f.e.Pool, f.send).Gate, f.send.Delivery)
			if err != nil {
				t.Fatal(err)
			}
			initialJobs := f.e.WsCount(t, `SELECT count(*) FROM river_job WHERE kind=$1`, sendJobKind)
			var delivery, activity, connection ids.UUID
			var created time.Time
			if err := database.WithTx(f.rep, f.e.Pool, func(tx pgx.Tx) error {
				return tx.QueryRow(f.rep, `SELECT id,activity_id,connection_id,created_at FROM comms_outbound WHERE activity_id=$1`, immediate.Id).Scan(&delivery, &activity, &connection, &created)
			}); err != nil {
				t.Fatal(err)
			}
			sentAt := created.Add(time.Minute)
			sentCopy, _, err := f.svc.Sends.LogActivity(f.rep, activities.LogActivityInput{Kind: "email", Direction: new("outbound"), Subject: new("Manual retry message"), Body: new("Here is the quote."), OccurredAt: &sentAt})
			if err != nil {
				t.Fatal(err)
			}
			handSent := comms.HandSentCopy{Seat: f.e.Rep1, Connection: connection, Activity: ids.From[ids.ActivityKind](ids.UUID(sentCopy.Id)), Provider: "gmail", Subject: "Manual retry message", To: []string{buyerAddress}, SentAt: sentAt}
			if err := database.WithTx(f.rep, f.e.Pool, func(tx pgx.Tx) error {
				return f.svc.Deliveries.AdoptHandSentTx(f.rep, tx, handSent)
			}); err != nil {
				t.Fatal(err)
			}
			if got := f.e.WsScalar(t, `SELECT status FROM comms_outbound WHERE id=$1`, delivery); got != "parked" {
				t.Fatalf("matched delivery = %s", got)
			}
			f.e.WsExec(t, `UPDATE river_job SET state=$2::river_job_state,attempt=2,finalized_at=CASE WHEN $2='completed' THEN now() ELSE NULL END,scheduled_at=now()+interval '3 hours' WHERE kind=$1`, sendJobKind, state)
			if err := f.svc.RetryHandSent(f.rep, ids.From[ids.ActivityKind](activity)); err != nil {
				t.Fatal(err)
			}
			if got := f.e.WsScalar(t, `SELECT status || '/' || (sent_by_hand_activity_id IS NULL)::text FROM comms_outbound WHERE id=$1`, delivery); got != "pending/false" {
				t.Fatalf("resumed delivery = %s", got)
			}
			if err := database.WithTx(f.rep, f.e.Pool, func(tx pgx.Tx) error { return f.svc.Deliveries.AdoptHandSentTx(f.rep, tx, handSent) }); err != nil {
				t.Fatal(err)
			}
			if got := f.e.WsScalar(t, `SELECT status FROM comms_outbound WHERE id=$1`, delivery); got != "pending" {
				t.Fatalf("recapture undid the explicit retry: %s", got)
			}
			expectedJobs := initialJobs
			if state == "completed" {
				expectedJobs++
			}
			if n := f.e.WsCount(t, `SELECT count(*) FROM river_job WHERE kind=$1`, sendJobKind); n != expectedJobs {
				t.Fatalf("send jobs = %d, want the existing %d", n, initialJobs)
			}
			if n := f.e.WsCount(t, `SELECT count(*) FROM river_job WHERE kind=$1 AND state::text='available' AND scheduled_at<=now()`, sendJobKind); n != 1 {
				t.Fatalf("jobs ready now = %d", n)
			}
			if err := f.svc.RetryHandSent(f.rep, ids.From[ids.ActivityKind](activity)); !errors.Is(err, apperrors.ErrNotFound) {
				t.Fatalf("second resume = %v", err)
			}
		})
	}
}

func TestCapturedCRMDeliveryDoesNotStopAnotherWaitingCopy(t *testing.T) {
	t.Parallel()
	var chosen ids.UUID
	f := newFixtureSentFrom(t, func(e *integration.Env) ids.UUID {
		chosen = seedSendingMailbox(t, e, "rep@example.test")
		return chosen
	})
	input := activities.SendEmailInput{Recipients: []string{buyerAddress}, Subject: "Two waiting copies", Body: "The same quote.", ConsentPurpose: "newsletter", FromConnection: chosen}
	first, err := f.svc.Sends.SendEmail(f.rep, activities.FromActivity(f.anchor), input, compose.NewBounceResend(f.e.Pool, f.send).Gate, f.send.Delivery)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.svc.Sends.SendEmail(f.rep, activities.FromActivity(f.anchor), input, compose.NewBounceResend(f.e.Pool, f.send).Gate, f.send.Delivery)
	if err != nil {
		t.Fatal(err)
	}
	var created time.Time
	if err := database.WithTx(f.rep, f.e.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(f.rep, `SELECT created_at FROM comms_outbound WHERE activity_id=@activity`, pgx.NamedArgs{"activity": first.Id}).Scan(&created); err != nil {
			return err
		}
		return f.svc.Deliveries.AdoptHandSentTx(f.rep, tx, comms.HandSentCopy{Seat: f.e.Rep1, Connection: chosen, Activity: ids.From[ids.ActivityKind](ids.UUID(first.Id)), Provider: "gmail", Subject: input.Subject, To: input.Recipients, SentAt: created.Add(time.Minute)})
	}); err != nil {
		t.Fatal(err)
	}
	if got := f.e.WsCount(t, `SELECT count(*) FROM comms_outbound WHERE activity_id IN (@first,@second) AND status='pending' AND sent_by_hand_activity_id IS NULL`, pgx.NamedArgs{"first": first.Id, "second": second.Id}); got != 2 {
		t.Fatalf("CRM echo changed another waiting delivery: %d pending", got)
	}
}
