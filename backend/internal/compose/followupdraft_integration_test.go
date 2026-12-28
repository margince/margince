// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/automation"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Distinct subjects give each thread its own contact and unique address.
func (e *reconcileEnv) seedAnswerableThread(t *testing.T, dealID ids.UUID, subject string) ids.UUID {
	t.Helper()
	to := strings.ToLower(strings.ReplaceAll(subject, " ", ".")) + "@example.test"
	contact := e.SeedContact(t, "Anna Weber ("+subject+")", nil)
	anchor := e.seedInteraction(t, dealID, "email", subject, 1)
	e.WsExec(t, `UPDATE activity SET direction = 'inbound' WHERE id = $1`, anchor)
	e.attachReachableCounterpartyAs(t, anchor, contact, to)
	return anchor
}

func (e *reconcileEnv) attachReachableCounterparty(t *testing.T, activityID ids.UUID, address string) {
	t.Helper()
	e.attachReachableCounterpartyAs(t, activityID, e.SeedContact(t, "Counterparty "+address, nil), address)
}

func (e *reconcileEnv) attachReachableCounterpartyAs(
	t *testing.T, activityID, contact ids.UUID, address string,
) {
	t.Helper()
	// Replies use the business correspondence purpose.
	e.WsExec(t, `
		INSERT INTO consent_purpose (key, label, requires_double_opt_in, class)
		VALUES ('business_correspondence', 'Business correspondence', false, 'business_correspondence')
		ON CONFLICT (key) DO NOTHING`)
	e.WsExec(t, `
		INSERT INTO contact_email (contact_id, email, is_primary, source, captured_by)
		VALUES ($1, $2, true, 'test', 'human:seed')`, contact, address)
	e.WsExec(t, `
		INSERT INTO activity_participant (id, activity_id, role, contact_id, address)
		VALUES ($1, $2, 'from', $3, $4)`, ids.NewV7(), activityID, contact, address)
	e.WsExec(t, `
		INSERT INTO activity_link (id, activity_id, entity_type, contact_id)
		VALUES ($1, $2, 'contact', $3)`, ids.NewV7(), activityID, contact)
}

// heldDraftFor reads the drafted reply the pass staged on this deal.
func (e *reconcileEnv) heldDraftFor(t *testing.T, dealID ids.UUID) (ids.ApprovalID, automation.HeldDraftProposal) {
	t.Helper()
	var id ids.ApprovalID
	var raw []byte
	if err := e.owner.QueryRow(context.Background(),
		`SELECT id, proposed_change FROM approval
		 WHERE kind = 'held_draft' AND target_entity_id = $1 AND status = 'pending'`,
		dealID).Scan(&id, &raw); err != nil {
		t.Fatalf("no drafted reply staged on the deal: %v", err)
	}
	var proposal automation.HeldDraftProposal
	if err := json.Unmarshal(raw, &proposal); err != nil {
		t.Fatalf("the staged draft does not decode: %v", err)
	}
	return id, proposal
}

// An email thread earns the reply itself, not a task telling a rep to write one.
func TestAnEmailThreadWithNoNextStepStagesADraftedReply(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Answerable", e.pipeline, e.open, &e.Rep1)
	anchor := e.seedAnswerableThread(t, deal, "Kickoff")
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}

	_, draft := e.heldDraftFor(t, deal)
	if draft.AnchorActivityID != anchor {
		t.Errorf("the draft answers activity %s, want the thread %s", draft.AnchorActivityID, anchor)
	}
	if draft.To == "" {
		t.Error("the draft has no recipient — a draft that hides who it is to cannot be approved meaningfully")
	}
	if draft.Body == "" || draft.Subject == "" {
		t.Errorf("the draft is empty (subject %q, body %q), want words the rep can read and send",
			draft.Subject, draft.Body)
	}
	if draft.ConsentPurpose != followUpDraftPurpose {
		t.Errorf("consent purpose = %q, want %q — a send with no lawful basis is refused at the gate",
			draft.ConsentPurpose, followUpDraftPurpose)
	}
	// And no task beside it: one conversation, one question.
	if got := e.followUps(t, deal); got != 0 {
		t.Errorf("the pass filed %d follow-up tasks beside the draft, want 0 — "+
			"a rep asked twice about one conversation answers neither", got)
	}
	var sentence, fields string
	if err := e.owner.QueryRow(context.Background(), `
		SELECT summary_parts->>'sentence', summary_parts->'fields' FROM approval
		 WHERE kind = 'held_draft' AND target_entity_id = $1`, deal).Scan(&sentence, &fields); err != nil {
		t.Fatal(err)
	}
	if sentence != "Reply to Anna Weber (Kickoff) ready to send" || !strings.Contains(fields, `"intent"`) || !strings.Contains(fields, "Kickoff") {
		t.Errorf("the card reads %q with %s, want the recipient first and the thread below", sentence, fields)
	}
}

