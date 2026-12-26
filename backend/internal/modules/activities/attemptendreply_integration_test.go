// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

// A buyer's reply ends a planned call attempt only when it answers mail we
// sent. It must come from the address we sent to. The attempt must belong to
// the seller who sent it.

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type replyWorld struct {
	f *invitationFixture
}

func (w replyWorld) newContact(t *testing.T, address string) ids.UUID {
	t.Helper()
	contact := ids.NewV7()
	if _, err := w.f.env.owner.Exec(w.f.ctx, `INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Buyer', 'manual', 'human:test')`, contact); err != nil {
		t.Fatal(err)
	}
	if _, err := w.f.env.owner.Exec(w.f.ctx, `INSERT INTO contact_email (contact_id, email, is_primary, source, captured_by) VALUES ($1, $2, true, 'manual', 'human:test')`, contact, address); err != nil {
		t.Fatal(err)
	}
	return contact
}

// sentTo files a mail of ours from the seller to the address, in the thread.
func (w replyWorld) sentTo(t *testing.T, seller ids.UUID, address, thread string, contact ids.UUID) {
	t.Helper()
	var mail ids.UUID
	if err := w.f.env.owner.QueryRow(w.f.ctx, `INSERT INTO activity (kind, subject, occurred_at, source, captured_by, direction, counterparty_email, thread_key)
		VALUES ('email', 'Hello', $3::timestamptz - interval '3 hours', 'manual', 'human:test', 'outbound', $1, $2) RETURNING id`, address, thread, w.f.now).Scan(&mail); err != nil {
		t.Fatal(err)
	}
	if _, err := w.f.env.owner.Exec(w.f.ctx, `INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`, mail, contact); err != nil {
		t.Fatal(err)
	}
	if _, err := w.f.env.owner.Exec(w.f.ctx, `INSERT INTO comms_outbound (activity_id, user_id, provider, message_id, recipients, subject, body, consent_purpose)
		VALUES ($1, $2, 'gmail', $3, to_jsonb(ARRAY[$4::text]), 'Hello', 'Hello', 'transactional')`, mail, seller, thread, address); err != nil {
		t.Fatal(err)
	}
}

// attempt files an open task of the seller for the contact after a call nobody answered.
func (w replyWorld) attempt(t *testing.T, seller, contact ids.UUID) ids.UUID {
	t.Helper()
	var task ids.UUID
	if err := w.f.env.owner.QueryRow(w.f.ctx, `INSERT INTO activity (kind, subject, due_at, assignee_id, is_done, occurred_at, source, captured_by)
		VALUES ('task', 'Call again', $2::timestamptz + interval '2 hours', $1, false, $2, 'manual', 'human:test') RETURNING id`, seller, w.f.now).Scan(&task); err != nil {
		t.Fatal(err)
	}
	var call ids.UUID
	if err := w.f.env.owner.QueryRow(w.f.ctx, `INSERT INTO activity (kind, subject, occurred_at, source, captured_by, call_outcome, source_activity_id)
		VALUES ('call', 'Call: no answer', $2::timestamptz - interval '4 hours', 'manual', 'human:test', 'not_reached', $1) RETURNING id`, task, w.f.now).Scan(&call); err != nil {
		t.Fatal(err)
	}
	for _, id := range []ids.UUID{task, call} {
		if _, err := w.f.env.owner.Exec(w.f.ctx, `INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`, id, contact); err != nil {
			t.Fatal(err)
		}
	}
	return task
}

