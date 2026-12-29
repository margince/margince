// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/handsent"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func stoppedDeliveryOfCensusState(b *requestBuilder, req *censusRequest) {
	user, err := ids.Parse(b.me)
	if err != nil {
		b.t.Fatal(err)
	}
	ctx := principal.WithActor(principal.WithCorrelationID(context.Background(), ids.NewV7()), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + b.me, UserID: user, Permissions: AdminPerms, SeatType: principal.SeatFull,
	})
	db := b.e.DB()
	registry := capture.NewRegistry(db, nil, internalMailAuthority{}, b.e.Vault)
	registry.Register(internalMailConnector{})
	connection, err := registry.Connect(ctx, "gmail", connector.Auth("fixture-token"))
	if err != nil {
		b.t.Fatalf("connecting the stopped delivery mailbox: %v", err)
	}
	subject := "Census stopped delivery " + ids.NewV7().String()
	mail := made(b.t, b.e, "/v1/activities", AnyMap{"kind": "email", "subject": subject, "source": "manual", "direction": "outbound"})
	sentCopy := made(b.t, b.e, "/v1/activities", AnyMap{"kind": "email", "subject": subject, "source": "manual", "direction": "outbound"})
	activity, err := ids.Parse(mail.ID)
	if err != nil {
		b.t.Fatal(err)
	}
	captured, err := ids.Parse(sentCopy.ID)
	if err != nil {
		b.t.Fatal(err)
	}
	now := clocktest.Now(b.t)
	store := comms.NewStore(db, func() time.Time { return now }, activities.NewStore(db))
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := store.StageTx(ctx, tx, comms.StageInput{ActivityID: ids.From[ids.ActivityKind](activity), Provider: "gmail", ConnectionID: connection, MessageID: ids.NewV7().String() + "@example.test", Subject: subject, Recipients: []string{"buyer@example.test"}}); err != nil {
			return err
		}
		return store.AdoptHandSentTx(ctx, tx, handsent.Copy{Seat: user, Connection: connection, Activity: ids.From[ids.ActivityKind](captured), Provider: "gmail", Subject: subject, To: []string{"buyer@example.test"}, SentAt: now.Add(time.Minute)})
	}); err != nil {
		b.t.Fatalf("stopping a hand-sent delivery: %v", err)
	}
	var stopped, archived bool
	if err := b.e.Pool.QueryRow(ctx, `SELECT o.reason='sent_by_hand' AND o.status='parked', a.archived_at IS NOT NULL FROM comms_outbound o CROSS JOIN activity a WHERE o.activity_id=@activity AND a.id=@archived`, pgx.NamedArgs{"activity": activity, "archived": b.archived}).Scan(&stopped, &archived); err != nil {
		b.t.Fatal(err)
	}
	if !stopped {
		b.t.Fatal("the captured copy did not stop the waiting delivery")
	}
	if archived {
		mustCall(b.t, b.e, "DELETE", "/v1/activities/"+mail.ID, nil, http.StatusOK, nil)
	}
	req.subject = mail.ID
	req.path = strings.Replace(req.path, req.pathRecord(), mail.ID, 1)
}

func billingStageOfPipeline(b *requestBuilder, req *censusRequest) {
	if b.place.in != "body" || b.place.at != "billing_asked_from_stage_id" {
		return
	}
	pipeline, _ := stagesBeside(b, b.archived)
	req.path = strings.Replace(req.path, req.pathRecord(), pipeline, 1)
}