// The drafted body is a message, not a machine note.
//
// The internal deal label is not part of the customer message.
func TestTheDraftedBodyCarriesNoInternalLabels(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	const dealName = "Weber GmbH — Rahmenvertrag"
	deal := e.SeedDeal(t, dealName, e.pipeline, e.open, &e.Rep1)
	e.seedAnswerableThread(t, deal, "Rueckfragen zum Angebot")
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	_, draft := e.heldDraftFor(t, deal)

	if strings.Contains(draft.Body, dealName) {
		t.Errorf("the drafted body names the deal %q — that is our word for the "+
			"account, not the recipient's, and this text is sent to them:\n%s",
			dealName, draft.Body)
	}
	// "I wanted to follow up on <thread subject>" is the drafting floor's own
	// prose and belongs here — it names the THREAD, in the counterparty's
	// words. What must not appear is the label this caller could have passed,
	// which names the deal and reads as a note to ourselves.
	if strings.Contains(draft.Body, "Follow up on "+dealName) ||
		strings.Contains(draft.Body, "Follow up: ") {
		t.Errorf("the drafted body carries the internal follow-up label, which reads "+
			"as a machine note dropped into a message to a customer:\n%s", draft.Body)
	}
}

// The card's line describes a reply waiting, not a task to write one.
func TestTheDraftedReplySummaryDescribesAReply(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Weber GmbH", e.pipeline, e.open, &e.Rep1)
	e.seedAnswerableThread(t, deal, "Rueckfragen zum Angebot")
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	var summary string
	if err := e.owner.QueryRow(context.Background(),
		`SELECT summary FROM approval WHERE kind = 'held_draft' AND target_entity_id = $1`,
		deal).Scan(&summary); err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(summary, "Draft a follow-up") {
		t.Errorf("the drafted reply reuses the TASK proposal's line (%q), which tells "+
			"the rep to write something that is already written", summary)
	}
	if !strings.HasPrefix(summary, "Reply to ") || !strings.Contains(summary, "ready to send") {
		t.Errorf("the summary %q does not say a reply is ready to send, which is the one "+
			"thing that distinguishes this card from the task proposal", summary)
	}
}

