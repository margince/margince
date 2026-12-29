// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const proposalAddress = "offer@customer.example"

func (e *reconcileEnv) offerSeller() context.Context {
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, reconcilePerms)
	seller, _ := principal.Actor(ctx)
	seller.SeatType = principal.SeatFull
	return principal.WithActor(ctx, seller)
}

func (e *reconcileEnv) proposalBuyer(t *testing.T) ids.UUID {
	t.Helper()
	buyer := e.SeedContact(t, "Buyer", &e.Rep1)
	e.WsExec(t, `INSERT INTO contact_email(contact_id,email,email_type,is_primary,source,captured_by)
 VALUES (@buyer,@address,'work',true,'manual','human:x')`, pgx.NamedArgs{"buyer": buyer, "address": proposalAddress})
	consents := consent.NewStore(e.DB())
	purpose, err := consents.CreatePurpose(e.Admin(), "newsletter", "Newsletter", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := consents.Record(e.Admin(), consent.RecordInput{ContactID: ids.From[ids.ContactKind](buyer), PurposeID: purpose.ID, NewState: "granted", PolicyText: new("Send me offers.")}); err != nil {
		t.Fatal(err)
	}
	return buyer
}

func TestOfferReviewChecksBothTabsBeforeStaging(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"unchanged", "edited", "reassigned", "recovery", "receipt lost", "receipt lost, empty id", "thread", "thread edited", "joint"} {
		t.Run(change, func(t *testing.T) { checkProposalSend(t, change) })
	}
}

