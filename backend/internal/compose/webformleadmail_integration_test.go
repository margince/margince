// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/webformlead"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// webLeadPost lands one post's notice for the admin through the real producer
// and answers the lead and the notice it wrote.
func (e *noticeMailEnv) webLeadPost(t *testing.T) (ids.UUID, ids.UUID) {
	t.Helper()
	// The send reads the lead as the owner's stored authority, so the seat holds a role.
	e.e.WsExec(t, `INSERT INTO role (key, name, permissions) VALUES ('weblead-owner', 'Website lead owner', $1::jsonb)`,
		`{"objects":{"lead":{"read":true}},"row_scope":"all"}`)
	e.e.WsExec(t, `INSERT INTO role_assignment (role_id, user_id) SELECT id, $1 FROM role WHERE key = 'weblead-owner'`, e.e.AdminUser)
	lead, _, err := e.e.Contacts.CreateLead(e.e.Admin(), contacts.CreateLeadInput{
		Email: new("ada@visitor.example"), FullName: new("Ada Visitor"), CompanyName: new("Analytical Ltd"), Source: "manual",
	})
	if err != nil {
		t.Fatal(err)
	}
	post := webformlead.Post{
		Owner: ids.From[ids.UserKind](e.e.AdminUser), RecordType: "lead", RecordID: ids.UUID(lead.Id),
		FormName: "Contact page", SourceKey: ids.NewV7().String() + ":post",
	}
	if err := tellWebFormLeadOwner(principal.SystemActing(e.e.Admin(), "system:public_web_form"), e.db, post); err != nil {
		t.Fatalf("telling the post's owner: %v", err)
	}
	var notice ids.UUID
	if err := integration.OwnerConn(t).QueryRow(context.Background(),
		`SELECT id FROM notice WHERE kind = $1 AND recipient_user_id = $2`, notices.KindWebFormLead, e.e.AdminUser).Scan(&notice); err != nil {
		t.Fatalf("reading the post's notice: %v", err)
	}
	return ids.UUID(lead.Id), notice
}

func (e *noticeMailEnv) stagedMails(t *testing.T, notice ids.UUID) int {
	t.Helper()
	var staged int
	if err := integration.OwnerConn(t).QueryRow(context.Background(),
		`SELECT count(*) FROM river_job WHERE kind = 'notification_email' AND args->>'notice_id' = $1`, notice.String()).Scan(&staged); err != nil {
		t.Fatalf("reading the staged mail: %v", err)
	}
	return staged
}

func TestAWebsiteLeadIsMailedToAnOwnerWhoChoseEmailWithTheSenderAndALinkToTheRecord(t *testing.T) {
	e := setupNoticeMail(t)
	if _, err := notices.NewStore(e.db).SaveNotificationPreference(e.e.Admin(), notices.ClassWebFormLead, notices.DeliveryEmail); err != nil {
		t.Fatalf("choosing mail for website leads: %v", err)
	}
	lead, notice := e.webLeadPost(t)
	if got := e.stagedMails(t, notice); got != 1 {
		t.Fatalf("%d mail job(s) staged for an owner who chose email, want 1", got)
	}

	e.work(t, notice)

	if got := e.relay.count(); got != 1 {
		t.Fatalf("the relay was handed %d message(s), want 1", got)
	}
	if want := e.seatAddress(t); e.relay.sends[0] != want {
		t.Fatalf("mailed %q, want the owner %q", e.relay.sends[0], want)
	}
	if subject := e.relay.subjects[0]; subject != "New website lead: Ada Visitor" {
		t.Fatalf("subject = %q, want the sender named", subject)
	}
	body := e.relay.bodies[0]
	for _, want := range []string{"Contact page", "Analytical Ltd", "ada@visitor.example", noticeMailOrigin + "/#/leads/" + lead.String()} {
		if !strings.Contains(body, want) {
			t.Errorf("the message does not carry %q:\n%s", want, body)
		}
	}
}

func TestAWebsiteLeadStagesNoMailForAnOwnerWhoKeptItOnScreen(t *testing.T) {
	e := setupNoticeMail(t)
	_, notice := e.webLeadPost(t)
	if got := e.stagedMails(t, notice); got != 0 {
		t.Fatalf("%d mail job(s) staged for an owner who never chose email, want none", got)
	}
}
