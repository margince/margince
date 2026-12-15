// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A buyer's ask made in a call is held as a request, the same way an ask in
// mail is. The call carries the owed verdict and the ask. The deal owner holds
// one request reminder that cites the call and carries the stated window.
// The model reply is a fixed answer of the existing transcript_propose task.
// Its "request" meaning is the model's judgement that this was an ask.

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const callTranscript = "Mira Vale: Thanks for the walkthrough.\n" +
	"Mira Vale: Please call me before 11:00, we want to sign this week.\n" +
	"Priya: Understood."

// requestReply is the fixed answer of transcript_propose for the call above.
func requestReply(t *testing.T, promiser string, state string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"proposals": []map[string]any{{
		"summary": "Call Mira before 11:00", "owner": "Mira Vale", "promiser_ref": promiser,
		"due_date": "", "source_lines": []int{2}, "confidence": 0.9,
		"commitment": &commitmentMeaning{State: state, DeadlinePrecision: "none"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestARequestMadeInACallIsHeldLikeARequestInMail(t *testing.T) {
	t.Parallel()
	e := setupTranscript(t)
	pipeline, open, _ := integration.DealFixture(t, e.Env)
	deal := e.SeedDeal(t, "Call request", pipeline, open, &e.Rep1)
	buyer, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{FullName: "Mira Vale"})
	if err != nil {
		t.Fatal(err)
	}
	e.linkTranscriptContact(t, ids.UUID(buyer.Id))
	integration.LinkActivity(t, integration.OwnerConn(t), e.activity.UUID, "deal", deal)
	meeting := time.Date(2026, 9, 14, 8, 40, 0, 0, time.UTC)
	e.WsExec(t, `UPDATE activity SET body = $2, occurred_at = $3 WHERE id = $1`, e.activity.UUID, callTranscript, meeting)
	now := func() time.Time { return meeting.Add(time.Hour) }

	e.readAt(t, cannedBrain{reply: requestReply(t, "contact:"+buyer.Id.String(), "request")}, now)
	e.readAt(t, cannedBrain{reply: requestReply(t, "contact:"+buyer.Id.String(), "request")}, now)

	const reminders = `SELECT count(*) FROM activity WHERE source_system = 'email_request' AND source_activity_id = $1`
	if got := e.WsCount(t, reminders, e.activity.UUID); got != 1 {
		t.Fatalf("the call holds %d request reminders after two readings, want 1", got)
	}
	if got := e.wsString(t, `SELECT assignee_id::text || ' ' || due_has_time::text || ' ' || to_char(due_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI')
		FROM activity WHERE source_system = 'email_request' AND source_activity_id = $1`, e.activity.UUID); got != e.Rep1.String()+" true 2026-09-14 11:00" {
		t.Errorf("reminder = %q, want the deal owner, a time of day and 11:00 on the call's day", got)
	}
	if got := e.wsString(t, `SELECT owed_verdict || ' ' || owed_ask FROM activity WHERE id = $1`, e.activity.UUID); got != "asks_us Mira Vale: Please call me before 11:00, we want to sign this week." {
		t.Errorf("the call carries %q, want the owed verdict and the buyer's words", got)
	}
}

func TestACallRequestNeedsABuyerWhoSpokeAndAnAskNotAPromise(t *testing.T) {
	t.Parallel()
	for name, reply := range map[string]func(buyer string) string{
		"a promise by the buyer": func(buyer string) string { return requestReply(t, "contact:"+buyer, "open") },
		"an ask with no speaker": func(string) string { return requestReply(t, "", "request") },
	} {
		t.Run(name, func(t *testing.T) {
			e := setupTranscript(t)
			pipeline, open, _ := integration.DealFixture(t, e.Env)
			deal := e.SeedDeal(t, "No request", pipeline, open, &e.Rep1)
			buyer, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{FullName: "Mira Vale"})
			if err != nil {
				t.Fatal(err)
			}
			e.linkTranscriptContact(t, ids.UUID(buyer.Id))
			integration.LinkActivity(t, integration.OwnerConn(t), e.activity.UUID, "deal", deal)
			e.WsExec(t, `UPDATE activity SET body = $2 WHERE id = $1`, e.activity.UUID, callTranscript)
			e.read(t, cannedBrain{reply: reply(buyer.Id.String())})
			if got := e.WsCount(t, `SELECT count(*) FROM activity WHERE source_system = 'email_request'`); got != 0 {
				t.Fatalf("%d request reminders for %s, want none", got, name)
			}
		})
	}
}