func (w replyWorld) inbound(t *testing.T, address, thread string, contact ids.UUID) ids.UUID {
	t.Helper()
	in := LogActivityInput{
		Kind: "email", Direction: new("inbound"), Subject: new("Re: Hello"), Body: new("Call me."), Source: "manual",
		OccurredAt: new(w.f.now.Add(-time.Hour)), Links: []ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	}
	if thread != "" {
		in.ThreadKey, in.CounterpartyEmail = thread, address
	}
	mail, _, err := w.f.store.LogActivity(w.f.ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(mail.Id)
}

func (w replyWorld) isReply(t *testing.T, mail ids.UUID) bool {
	t.Helper()
	var reply bool
	if err := w.f.store.tx(w.f.ctx, func(tx pgx.Tx) error {
		sources, err := HomeSourcesTx(w.f.ctx, tx, []ids.UUID{mail})
		reply = sources[mail].IsReply
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return reply
}

func TestOnlyAReplyThatAnswersOurMailEndsThePlannedAttempt(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	w := replyWorld{f: f}
	pat := w.newContact(t, "pat@buyer.example")
	lee := w.newContact(t, "lee@buyer.example")
	seller := f.env.rep
	w.sentTo(t, seller, "pat@buyer.example", "root-pat@myco.test", pat)
	patAttempt := w.attempt(t, seller, pat)
	leeAttempt := w.attempt(t, seller, lee)
	otherSeller := w.attempt(t, f.env.other, pat)

	threadless := w.inbound(t, "pat@buyer.example", "", pat)
	w.inbound(t, "pat@buyer.example", "root-unrelated@x.test", pat)
	for name, task := range map[string]ids.UUID{"pat's attempt": patAttempt, "lee's attempt": leeAttempt, "the other seller's attempt": otherSeller} {
		if f.taskIsDone(t, task) {
			t.Fatalf("a threadless or unrelated mail closed %s", name)
		}
	}
	answer := w.inbound(t, "pat@buyer.example", "root-pat@myco.test", pat)
	if !w.isReply(t, answer) || w.isReply(t, threadless) {
		t.Fatal("Home must call only the mail in the thread of our mail a reply")
	}
	if !f.taskIsDone(t, patAttempt) {
		t.Fatal("a reply in the thread of our mail left the attempt open")
	}
	if f.taskIsDone(t, leeAttempt) {
		t.Fatal("pat's reply closed the attempt for another contact")
	}
	if f.taskIsDone(t, otherSeller) {
		t.Fatal("pat's reply closed an attempt of a seller who sent nothing")
	}
}

func TestALeadsReplyEndsItsPlannedAttempt(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	w := replyWorld{f: f}
	lead := f.seedLead(t, "pat@prospect.example")
	seller := f.env.rep
	var mail, task, call ids.UUID
	if err := f.env.owner.QueryRow(f.ctx, `INSERT INTO activity (kind, subject, occurred_at, source, captured_by, direction, counterparty_email, thread_key)
		VALUES ('email', 'Hello', $1::timestamptz - interval '3 hours', 'manual', 'human:test', 'outbound', 'pat@prospect.example', 'root-lead@myco.test') RETURNING id`, f.now).Scan(&mail); err != nil {
		t.Fatal(err)
	}
	if err := f.env.owner.QueryRow(f.ctx, `INSERT INTO activity (kind, subject, due_at, assignee_id, is_done, occurred_at, source, captured_by)
		VALUES ('task', 'Call again', $2::timestamptz + interval '2 hours', $1, false, $2, 'manual', 'human:test') RETURNING id`, seller, f.now).Scan(&task); err != nil {
		t.Fatal(err)
	}
	if err := f.env.owner.QueryRow(f.ctx, `INSERT INTO activity (kind, subject, occurred_at, source, captured_by, call_outcome, source_activity_id)
		VALUES ('call', 'Call: no answer', $2::timestamptz - interval '4 hours', 'manual', 'human:test', 'not_reached', $1) RETURNING id`, task, f.now).Scan(&call); err != nil {
		t.Fatal(err)
	}
	for _, id := range []ids.UUID{mail, task, call} {
		if _, err := f.env.owner.Exec(f.ctx, `INSERT INTO activity_link (activity_id, entity_type, lead_id) VALUES ($1, 'lead', $2)`, id, lead); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.env.owner.Exec(f.ctx, `INSERT INTO comms_outbound (activity_id, user_id, provider, message_id, recipients, subject, body, consent_purpose)
		VALUES ($1, $2, 'gmail', 'root-lead@myco.test', to_jsonb(ARRAY['pat@prospect.example'::text]), 'Hello', 'Hello', 'transactional')`, mail, seller); err != nil {
		t.Fatal(err)
	}
	in := LogActivityInput{
		Kind: "email", Direction: new("inbound"), Subject: new("Re: Hello"), Body: new("Yes."), Source: "manual",
		OccurredAt: new(w.f.now.Add(-time.Hour)), ThreadKey: "root-lead@myco.test", CounterpartyEmail: "pat@prospect.example",
		Links: []ActivityLinkInput{{EntityType: "lead", EntityID: lead}},
	}
	if _, _, err := f.store.LogActivity(f.ctx, in); err != nil {
		t.Fatal(err)
	}
	if !f.taskIsDone(t, task) {
		t.Fatal("the lead's reply left the planned attempt open")
	}
}

func TestBuyerReplyLeavesTwoUnrelatedAttemptsOpen(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	w := replyWorld{f: f}
	const address = "buyer@buyer.example"
	const thread = "root@myco.test"
	buyer := w.newContact(t, address)
	w.sentTo(t, f.env.rep, address, thread, buyer)
	first, second := w.attempt(t, f.env.rep, buyer), w.attempt(t, f.env.rep, buyer)
	w.inbound(t, address, thread, buyer)
	if f.taskIsDone(t, first) || f.taskIsDone(t, second) {
		t.Fatal("one reply chose between two indistinguishable call attempts")
	}
}

func TestHomeRecognizesASentReplyBeforeTheBackgroundPass(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	w := replyWorld{f: f}
	const buyer = "buyer@shop.example"
	contact := w.newContact(t, buyer)
	const thread = "scope@shop.example"
	ask := w.inbound(t, buyer, thread, contact)
	other := w.inbound(t, buyer, "delivery@shop.example", contact)
	sent := f.now.Add(-time.Minute * 30)
	_, _, err := f.store.LogActivity(f.ctx, LogActivityInput{
		Kind: "email", Direction: new("outbound"), Subject: new("Re: Hello"), Body: new("Here is the scope."), Source: "manual",
		OccurredAt: &sent, ThreadKey: thread, CounterpartyEmail: buyer, Links: []ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.tx(f.ctx, func(tx pgx.Tx) error {
		messages := []ids.UUID{ask, other}
		before, err := HomeRepliesTx(f.ctx, tx, messages, sent.Add(-time.Second))
		if err != nil {
			return err
		}
		if len(before) > 0 {
			t.Errorf("future answer retired %v", before)
		}
		sources, err := HomeSourcesTx(f.ctx, tx, messages)
		if err != nil {
			return err
		}
		if err := HomeReviewMovesTx(f.ctx, tx, sources, f.now); err != nil {
			return err
		}
		if !sources[ask].ReplySettled || sources[other].ReplySettled {
			t.Errorf("answered=%v, other=%v", sources[ask].ReplySettled, sources[other].ReplySettled)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
