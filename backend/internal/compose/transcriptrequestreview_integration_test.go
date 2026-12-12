// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// Who asked and for which deal decides who holds a request read out of a call.
// A line a colleague spoke is no request of the buyer. The reminder is filed on
// the one buyer and the one deal the ask belongs to. A call on several deals
// the ask does not resolve to files nothing.

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

var requestMeeting = time.Date(2026, 9, 14, 8, 40, 0, 0, time.UTC)

func (e *transcriptEnv) contact(t *testing.T, name string) ids.UUID {
	t.Helper()
	made, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{FullName: name})
	if err != nil {
		t.Fatal(err)
	}
	e.linkTranscriptContact(t, ids.UUID(made.Id))
	return ids.UUID(made.Id)
}

func (e *transcriptEnv) callFiled(t *testing.T, body string, deals ...ids.UUID) {
	t.Helper()
	for _, deal := range deals {
		integration.LinkActivity(t, integration.OwnerConn(t), e.activity.UUID, "deal", deal)
	}
	e.WsExec(t, `UPDATE activity SET body = $2, occurred_at = $3 WHERE id = $1`, e.activity.UUID, body, requestMeeting)
}

func (e *transcriptEnv) reminders(t *testing.T) int {
	t.Helper()
	return e.WsCount(t, `SELECT count(*) FROM activity WHERE source_system = 'email_request' AND source_activity_id = $1`, e.activity.UUID)
}

func TestACallLineASellerSpokeIsNoRequestOfTheBuyer(t *testing.T) {
	t.Parallel()
	e := setupTranscript(t)
	pipeline, open, _ := integration.DealFixture(t, e.Env)
	deal := e.SeedDeal(t, "Colleague line", pipeline, open, &e.Rep1)
	buyer := e.contact(t, "Mira Vale")
	e.callFiled(t, "Mira Vale: Thanks for the walkthrough.\nPriya: Please call me before 11:00, we want to sign this week.", deal)
	e.readAt(t, cannedBrain{reply: requestReply(t, "contact:"+buyer.String(), "request")}, func() time.Time { return requestMeeting.Add(time.Hour) })
	if got := e.reminders(t); got != 0 {
		t.Fatalf("%d reminders for a line a colleague spoke under a buyer's name, want none", got)
	}
	if got := e.wsString(t, `SELECT coalesce(owed_verdict, '-') FROM activity WHERE id = $1`, e.activity.UUID); got != "-" {
		t.Errorf("the call carries the verdict %q, want none", got)
	}
}

func TestARequestIsFiledOnTheOneBuyerWhoAsked(t *testing.T) {
	t.Parallel()
	e := setupTranscript(t)
	pipeline, open, _ := integration.DealFixture(t, e.Env)
	deal := e.SeedDeal(t, "Three buyers", pipeline, open, &e.Rep1)
	mira := e.contact(t, "Mira Vale")
	e.contact(t, "Joren Castell")
	e.contact(t, "Tamsin Reed")
	e.callFiled(t, callTranscript, deal)
	e.readAt(t, cannedBrain{reply: requestReply(t, "contact:"+mira.String(), "request")}, func() time.Time { return requestMeeting.Add(time.Hour) })
	if got := e.reminders(t); got != 1 {
		t.Fatalf("%d reminders, want 1", got)
	}
	linked := e.wsString(t, `SELECT coalesce(string_agg(l.contact_id::text, ','), '') FROM activity_link l
		JOIN activity r ON r.id = l.activity_id
		WHERE r.source_system = 'email_request' AND r.source_activity_id = $1 AND l.contact_id IS NOT NULL`, e.activity.UUID)
	if linked != mira.String() {
		t.Errorf("the reminder is filed on the contacts %q, want only the one who asked, %s", linked, mira)
	}
}

func TestACallOnTwoDealsIsFiledOnTheDealTheBuyerStandsOnOrOnNone(t *testing.T) {
	t.Parallel()
	e := setupTranscript(t)
	pipeline, open, _ := integration.DealFixture(t, e.Env)
	dealA := e.SeedDeal(t, "Deal A", pipeline, open, &e.Rep1)
	dealB := e.SeedDeal(t, "Deal B", pipeline, open, &e.Rep2)
	buyer := e.contact(t, "Mira Vale")
	e.callFiled(t, callTranscript, dealA, dealB)
	read := func() {
		e.readAt(t, cannedBrain{reply: requestReply(t, "contact:"+buyer.String(), "request")}, func() time.Time { return requestMeeting.Add(time.Hour) })
	}
	read()
	if got := e.reminders(t); got != 0 {
		t.Fatalf("%d reminders for a call on two deals the ask does not resolve to, want none", got)
	}
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'champion', 'manual', 'human:fixture')`, buyer, dealB)
	read()
	if got := e.wsString(t, `SELECT coalesce(string_agg(assignee_id::text, ','), '') FROM activity WHERE source_system = 'email_request' AND source_activity_id = $1`, e.activity.UUID); got != e.Rep2.String() {
		t.Errorf("the reminder is held by %q, want the owner of deal B, %s", got, e.Rep2)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM activity_link l JOIN activity r ON r.id = l.activity_id
		WHERE r.source_system = 'email_request' AND r.source_activity_id = $1 AND l.deal_id = $2`, e.activity.UUID, dealA); got != 0 {
		t.Errorf("the reminder is also filed on deal A")
	}
}