func TestOurOwnOutboundEmailIsNotAThreadToAnswer(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "We wrote last", e.pipeline, e.open, &e.Rep1)
	sent := e.seedInteraction(t, deal, "email", "Unser Angebot", 1)
	e.WsExec(t, `UPDATE activity SET direction = 'outbound' WHERE id = $1`, sent)
	e.attachReachableCounterparty(t, sent, "kunde@example.test")

	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval
		WHERE kind = 'held_draft' AND target_entity_id = $1`, deal); n != 0 {
		t.Errorf("the pass drafted %d replies to a message WE sent, want 0 — "+
			"approving one sends mail that becomes tomorrow's evidence, and the "+
			"deal proposes a reply every night from then on", n)
	}
	// The deal still has no next step, so the rep is still told.
	if got := e.followUps(t, deal); got != 1 {
		t.Errorf("follow-up tasks = %d, want 1", got)
	}
}

func TestOurReplyClosesTheQuestionOnThatThread(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Delivery question", e.pipeline, e.open, &e.Rep1)
	question := e.seedAnswerableThread(t, deal, "Delivery")
	sent := e.seedInteraction(t, deal, "email", "Delivery dates", 1)
	e.WsExec(t, `UPDATE activity SET thread_key='delivery',occurred_at=now()-interval '5 hours' WHERE id=$1`, question)
	e.WsExec(t, `UPDATE activity SET direction='outbound',thread_key='delivery',
		channel_provider=(SELECT channel_provider FROM activity WHERE id=$1) WHERE id=$2`, question, sent)
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	if got := e.followUps(t, deal); got != 0 {
		t.Fatalf("got %d reminders after answering the question", got)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM approval WHERE kind='held_draft' AND target_entity_id=$1`, deal); got != 0 {
		t.Fatalf("got %d drafts for the answered question", got)
	}
	e.WsExec(t, `UPDATE activity SET audience='participants' WHERE id=$1`, sent)
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM approval WHERE kind='held_draft' AND target_entity_id=$1`, deal); got != 1 {
		t.Fatalf("a private message changed the shared question: %d drafts", got)
	}
}

func TestOurReplyDoesNotRestartAnOvernightFollowUp(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Replied to buyer", e.pipeline, e.open, &e.Rep1)
	original := e.seedInteraction(t, deal, "email", "Proposal", 20)
	sent := e.seedInteraction(t, deal, "email", "Updated proposal", 1)
	e.WsExec(t, `UPDATE activity SET direction='outbound',thread_key='quote' WHERE id IN ($1,$2)`, original, sent)
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	if got := e.followUps(t, deal); got != 0 {
		t.Fatalf("another task after replying: %d", got)
	}
	e.WsExec(t, `UPDATE activity SET thread_key='separate' WHERE id=$1`, sent)
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	if got := e.followUps(t, deal); got != 1 {
		t.Fatalf("first offer on another thread got %d tasks", got)
	}
}

func TestASecondEmailDoesNotStackASecondPendingReply(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Wrote twice", e.pipeline, e.open, &e.Rep1)
	e.seedAnswerableThread(t, deal, "Erste Frage")
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	// A second thread, while the first draft is still pending and undecided.
	e.seedAnswerableThread(t, deal, "Zweite Frage")
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval
		WHERE kind = 'held_draft' AND target_entity_id = $1 AND status = 'pending'`, deal); n != 1 {
		t.Errorf("pending drafted replies on one deal = %d, want 1 — two independently "+
			"approvable replies means approving both sends two mails", n)
	}
}

// A call has no thread to answer, so it keeps the task proposal.
func TestACallWithNoNextStepStillStagesTheTaskProposal(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Unanswerable", e.pipeline, e.open, &e.Rep1)
	// A reachable address isolates the rule for calls.
	call := e.seedInteraction(t, deal, "call", "Discovery call", 1)
	e.attachReachableCounterparty(t, call, "caller@example.test")
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	if got := e.followUps(t, deal); got != 1 {
		t.Errorf("follow-up tasks on a call-evidenced deal = %d, want 1", got)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval
		WHERE kind = 'held_draft' AND target_entity_id = $1`, deal); n != 0 {
		t.Errorf("the pass drafted %d replies to a call, want 0 — there is no thread to answer", n)
	}
}

func TestAThreadWithNoReplyAddressFallsBackToTheTaskProposal(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "No address", e.pipeline, e.open, &e.Rep1)
	// An inbound email with no participant and no contact behind it.
	anchor := e.seedInteraction(t, deal, "email", "From a stranger", 1)
	e.WsExec(t, `UPDATE activity SET direction = 'inbound' WHERE id = $1`, anchor)
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	if got := e.followUps(t, deal); got != 1 {
		t.Errorf("follow-up tasks = %d, want 1 — an unanswerable thread must still "+
			"tell the rep the deal has no next step", got)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval
		WHERE kind = 'held_draft' AND target_entity_id = $1`, deal); n != 0 {
		t.Errorf("the pass staged %d drafts with no address to send to, want 0", n)
	}
}