func checkProposalSend(t *testing.T, change string) {
	t.Helper()
	e := setupReconcile(t)
	buyer := e.proposalBuyer(t)
	e.WsExec(t, `INSERT INTO role_assignment(role_id,user_id) SELECT id,@user FROM role WHERE key='rep'`, pgx.NamedArgs{"user": e.Rep1})
	reader := e.offerSeller()
	at := clocktest.Now(t).Add(-time.Hour)
	key := ids.NewV7().String() + "@example.test"
	buyers := []string{proposalAddress}
	if change == "joint" {
		buyers = append(buyers, "partner@customer.example")
	}
	mail, _, err := e.Activities.LogActivity(reader, activities.LogActivityInput{
		Kind: "email", Direction: new("outbound"), Subject: new("Proposal"), Body: new("Our proposal is attached."), OccurredAt: &at,
		Source: "manual", SourceSystem: new("email"), SourceID: &key, ThreadKey: key, EmailFrom: "seller@team.example", EmailTo: buyers, Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: buyer}},
	})
	if err != nil {
		t.Fatal(err)
	}
	anchor := ids.UUID(mail.Id)
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	before, _, err := e.Activities.ListActivities(reader, activities.ListActivitiesInput{SourceSystem: new(provenance.OvernightReconcileSource), SourceActivityID: new(ids.From[ids.ActivityKind](anchor))})
	if err != nil || len(before) != 0 {
		t.Fatalf("contact alone produced deal work: %d, %v", len(before), err)
	}
	deal := e.SeedDeal(t, "Offer", e.pipeline, e.open, &e.Rep1)
	e.linkActivity(t, anchor, deal)
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	tasks, _, err := e.Activities.ListActivities(reader, activities.ListActivitiesInput{SourceSystem: new(provenance.OvernightReconcileSource), SourceActivityID: new(ids.From[ids.ActivityKind](anchor))})
	if err != nil || len(tasks) != 1 {
		t.Fatalf("got %d tasks: %v", len(tasks), err)
	}
	task := tasks[0]
	if change == "joint" {
		e.checkJointFollowUp(reader, t, key, ids.UUID(task.Id), buyers)
		return
	}
	assertReviewTarget(t, task)
	move := task.FollowUpMove
	guard := &commonapi.FollowUpGuard{TaskId: task.Id, TaskVersion: task.Version, SourceVersion: move.Basis.SourceVersion}
	other, _, err := e.Activities.LogActivity(reader, activities.LogActivityInput{Kind: "task", TaskType: new(commonapi.TaskTypeReachOut), Subject: new("Ask about billing"), Source: "manual", AssigneeID: new(ids.From[ids.UserKind](e.Rep1)), Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: buyer}}})
	if err != nil {
		t.Fatal(err)
	}
	e.WsExec(t, `UPDATE activity SET created_at=created_at-interval '2 days' WHERE id=@other`, pgx.NamedArgs{"other": other.Id})
	adapter := newCommsAdapter(e.Pool, nil, nil, SendPath{PublicBaseURL: "https://mail.example.test", Delivery: realDeliveryStager(t, e.Env)})
	send := func(blind ...string) error {
		_, err := adapter.store.SendEmail(reader, activities.FromActivity(ids.From[ids.ActivityKind](anchor)), activities.SendEmailInput{
			Recipients: []string{proposalAddress}, Bcc: blind, Subject: "Re: Proposal", Body: "Would you like to discuss the proposal?", ConsentPurpose: "newsletter", FollowUpGuard: guard,
		}, adapter.gate, adapter.stager)
		return err
	}
	if err := send(proposalAddress); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("the guarded buyer must stay in To: %v", err)
	}
	guard.TaskVersion = new(*task.Version + 1)
	if err := send(); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("stale task: %v", err)
	}
	stillOpen, err := e.Activities.GetActivity(reader, ids.From[ids.ActivityKind](ids.UUID(task.Id)), storekit.LiveOnly)
	if err != nil || stillOpen.IsDone == nil || *stillOpen.IsDone {
		t.Fatalf("failed send lost the task: %v", err)
	}
	guard.TaskVersion = task.Version
	if change == "thread" || change == "thread edited" {
		guard = nil
	}
	if err := send(); err != nil {
		t.Fatal(err)
	}
	if guard != nil {
		if err := send(); !errors.Is(err, apperrors.ErrConflict) {
			t.Fatalf("stale tab: %v", err)
		}
	}
	if count := e.WsCount(t, `SELECT count(*) FROM comms_outbound WHERE (@plain OR answers_activity_id=@mail) AND thread_key=@thread`, pgx.NamedArgs{"plain": guard == nil, "mail": anchor, "thread": key}); count != 1 {
		t.Fatalf("got %d deliveries on the original thread", count)
	}

	if change == "edited" || change == "thread edited" || change == "reassigned" {
		edit := activities.UpdateActivityInput{IfVersion: task.Version}
		if change == "edited" || change == "thread edited" {
			edit.Subject = new("Call after the board meeting")
		} else {
			edit.AssigneeID = new(ids.From[ids.UserKind](e.Rep2))
		}
		if _, err := e.Activities.UpdateActivity(e.Admin(), ids.From[ids.ActivityKind](ids.UUID(task.Id)), edit); err != nil {
			t.Fatal(err)
		}
	}
	e.checkReviewDelivery(reader, t, anchor, ids.UUID(task.Id), change)
	if got := e.WsCount(t, `SELECT count(*) FROM activity WHERE id=@other AND NOT is_done`, pgx.NamedArgs{"other": other.Id}); got != 1 {
		t.Fatal("the reply closed a different task")
	}
}

