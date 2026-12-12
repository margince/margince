// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A request the buyer made in a call goes through the settlement pass as a
// mail request does. The model reads the call's ask as the first message
// of the buyer. The buyer's later mail follows it, in the prompt it has.

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestTheSettlementPassOffersTheModelTheAskMadeInACall(t *testing.T) {
	t.Parallel()
	o := setupOwed(t)
	pat := o.contact(t, "Pat Buyer", "pat@customer.example")
	pipeline, open, _ := integration.DealFixture(t, o.e)
	deal := o.e.SeedDeal(t, "Call deal", pipeline, open, &o.owner)

	const ask = "Please call me before 11:00, we want to sign this week."
	callAt := o.now.Add(-3 * time.Hour)
	subject, body, source := "Call with Pat", "Pat Buyer: "+ask, "transcript"
	call, _, err := o.e.Activities.LogActivity(o.e.Admin(), activities.LogActivityInput{
		Kind: "call", Subject: &subject, Body: &body, OccurredAt: &callAt, SourceSystem: &source, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}, {EntityType: "contact", EntityID: pat}},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := ids.UUID(call.Id)
	books := principal.WithActor(o.e.Admin(), principal.Principal{
		Type: principal.PrincipalSystem, ID: "system:transcript_read",
		Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: integration.AccountRepPerms.Objects},
	})
	files := activities.NewStore(o.e.DB()).WithRecordZone(func(context.Context, pgx.Tx) (*time.Location, error) { return time.UTC, nil })
	if err := database.WithTx(books, o.e.Pool, func(tx pgx.Tx) error {
		filed, err := files.FileTranscriptRequestTx(books, tx, activities.TranscriptRequest{
			Source: ids.From[ids.ActivityKind](request), Buyer: ids.From[ids.ContactKind](pat), Party: "Pat Buyer", Ask: ask, AsOf: callAt.Add(time.Hour),
		})
		if err == nil && !filed {
			t.Fatal("the request in the call was not filed")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	const withdrawal = "No need to call, I will sign online."
	mail := o.capture(t, owedMail{
		from: "pat@customer.example", to: o.seat, subject: "Re: our call", authenticated: true,
		messageID: "withdrawal-after-call@customer.example", at: o.now.Add(-time.Hour), body: withdrawal,
	})
	integration.LinkActivity(t, integration.OwnerConn(t), mail, "deal", deal)

	reply, err := json.Marshal(settlePayload{Results: []settleResult{{ID: "r1", Verdict: activities.RequestSettled, Confidence: 0.95}}})
	if err != nil {
		t.Fatal(err)
	}
	brain := ai.NewFakeClient().Script(string(reply))
	settler := NewRequestSettler(o.e.Pool, brain, func() time.Time { return o.now }, slog.Default())
	if err := settler.RunWorkspace(o.judge(), 2); err != nil {
		t.Fatal(err)
	}
	calls := brain.Calls()
	if len(calls) != 1 {
		t.Fatalf("the model was called %d times, want once for the call request", len(calls))
	}
	payload := string(calls[0].Payload)
	if !strings.Contains(payload, ask) || !strings.Contains(payload, withdrawal) || strings.Index(payload, ask) > strings.Index(payload, withdrawal) {
		t.Fatalf("the model was offered %s, want the call's ask first and the buyer's mail after it", payload)
	}
	if done := o.e.WsScalar(t, `SELECT is_done::text FROM activity WHERE source_system = 'email_request' AND source_activity_id = $1`, request); done != "true" {
		t.Errorf("the reminder of the call is done=%s after the settled verdict, want true", done)
	}
}