// A thread that already has its task gets no drafted reply once an address
// shows up: the rep has the follow-up, done or not.
func TestAThreadThatGotItsTaskIsNotDraftedLater(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Address found later", e.pipeline, e.open, &e.Rep1)
	anchor := e.seedInteraction(t, deal, "email", "From a stranger", 1)
	e.WsExec(t, `UPDATE activity SET direction = 'inbound' WHERE id = $1`, anchor)
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	e.WsExec(t, `UPDATE activity SET is_done = true, done_at = now() WHERE source_system = 'overnight-reconcile'`)
	e.attachReachableCounterparty(t, anchor, "found.later@example.test")

	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval
		WHERE kind = 'held_draft' AND target_entity_id = $1`, deal); n != 0 {
		t.Errorf("the pass drafted %d replies for a thread whose task the rep finished, want 0", n)
	}
}

// A rejected draft is not redrafted the next night.
func TestARejectedDraftedReplyIsNotOfferedAgain(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Declined draft", e.pipeline, e.open, &e.Rep1)
	e.seedAnswerableThread(t, deal, "Kickoff")
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	approvalID, _ := e.heldDraftFor(t, deal)
	human := e.As(e.Rep1, []ids.UUID{e.Team1}, reconcilePerms)
	if _, err := e.svc.Decide(human, approvalID, false, nil); err != nil {
		t.Fatalf("reject: %v", err)
	}

	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval
		WHERE kind = 'held_draft' AND target_entity_id = $1 AND status = 'pending'`, deal); n != 0 {
		t.Errorf("a declined draft came back as %d pending offers, want 0", n)
	}
}

// The identity is the THREAD, so a later conversation is drafted again.
func TestANewThreadIsDraftedAfterAnEarlierDraftWasDeclined(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Wrote again", e.pipeline, e.open, &e.Rep1)
	declined := e.seedAnswerableThread(t, deal, "Kickoff")
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	approvalID, _ := e.heldDraftFor(t, deal)
	human := e.As(e.Rep1, []ids.UUID{e.Team1}, reconcilePerms)
	if _, err := e.svc.Decide(human, approvalID, false, nil); err != nil {
		t.Fatalf("reject: %v", err)
	}

	fresh := e.seedAnswerableThread(t, deal, "They wrote again")
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	_, draft := e.heldDraftFor(t, deal)
	if draft.AnchorActivityID != fresh {
		t.Errorf("the new draft answers %s, want the fresh thread %s", draft.AnchorActivityID, fresh)
	}
	if draft.AnchorActivityID == declined {
		t.Error("the new draft answers the thread whose reply was already declined")
	}
}

// A nightly draft has no parked workflow to resume on approval.
func TestADraftedFollowUpReleasesWithNoWorkflowRunBehindIt(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Send it", e.pipeline, e.open, &e.Rep1)
	e.seedAnswerableThread(t, deal, "Kickoff")
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	approvalID, _ := e.heldDraftFor(t, deal)

	// The release path as production binds it: registered LATE, over a
	// configured send path. A bare one would refuse for reasons that have
	// nothing to do with the question here.
	releaser := releaseService(t, e.Env)
	if _, err := releaser.Decide(decider(e.Env), approvalID, true, nil); err != nil {
		t.Fatalf("releasing a drafted follow-up → %v, want the send to succeed", err)
	}

	if n := e.WsCount(t, `SELECT count(*) FROM activity
		WHERE direction = 'outbound' AND kind = 'email'`); n != 1 {
		t.Errorf("outbound emails = %d, want exactly 1", n)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM comms_outbound`); n != 1 {
		t.Errorf("delivery rows = %d, want exactly 1 — the activity and its delivery are one fact", n)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval
		WHERE id = $1 AND consumed_at IS NOT NULL`, approvalID); n != 1 {
		t.Error("the approval was not consumed — a send whose authority is still redeemable can be sent twice")
	}
}

// A drafted reply is a held_draft, and the pass may not invent a second kind
// for the same question.
func TestTheDraftedFollowUpUsesTheExistingHeldDraftKind(t *testing.T) {
	t.Parallel()
	if automation.HeldDraftKind == deals.FollowUpReconcileKind {
		t.Fatal("the two proposal kinds collapsed into one, so this test proves nothing")
	}
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "One kind", e.pipeline, e.open, &e.Rep1)
	e.seedAnswerableThread(t, deal, "Kickoff")
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	var kinds []string
	rows, err := e.owner.Query(context.Background(),
		`SELECT DISTINCT kind FROM approval WHERE target_entity_id = $1`, deal)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		if err := rows.Scan(&kind); err != nil {
			t.Fatal(err)
		}
		kinds = append(kinds, kind)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(kinds) != 1 || kinds[0] != automation.HeldDraftKind {
		t.Errorf("the pass staged kinds %v, want exactly [%s] — a second drafted-email "+
			"kind is a second send path and a second consent call",
			kinds, automation.HeldDraftKind)
	}
}