func (e *reconcileEnv) checkReviewDelivery(reader context.Context, t *testing.T, anchor, task ids.UUID, change string) {
	t.Helper()
	var delivery, email ids.UUID
	if err := e.Pool.QueryRow(reader, `SELECT id,activity_id FROM comms_outbound WHERE thread_key=(SELECT thread_key FROM activity WHERE id=@anchor)`, pgx.NamedArgs{"anchor": anchor}).Scan(&delivery, &email); err != nil {
		t.Fatal(err)
	}
	settle := sentPartySettlement(e.Pool)
	system := principal.SystemActing(reader, "system:completion-test")
	check := func(done bool) {
		t.Helper()
		row, err := e.Activities.GetActivity(e.Admin(), ids.From[ids.ActivityKind](task), storekit.LiveOnly)
		if err != nil {
			t.Fatal(err)
		}
		if row.IsDone == nil || *row.IsDone != done {
			t.Fatalf("expected task completion state %v", done)
		}
	}
	answers := func() {
		t.Helper()
		if err := e.DB().Tx(system, func(tx pgx.Tx) error {
			_, err := e.Activities.CompleteContactTasksAnsweredByTx(system, tx, ids.From[ids.ActivityKind](email))
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	answers()
	check(false)
	sink := NewCaptureSink(e.Pool, CaptureConfig{})
	admit := sink.AdmitActivityParties
	if change == "recovery" {
		admit = func(context.Context, ids.ActivityID) error { return errors.New("receipt processing unavailable") }
	}
	store := NewMailDeliveryStore(e.Pool, admit)
	if providerID, lost := map[string]string{"receipt lost": "accepted-review", "receipt lost, empty id": ""}[change]; lost {
		if err := store.ParkTransmitted(sendWorkerScope(reader), delivery, "receipt not written", providerID); err != nil {
			t.Fatal(err)
		}
		answers()
		check(true)
		return
	}
	if err := store.RecordSent(sendWorkerScope(reader), delivery, connector.SendReceipt{ProviderMessageID: "accepted-review"}); err != nil {
		t.Fatal(err)
	}
	if change == "recovery" {
		check(false)
		if err := sink.RecoverPartyAdmissions(system, 200); err != nil {
			t.Fatal(err)
		}
	}
	completes := change == "unchanged" || change == "recovery" || change == "thread"
	check(completes)
	if err := settle(system, delivery); err != nil {
		t.Fatal(err)
	}
	check(completes)
	want := 0
	if completes {
		want = 1
		seller := e.As(e.Rep1, nil, integration.AdminPerms)
		audit, version := homeTaskCompletionUndo(seller, t, e.Env, clocktest.Now(t).Add(-time.Hour))
		if _, err := restoreSeamFor(e.Env).Restore(seller, entityTypeActivity, task, audit, version); err != nil {
			t.Fatal(err)
		}
		if err := settle(system, delivery); err != nil {
			t.Fatal(err)
		}
		check(false)
	}
	if err := e.DB().Tx(system, func(tx pgx.Tx) error {
		_, _, err := e.Activities.CompleteAnsweredTasksTx(system, tx, ids.UUID{}, 100)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	check(false)
	if got := e.WsCount(t, `SELECT count(*) FROM audit_log a JOIN comms_outbound c ON c.activity_id::text=a.evidence->>'task_answered_by' WHERE a.entity_id=@task AND c.id=@delivery`, pgx.NamedArgs{"task": task, "delivery": delivery}); got != want {
		t.Fatalf("got %d completions for one receipt, want %d", got, want)
	}
}

func (e *reconcileEnv) checkJointFollowUp(reader context.Context, t *testing.T, thread string, task ids.UUID, buyers []string) {
	t.Helper()
	system := principal.SystemActing(reader, "system:joint-offer")
	for _, tc := range []struct {
		key    string
		to, cc []string
		want   int
	}{
		{thread + "-other", buyers, nil, 0},
		{thread, buyers[:1], buyers[1:], 0},
		{thread, buyers, nil, 1},
	} {
		_, _, err := e.Activities.LogActivity(reader, activities.LogActivityInput{
			Kind: "email", Direction: new("outbound"), Subject: new("Re: Proposal"), Source: "manual", SourceSystem: new("email"),
			SourceID: new(ids.NewV7().String() + "@example.test"), ThreadKey: tc.key, EmailFrom: "seller@team.example", EmailTo: tc.to, EmailCc: tc.cc, CounterpartyOutboundAttested: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := e.DB().Tx(system, func(tx pgx.Tx) error {
			_, n, err := e.Activities.CompleteAnsweredTasksTx(system, tx, ids.UUID{}, 100)
			if err == nil && n != tc.want {
				t.Errorf("thread %q to %v: completed %d, want %d", tc.key, tc.to, n, tc.want)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if n := e.WsCount(t, `SELECT count(*) FROM activity WHERE id=@id AND is_done`, pgx.NamedArgs{"id": task}); n != tc.want {
			t.Fatal("wrong joint review state")
		}
	}
}
