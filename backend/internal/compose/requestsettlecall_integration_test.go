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

// callRequest is a call with a buyer's ask, filed as a request.
type callRequest struct {
	id, deal, pat ids.UUID
	callAt        time.Time
	files         *activities.Store
}

const callAsk = "Please call me before 11:00, we want to sign this week."

// logCall logs the call on a deal and on the buyer Pat, without filing a request.
func logCall(t *testing.T, o *owedEnv) callRequest {
	t.Helper()
	pat := o.contact(t, "Pat Buyer", "pat@customer.example")
	pipeline, open, _ := integration.DealFixture(t, o.e)
	deal := o.e.SeedDeal(t, "Call deal", pipeline, open, &o.owner)
	callAt := o.now.Add(-3 * time.Hour)
	subject, body, source := "Call with Pat", "Pat Buyer: "+callAsk, "transcript"
	call, _, err := o.e.Activities.LogActivity(o.e.Admin(), activities.LogActivityInput{
		Kind: "call", Subject: &subject, Body: &body, OccurredAt: &callAt, SourceSystem: &source, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}, {EntityType: "contact", EntityID: pat}},
	})
	if err != nil {
		t.Fatal(err)
	}
	files := activities.NewStore(o.e.DB()).WithRecordZone(func(context.Context, pgx.Tx) (*time.Location, error) { return time.UTC, nil })
	return callRequest{id: ids.UUID(call.Id), deal: deal, pat: pat, callAt: callAt, files: files}
}

// file files the call's request as the transcript reader does and reports whether a reminder was filed.
func (c callRequest) file(t *testing.T, o *owedEnv) bool {
	t.Helper()
	books := principal.WithActor(o.e.Admin(), principal.Principal{
		Type: principal.PrincipalSystem, ID: "system:transcript_read",
		Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: integration.AccountRepPerms.Objects},
	})
	var filed bool
	if err := database.WithTx(books, o.e.Pool, func(tx pgx.Tx) error {
		var err error
		filed, err = c.files.FileTranscriptRequestTx(books, tx, activities.TranscriptRequest{
			Source: ids.From[ids.ActivityKind](c.id), Buyer: ids.From[ids.ContactKind](c.pat), Party: "Pat Buyer", Ask: callAsk, AsOf: c.callAt.Add(time.Hour),
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return filed
}

// settleOnce runs one settlement pass with a model that settles everything and returns the model calls it made.
func settleOnce(t *testing.T, o *owedEnv) int {
	t.Helper()
	reply, err := json.Marshal(settlePayload{Results: []settleResult{{ID: "r1", Verdict: activities.RequestSettled, Confidence: 0.95}}})
	if err != nil {
		t.Fatal(err)
	}
	brain := ai.NewFakeClient().Script(string(reply))
	settler := NewRequestSettler(o.e.Pool, brain, func() time.Time { return o.now }, slog.Default())
	if err := settler.RunWorkspace(o.judge(), 2); err != nil {
		t.Fatal(err)
	}
	return len(brain.Calls())
}

func TestTheSettlementPassOffersTheModelTheAskMadeInACall(t *testing.T) {
	t.Parallel()
	o := setupOwed(t)
	c := logCall(t, o)
	deal, request, ask := c.deal, c.id, callAsk
	if !c.file(t, o) {
		t.Fatal("the request in the call was not filed")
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

func TestAFiledCallRequestLeavesTheCallsCounterpartyEmailEmpty(t *testing.T) {
	t.Parallel()
	o := setupOwed(t)
	c := logCall(t, o)
	if !c.file(t, o) {
		t.Fatal("the request in the call was not filed")
	}
	if got := o.e.WsScalar(t, `SELECT coalesce(counterparty_email, '<null>') FROM activity WHERE id = $1`, c.id); got != "<null>" {
		t.Errorf("the call carries counterparty_email %q, want NULL: only a message carries one", got)
	}
}

func TestAMailFromAnotherContactOnTheSameDealDoesNotSettleACallRequest(t *testing.T) {
	t.Parallel()
	o := setupOwed(t)
	c := logCall(t, o)
	if !c.file(t, o) {
		t.Fatal("the request in the call was not filed")
	}
	o.contact(t, "Sam Colleague", "sam@customer.example")
	mail := o.capture(t, owedMail{
		from: "sam@customer.example", to: o.seat, subject: "Re: our call", authenticated: true,
		messageID: "other-contact-after-call@customer.example", at: o.now.Add(-time.Hour), body: "I will sign online, no call needed.",
	})
	integration.LinkActivity(t, integration.OwnerConn(t), mail, "deal", c.deal)
	if calls := settleOnce(t, o); calls != 0 {
		t.Fatalf("the model was called %d times, want none: a mail from another contact answers nothing", calls)
	}
	if done := o.e.WsScalar(t, `SELECT is_done::text FROM activity WHERE source_system = 'email_request' AND source_activity_id = $1`, c.id); done != "false" {
		t.Errorf("the reminder of the call is done=%s, want false", done)
	}
}

func TestAHumanReviewedCallGetsNoReminder(t *testing.T) {
	t.Parallel()
	o := setupOwed(t)
	c := logCall(t, o)
	o.e.WsExec(t, `UPDATE activity SET owed_verdict = 'informs_us', owed_verdict_ruleset = 'review', owed_verdict_at = now() - interval '1 day' WHERE id = $1`, c.id)
	o.e.WsExec(t, `INSERT INTO audit_log (actor_type, actor_id, action, entity_type, entity_id, after, evidence)
		VALUES ('human', gen_random_uuid(), 'update', 'activity', $1, '{"owed_verdict": "informs_us"}', '{"reviewed_classification": "true"}')`, c.id)
	if c.file(t, o) {
		t.Fatal("a reminder was reported filed for a call a human classified")
	}
	if got := o.e.WsCount(t, `SELECT count(*) FROM activity WHERE source_system = 'email_request' AND source_activity_id = $1`, c.id); got != 0 {
		t.Errorf("the call holds %d request reminders, want none", got)
	}
	if got := o.e.WsScalar(t, `SELECT owed_verdict FROM activity WHERE id = $1`, c.id); got != "informs_us" {
		t.Errorf("the call's verdict is %q, want the human's informs_us", got)
	}
}