// A system sweep must not expose an address to an owner who cannot read contacts.
func TestADraftIsNotComposedForAnOwnerWhoMayNotReadContacts(t *testing.T) {
	t.Parallel()
	e := setupReconcileWithOwnerPolicy(t, `{"objects":{"activity":{"create":true,"read":true,"update":true},
		  "deal":{"read":true,"update":true},"company":{"read":true},
		  "pipeline":{"read":true}},"row_scope":"all"}`)
	deal := e.SeedDeal(t, "No contact read", e.pipeline, e.open, &e.Rep1)
	e.seedAnswerableThread(t, deal, "Kickoff")

	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}

	if n := e.WsCount(t, `SELECT count(*) FROM approval
		WHERE kind = 'held_draft' AND target_entity_id = $1`, deal); n != 0 {
		t.Errorf("staged %d drafts for an owner without contact:read, want 0 — "+
			"the address on that card is one they may not look up", n)
	}
	if got := e.followUps(t, deal); got != 1 {
		t.Errorf("follow-up tasks = %d, want 1 — the rep is still told the deal "+
			"has no next step, they simply get no draft", got)
	}
}

func TestAnUnownedDealGetsNoFollowUp(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Orphaned", e.pipeline, e.open, &e.Rep1)
	e.seedAnswerableThread(t, deal, "Kickoff")
	e.WsExec(t, `UPDATE deal SET owner_id = NULL WHERE id = $1`, deal)

	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}

	if n := e.WsCount(t, `SELECT count(*) FROM approval
		WHERE kind = 'held_draft' AND target_entity_id = $1`, deal); n != 0 {
		t.Errorf("staged %d drafts on an unowned deal, want 0 — there is no "+
			"authority under which a reply may be composed", n)
	}
	if got := e.followUps(t, deal); got != 0 {
		t.Errorf("follow-up tasks = %d on a deal nobody owns, want 0", got)
	}
}

func TestTheNightlyDraftAnswersTheLatestEligibleDealMessage(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	now := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	e.reconciler.SetClock(func() time.Time { return now })
	deal := e.SeedDeal(t, "Latest message", e.pipeline, e.open, &e.Rep1)
	address := "buyer@latest.test"
	contact, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{FullName: "Anna Buyer", Source: "manual", Emails: []contacts.ContactEmailInput{{Email: address, EmailType: "work", IsPrimary: true}}})
	if err != nil {
		t.Fatal(err)
	}
	direction, thread := "inbound", "latest-deal-thread@customer.test"
	var latest ids.UUID
	for index, subject := range []string{"Brochure request", "Invoice question"} {
		at := now.Add(time.Duration(index-2) * time.Hour)
		body := "Please confirm the details of " + subject + "."
		activity, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
			Kind: "email", Direction: &direction, ThreadKey: thread, Subject: &subject, Body: &body, OccurredAt: &at, Source: "manual", CounterpartyEmail: address, EmailFrom: address, EmailTo: []string{"rep1@authz.test"},
			Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}, {EntityType: "contact", EntityID: ids.UUID(contact.Id)}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Activities.SetAudience(e.Admin(), ids.From[ids.ActivityKind](ids.UUID(activity.Id)), activities.SetAudienceInput{Audience: "workspace"}); err != nil {
			t.Fatal(err)
		}
		latest = ids.UUID(activity.Id)
	}
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	_, draft := e.heldDraftFor(t, deal)
	if draft.AnchorActivityID != latest {
		t.Fatalf("nightly draft anchor = %s, want latest %s", draft.AnchorActivityID, latest)
	}
}

func TestReplyLeavesAnotherThreadsQuestionOnTheSameDeal(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Two questions", e.pipeline, e.open, &e.Rep1)
	question := e.seedAnswerableThread(t, deal, "Delivery")
	e.WsExec(t, `UPDATE activity SET thread_key='delivery',occurred_at=now()-interval '30 hours' WHERE id=$1`, question)
	offer := e.seedInteraction(t, deal, "email", "Offer", 72)
	reply := e.seedInteraction(t, deal, "email", "Offer follow-up", 1)
	e.WsExec(t, `UPDATE activity SET direction='outbound',thread_key='offer' WHERE id IN ($1,$2)`, offer, reply)
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM approval WHERE kind='held_draft' AND target_entity_id=$1 AND status='pending'`, deal); got != 1 {
		t.Fatalf("got %d drafts for the unanswered delivery question", got)
	}
}
