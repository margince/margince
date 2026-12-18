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

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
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
	t.Run("open task", func(t *testing.T) { checkOfferSend(t, false) })
	t.Run("archived task", func(t *testing.T) { checkOfferSend(t, true) })
}

func checkOfferSend(t *testing.T, archived bool) {
	t.Parallel()
	e := setupReconcile(t)
	buyer := e.proposalBuyer(t)
	e.WsExec(t, `INSERT INTO role_assignment(role_id,user_id) SELECT id,@user FROM role WHERE key='rep'`, pgx.NamedArgs{"user": e.Rep1})
	reader := e.offerSeller()
	at := clocktest.Now(t).Add(-time.Hour)
	key := ids.NewV7().String() + "@example.test"
	mail, _, err := e.Activities.LogActivity(reader, activities.LogActivityInput{
		Kind: "email", Direction: new("outbound"), Subject: new("Proposal"), Body: new("Our proposal is attached."), OccurredAt: &at,
		Source: "manual", SourceSystem: new("email"), SourceID: &key, ThreadKey: key, EmailFrom: "seller@team.example", EmailTo: []string{proposalAddress}, Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: buyer}},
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
	assertReviewTarget(t, task)
	move := task.FollowUpMove
	guard := &crmcontracts.FollowUpGuard{TaskId: task.Id, TaskVersion: task.Version, SourceVersion: move.Basis.SourceVersion}
	adapter := newCommsAdapter(e.Pool, nil, nil, SendPath{PublicBaseURL: "https://mail.example.test", Delivery: realDeliveryStager(t, e.Env)})
	send := func(blind ...string) error {
		_, err := adapter.store.SendEmail(reader, activities.FromActivity(ids.From[ids.ActivityKind](anchor)), activities.SendEmailInput{
			Recipients: []string{proposalAddress}, Bcc: blind, Subject: "Re: Proposal", Body: "Would you like to discuss the proposal?", ConsentPurpose: "newsletter", FollowUpGuard: guard,
		}, adapter.gate, adapter.stager)
		return err
	}
	if archived {
		retired, err := e.Activities.ArchiveActivity(e.Admin(), ids.From[ids.ActivityKind](ids.UUID(task.Id)), task.Version)
		if err != nil {
			t.Fatal(err)
		}
		if retired.Version == nil || *retired.Version <= *task.Version {
			t.Fatal("archive did not advance the task version")
		}
		guard.TaskVersion = retired.Version
		if err := send(); !errors.Is(err, apperrors.ErrConflict) {
			t.Fatalf("archived task: %v", err)
		}
		if count := e.WsCount(t, `SELECT count(*) FROM comms_outbound WHERE answers_activity_id=@mail`, pgx.NamedArgs{"mail": anchor}); count != 0 {
			t.Fatalf("archived task staged %d deliveries", count)
		}
		return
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
	if err := send(); err != nil {
		t.Fatal(err)
	}
	if err := send(); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("stale tab: %v", err)
	}
	if count := e.WsCount(t, `SELECT count(*) FROM comms_outbound WHERE answers_activity_id=@mail AND thread_key=@thread`, pgx.NamedArgs{"mail": anchor, "thread": key}); count != 1 {
		t.Fatalf("got %d deliveries on the original thread", count)
	}
}
