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
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// offerReview is an automatic deal review on a proposal the seller mailed to
// one buyer, as the overnight sweep files it.
type offerReview struct {
	e             *reconcileEnv
	seller        context.Context
	buyer, anchor ids.UUID
	thread        string
	review        crmcontracts.Activity
}

func seedOfferReview(t *testing.T) offerReview {
	t.Helper()
	e := setupReconcile(t)
	o := offerReview{e: e, buyer: e.proposalBuyer(t), thread: ids.NewV7().String() + "@example.test"}
	e.WsExec(t, `INSERT INTO role_assignment(role_id,user_id) SELECT id,@user FROM role WHERE key='rep'`, pgx.NamedArgs{"user": e.Rep1})
	o.seller = e.offerSeller()
	at := clocktest.Now(t).Add(-time.Hour)
	mail, _, err := e.Activities.LogActivity(o.seller, activities.LogActivityInput{
		Kind: "email", Direction: new("outbound"), Subject: new("Proposal"), Body: new("Our proposal is attached."), OccurredAt: &at,
		Source: "manual", SourceSystem: new("email"), SourceID: &o.thread, ThreadKey: o.thread, EmailFrom: "seller@team.example",
		EmailTo: []string{proposalAddress}, Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: o.buyer}},
	})
	if err != nil {
		t.Fatal(err)
	}
	o.anchor = ids.UUID(mail.Id)
	e.linkActivity(t, o.anchor, e.SeedDeal(t, "Offer", e.pipeline, e.open, &e.Rep1))
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	reviews, _, err := e.Activities.ListActivities(o.seller, activities.ListActivitiesInput{
		SourceSystem: new(provenance.OvernightReconcileSource), SourceActivityID: new(ids.From[ids.ActivityKind](o.anchor)),
	})
	if err != nil || len(reviews) != 1 {
		t.Fatalf("got %d deal reviews: %v", len(reviews), err)
	}
	o.review = reviews[0]
	return o
}

func (o offerReview) reviewDone(t *testing.T) bool {
	t.Helper()
	row, err := o.e.Activities.GetActivity(o.e.Admin(), ids.From[ids.ActivityKind](ids.UUID(o.review.Id)), storekit.LiveOnly)
	if err != nil || row.IsDone == nil {
		t.Fatalf("reading the review: %v", err)
	}
	return *row.IsDone
}

func TestAHardBouncedReplyLeavesTheDealReviewOpen(t *testing.T) {
	t.Parallel()
	for name, guarded := range map[string]bool{"from the review": true, "on the thread": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, when := range []string{"early", "late", "after human edit"} {
				t.Run(when, func(t *testing.T) { checkBouncedReviewReply(t, guarded, when) })
			}
		})
	}
}

func checkBouncedReviewReply(t *testing.T, guarded bool, when string) {
	t.Helper()
	o := seedOfferReview(t)
	e := o.e
	var guard *crmcontracts.FollowUpGuard
	if guarded {
		guard = &crmcontracts.FollowUpGuard{TaskId: o.review.Id, TaskVersion: o.review.Version, SourceVersion: o.review.FollowUpMove.Basis.SourceVersion}
	}
	adapter := newCommsAdapter(e.Pool, nil, nil, SendPath{PublicBaseURL: "https://mail.example.test", Delivery: realDeliveryStager(t, e.Env)})
	if _, err := adapter.store.SendEmail(o.seller, activities.FromActivity(ids.From[ids.ActivityKind](o.anchor)), activities.SendEmailInput{
		Recipients: []string{proposalAddress}, Subject: "Re: Proposal", Body: "Would you like to discuss the proposal?", ConsentPurpose: "newsletter", FollowUpGuard: guard,
	}, adapter.gate, adapter.stager); err != nil {
		t.Fatal(err)
	}
	var delivery ids.UUID
	var messageID string
	if err := e.Pool.QueryRow(o.seller, `SELECT id,message_id FROM comms_outbound WHERE thread_key=@thread`, pgx.NamedArgs{"thread": o.thread}).Scan(&delivery, &messageID); err != nil {
		t.Fatal(err)
	}
	// The receipt lands while party admission is down, so the review is
	// settled later by the recovery sweep, after the provider bounced the mail.
	unavailable := func(context.Context, ids.ActivityID) error { return errors.New("receipt processing unavailable") }
	if err := NewMailDeliveryStore(e.Pool, unavailable).RecordSent(sendWorkerScope(o.seller), delivery, connector.SendReceipt{ProviderMessageID: "accepted-review"}); err != nil {
		t.Fatal(err)
	}
	if o.reviewDone(t) {
		t.Fatal("the review closed before the receipt was processed; the case below would prove nothing")
	}
	if when != "early" {
		if err := sentPartySettlement(e.Pool)(principal.SystemActing(o.seller, "system:completion-test"), delivery); err != nil {
			t.Fatal(err)
		}
		if !o.reviewDone(t) {
			t.Fatal("expected a completed review before the report")
		}
	}
	if when == "after human edit" {
		id := ids.From[ids.ActivityKind](ids.UUID(o.review.Id))
		task, err := e.Activities.GetActivity(e.Admin(), id, storekit.LiveOnly)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = e.Activities.UpdateActivity(e.Admin(), id, activities.UpdateActivityInput{IfVersion: task.Version, Subject: new("Confirmed by phone")}); err != nil {
			t.Fatal(err)
		}
	}
	reporter := principal.WithCorrelationID(principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalConnector, ID: "connector:gmail", UserID: e.Rep1, OnBehalfOf: e.Rep1,
	}), ids.NewV7())
	if err := newBounceSink(e.Pool, nil).RecordBounce(reporter, connector.BounceReport{
		MessageID: messageID, Recipient: proposalAddress, Kind: connector.BounceHard, Reason: "550 5.1.1 user unknown",
	}); err != nil {
		t.Fatal(err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM comms_outbound WHERE id=@delivery AND bounced_at IS NOT NULL`, pgx.NamedArgs{"delivery": delivery}); n != 1 {
		t.Fatal("the bounce was not recorded on the reply")
	}
	system := principal.SystemActing(o.seller, "system:completion-test")
	if err := NewCaptureSink(e.Pool, CaptureConfig{}).RecoverPartyAdmissions(system, 200); err != nil {
		t.Fatal(err)
	}
	if o.reviewDone(t) != (when == "after human edit") {
		t.Error("a bounced reply must undo only untouched completions")
	}
}
