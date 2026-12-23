// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/webforms"
	kevents "github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Each time a colleague is given the lead they get one mail, and no mail for a
// change that is only delivered again.
func TestEachAssignmentOfALeadIsMailedOnce(t *testing.T) {
	t.Parallel()
	e := setupNoticeMail(t)
	const key = "website-lead-worker"
	e.e.WsExec(t, `INSERT INTO role(key,name,permissions) VALUES($1,'Lead worker','{"objects":{"lead":{"read":true,"update":true},"activity":{"read":true}},"row_scope":"all"}')`, key)
	for _, user := range []ids.UUID{e.e.AdminUser, e.e.Rep1} {
		e.e.WsExec(t, `INSERT INTO role_assignment(role_id,user_id) SELECT id,$1 FROM role WHERE key=$2 ON CONFLICT DO NOTHING`, user, key)
	}
	ctx := e.proposerCtx(ids.Nil)
	form, _, err := webforms.NewStore(e.db, slog.Default()).CreateForm(ctx, webforms.CreateInput{Name: "New request", Sender: webforms.SenderBrowser, AllowedOrigins: []string{"https://visitor.example"}, OwnerID: &e.e.AdminUser, NotifyOwner: true})
	if err != nil {
		t.Fatal(err)
	}
	landing := webforms.Landing{FormID: form.ID, FormName: form.Name, OwnerID: &e.e.AdminUser, SourceKey: form.ID.String() + ":assignment-mail-post", Enquiry: webforms.Enquiry{Email: "visitor@assigned.example", FullName: "Mail Visitor"}}
	if err := newWebFormLander(e.db, e.e.Pool, slog.Default()).Land(ctx, landing); err != nil {
		t.Fatal(err)
	}
	owner := integration.OwnerConn(t)
	var lead ids.UUID
	if err := owner.QueryRow(t.Context(), `SELECT target_id FROM notice WHERE kind='website_lead'`).Scan(&lead); err != nil {
		t.Fatal(err)
	}
	giver, _ := principal.Actor(e.e.Admin())
	giver.ID, giver.UserID = principal.HumanIDPrefix+e.e.AdminUser.String(), e.e.AdminUser
	giving := principal.WithCorrelationID(principal.WithActor(t.Context(), giver), ids.NewV7())
	give := func(to ids.UUID) kevents.Envelope {
		t.Helper()
		if _, err := e.e.Contacts.UpdateLead(giving, ids.From[ids.LeadKind](lead), contacts.UpdateLeadInput{OwnerID: new(ids.From[ids.UserKind](to))}); err != nil {
			t.Fatal(err)
		}
		var raw json.RawMessage
		if err := owner.QueryRow(t.Context(), `SELECT envelope FROM event_outbox WHERE envelope->>'type'='lead.updated' ORDER BY id DESC LIMIT 1`).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var event kevents.Envelope
		if err := json.Unmarshal(raw, &event); err != nil {
			t.Fatal(err)
		}
		return event
	}
	deliver := func(events ...kevents.Envelope) {
		t.Helper()
		for _, event := range events {
			if err := NewWorkflowEngine(e.db).HandleEvent(t.Context(), event); err != nil {
				t.Fatal(err)
			}
			var notice ids.UUID
			if err := owner.QueryRow(t.Context(), `SELECT id FROM notice WHERE kind='website_lead' AND recipient_user_id=$1`, e.e.Rep1).Scan(&notice); err != nil {
				t.Fatal(err)
			}
			e.work(t, notice)
			e.work(t, notice)
		}
	}
	wantMails := func(when string, want int) {
		t.Helper()
		if got := e.relay.count(); got != want {
			t.Fatalf("%s: %d mails, want %d", when, got, want)
		}
	}

	first := give(e.e.Rep1)
	deliver(first, first)
	wantMails("the first assignment, delivered twice", 1)
	back := give(e.e.AdminUser)
	deliver(back)
	wantMails("taken back", 1)
	second := give(e.e.Rep1)
	deliver(second)
	wantMails("the second assignment", 2)
	deliver(first, back, second)
	wantMails("every event delivered again", 2)
	if body := e.relay.bodies[1]; !strings.Contains(body, "visitor@assigned.example") {
		t.Fatalf("the second mail leaves out the visitor: %s", body)
	}
}
