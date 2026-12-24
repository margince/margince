// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A promise task asks on the Worklist the question the contact page asks.
// Our later mail on its thread to the recipient may have kept it. Both read
// one follow-up rule and one Not yet, so the reader answers once.

import (
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/contactmoments"
	"github.com/margince/margince/backend/internal/compose/momentaction"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// worklistQuestion reads the reader's Worklist as of then and answers the
// task row's question, nil when the row asks none. A row that asks is never
// overdue, and a row that does not ask is, since every case is past its date.
func worklistQuestion(t *testing.T, e *integration.Env, task ids.UUID, at time.Time) *commonapi.WorklistMayBeDone {
	t.Helper()
	row, ok := worklistTaskRow(t, e, task, at)
	if !ok {
		t.Fatalf("the promise task is not on the Worklist")
	}
	if late := row.Overdue != nil && *row.Overdue; late == (row.MayBeDone != nil) {
		t.Fatalf("overdue=%v while may_be_done=%+v", late, row.MayBeDone)
	}
	return row.MayBeDone
}

func worklistTaskRow(t *testing.T, e *integration.Env, task ids.UUID, at time.Time) (briefapi.WorklistItem, bool) {
	t.Helper()
	service := newAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return at })
	day, err := service.Worklist(e.Admin(), "mine", "", ids.UUID{}, 100, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range day.Queue {
		if row.Source == "task" && row.Id == task.String() {
			return row, true
		}
	}
	return briefapi.WorklistItem{}, false
}

// The automatic completion goes first: a task it closed is asked about nowhere.
func TestATaskTheAnsweredRuleClosedIsNotAsked(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	p := e.SeedPromiseThread(t)
	task := e.SeedPromiseTask(t, p)
	// Capture wrote the task when the promise arrived, before the reply.
	e.WsExec(t, `UPDATE activity SET created_at=$1 WHERE id=$2`, p.SentAt, task)
	reply := e.LogThreadMail(e.Admin(), t, p.Contact, "thread-listing", p.Address, "outbound", p.SentAt.AddDate(0, 0, 6))
	at := p.SentAt.AddDate(0, 0, 7)
	if q := worklistQuestion(t, e, task, at); q == nil {
		t.Fatal("the open task did not ask")
	}
	err := e.DB().Tx(principal.SystemActing(e.Admin(), "system:test"), func(tx pgx.Tx) error {
		_, err := e.Activities.CompleteContactTasksAnsweredByTx(principal.SystemActing(e.Admin(), "system:test"), tx, ids.From[ids.ActivityKind](reply))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if done := contactmoments.ReadTask(t, e, task).IsDone; done == nil || !*done {
		t.Fatal("the rule left the task open")
	}
	if row, ok := worklistTaskRow(t, e, task, at); ok {
		t.Fatalf("a closed task is still on the Worklist: %+v", row.MayBeDone)
	}
	if moment := contactmoments.MomentOf(e.Admin(), t, contactmoments.PageAsOf(e, at), p.Contact); moment.MayBeDone != nil {
		t.Fatalf("the contact page asked about a closed task: %+v", moment)
	}
}

func TestTheWorklistAsksDoneAsTheContactPageDoesAndHoldsItsNotYet(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	p := e.SeedPromiseThread(t)
	task := e.SeedPromiseTask(t, p)
	at := p.SentAt.AddDate(0, 0, 7)
	if q := worklistQuestion(t, e, task, at); q != nil {
		t.Fatalf("the Worklist asked before any later mail: %+v", q)
	}

	reply := e.LogThreadMail(e.Admin(), t, p.Contact, "thread-listing", p.Address, "outbound", p.SentAt.AddDate(0, 0, 6))
	q := worklistQuestion(t, e, task, at)
	if q == nil {
		t.Fatal("our later reply on the promise thread asked nothing on the Worklist")
	}
	if ids.UUID(q.EmailActivityId) != reply || ids.UUID(q.ContactId) != p.Contact.UUID || q.ClaimKey != momentaction.DoneKey(openapi_types.UUID(task)) {
		t.Fatalf("may_be_done = %+v, want the reply, the recipient and the shared key", q)
	}
	if done := contactmoments.ReadTask(t, e, task).IsDone; done != nil && *done {
		t.Fatal("the question closed the task by itself")
	}

	// The contact page asks the same question with the same key and fingerprint.
	page := contactmoments.PageAsOf(e, at)
	moment := contactmoments.MomentOf(e.Admin(), t, page, p.Contact)
	if moment.MayBeDone == nil || moment.MayBeDone.PromiseType != commonapi.ContactMomentMayBeDonePromiseTypeTask {
		t.Fatalf("the contact page does not ask about the task: %+v", moment)
	}
	if moment.ClaimKey != q.ClaimKey || moment.EvidenceFingerprint != q.EvidenceFingerprint {
		t.Errorf("the contact page asks under %s/%s, the Worklist under %s/%s",
			moment.ClaimKey, moment.EvidenceFingerprint, q.ClaimKey, q.EvidenceFingerprint)
	}

	// Not yet, given through the contact page's own set-aside.
	if err := page.DismissMoment(e.Admin(), p.Contact, contactsapi.DismissContactMomentRequest{
		ClaimKey: q.ClaimKey, EvidenceFingerprint: q.EvidenceFingerprint,
	}); err != nil {
		t.Fatal(err)
	}
	if again := worklistQuestion(t, e, task, at); again != nil {
		t.Errorf("Not yet did not hold on the Worklist: %+v", again)
	}
	if after := contactmoments.MomentOf(e.Admin(), t, page, p.Contact); after.MayBeDone != nil {
		t.Errorf("Not yet did not hold on the contact page: %+v", after)
	}

	// A newer mail asks again.
	newer := e.LogThreadMail(e.Admin(), t, p.Contact, "thread-listing", p.Address, "outbound", p.SentAt.AddDate(0, 0, 6).Add(3*time.Hour))
	if again := worklistQuestion(t, e, task, at); again == nil || ids.UUID(again.EmailActivityId) != newer {
		t.Errorf("a newer mail did not ask again: %+v", again)
	}
}

// A follow-up chases the customer's promise, so our later mail to them asks
// whether the chasing is done. The customer is not one the task promised.
func TestAFollowUpAsksOnceWeWroteToTheCustomerWhosePromiseItChases(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	p := e.SeedPromiseThread(t)
	said := e.LogThreadMail(e.Admin(), t, p.Contact, "thread-listing", p.Address, "inbound", p.SentAt.Add(time.Hour))
	claim := e.RecordClaim(e.Admin(), t, contacts.ClaimInput{
		ContactID: p.Contact, Kind: "commitment_theirs", Body: "Send the signed offer", ActivityID: said,
		Quote: "I will send you the signed offer tomorrow.", Source: provenance.RecordSourceManual,
	})
	locator := e.WsScalar(t, `SELECT evidence_fingerprint FROM conversation_claim WHERE id = $1`, claim.Id)
	due := p.SentAt.AddDate(0, 0, 2)
	followUp, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: new("Follow up on: Send the signed offer"), Source: provenance.RecordSourceManual,
		SystemText: &systemtext.Message{Subject: systemtext.Prose(systemtext.Quote, "")}, DueAt: &due,
		AssigneeID: new(ids.From[ids.UserKind](e.AdminUser)), SourceSystem: new(activities.CommitmentTaskSource),
		SourceID: &locator, SourceActivityID: &said,
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: p.Contact.UUID}},
	})
	if err != nil {
		t.Fatalf("filing the follow-up: %v", err)
	}
	task, at := ids.UUID(followUp.Id), p.SentAt.AddDate(0, 0, 7)
	if q := worklistQuestion(t, e, task, at); q != nil {
		t.Fatalf("the follow-up asked before we wrote again: %+v", q)
	}
	reply := e.LogThreadMail(e.Admin(), t, p.Contact, "thread-listing", p.Address, "outbound", p.SentAt.AddDate(0, 0, 3))
	q := worklistQuestion(t, e, task, at)
	if q == nil || ids.UUID(q.EmailActivityId) != reply || ids.UUID(q.ContactId) != p.Contact.UUID {
		t.Fatalf("may_be_done = %+v, want our reply to the customer", q)
	}
	if row, _ := worklistTaskRow(t, e, task, at); row.PromiseRecipients != nil {
		t.Errorf("the follow-up lists %+v as promised to, want none", *row.PromiseRecipients)
	}
}

func TestANotYetForOneRecipientHoldsUntilWeWriteToAnyRecipientAgain(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	p := e.SeedPromiseThread(t)
	task := e.SeedPromiseTask(t, p)
	const jonasAddress = "jonas@kunde.example"
	jonas := e.SeedThreadContact(t, "Jonas Kunde", jonasAddress)
	e.ClaimPromiseFor(t, p, task, jonas)
	at := p.SentAt.AddDate(0, 0, 9)
	e.LogThreadMail(e.Admin(), t, jonas, "thread-listing", jonasAddress, "outbound", p.SentAt.AddDate(0, 0, 5))
	toLena := e.LogThreadMail(e.Admin(), t, p.Contact, "thread-listing", p.Address, "outbound", p.SentAt.AddDate(0, 0, 6))
	q := worklistQuestion(t, e, task, at)
	if q == nil || ids.UUID(q.EmailActivityId) != toLena || ids.UUID(q.ContactId) != p.Contact.UUID {
		t.Fatalf("may_be_done = %+v, want the newest mail, to Lena", q)
	}
	// Not yet on Lena's page holds for the task, though Jonas had an older mail.
	page := contactmoments.PageAsOf(e, at)
	if err := page.DismissMoment(e.Admin(), p.Contact, contactsapi.DismissContactMomentRequest{
		ClaimKey: q.ClaimKey, EvidenceFingerprint: q.EvidenceFingerprint,
	}); err != nil {
		t.Fatal(err)
	}
	if again := worklistQuestion(t, e, task, at); again != nil {
		t.Errorf("an older mail to Jonas asked again after Not yet: %+v", again)
	}
	toJonas := e.LogThreadMail(e.Admin(), t, jonas, "thread-listing", jonasAddress, "outbound", p.SentAt.AddDate(0, 0, 8))
	if again := worklistQuestion(t, e, task, at); again == nil || ids.UUID(again.EmailActivityId) != toJonas || ids.UUID(again.ContactId) != jonas.UUID {
		t.Errorf("a newer mail to Jonas did not ask again: %+v", again)
	}
}

// A user's agent reads the question its user reads, and their Not yet holds for
// it as it does on the contact page.
func TestAUsersAgentIsAskedAsTheyAreAndSharesTheirNotYet(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	p := e.SeedPromiseThread(t)
	task := e.SeedPromiseTask(t, p)
	e.LogThreadMail(e.Admin(), t, p.Contact, "thread-listing", p.Address, "outbound", p.SentAt.AddDate(0, 0, 6))
	at := p.SentAt.AddDate(0, 0, 7)
	agent := e.AgentFor(t, e.AdminUser, nil, integration.AdminPerms)
	service := newAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return at })
	question := func() *commonapi.WorklistMayBeDone {
		t.Helper()
		day, err := service.Worklist(agent, "mine", "", ids.UUID{}, 100, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range day.Queue {
			if row.Source == "task" && row.Id == task.String() {
				return row.MayBeDone
			}
		}
		t.Fatal("the promise task is not on the agent's Worklist")
		return nil
	}
	asked := question()
	if asked == nil {
		t.Fatal("the agent's Worklist did not ask what its user's asks")
	}
	if err := contactmoments.PageAsOf(e, at).DismissMoment(e.Admin(), p.Contact, contactsapi.DismissContactMomentRequest{
		ClaimKey: asked.ClaimKey, EvidenceFingerprint: asked.EvidenceFingerprint,
	}); err != nil {
		t.Fatal(err)
	}
	if again := question(); again != nil {
		t.Errorf("the agent's Worklist asked again after its user's Not yet: %+v", again)
	}
}

// Automatic work has no user to answer for.
func TestAutomaticWorkReadingTheWorklistIsAskedNothing(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	p := e.SeedPromiseThread(t)
	task := e.SeedPromiseTask(t, p)
	e.LogThreadMail(e.Admin(), t, p.Contact, "thread-listing", p.Address, "outbound", p.SentAt.AddDate(0, 0, 6))
	human, _ := principal.Actor(e.Admin())
	agent := human
	agent.Type, agent.ID = principal.PrincipalAgent, "agent:test"
	ctx := principal.WithActor(e.Admin(), agent)
	at := p.SentAt.AddDate(0, 0, 7)
	service := newAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return at })
	day, err := service.Worklist(ctx, "mine", "", ids.UUID{}, 100, "")
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		// Refused outright today. The seam asks an agent nothing either way.
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range day.Queue {
		if row.Id == task.String() && row.MayBeDone != nil {
			t.Fatalf("automatic work was asked a question only a user answers: %+v", row.MayBeDone)
		}
	}
}

// The company page asks about a promise task kept by mail as the Worklist does.
// It names the same contact, mail, key and fingerprint, so one Not yet holds on both.
func TestTheCompanyPageAsksDoneAsTheWorklistDoes(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	p := e.SeedPromiseThread(t)
	task := e.SeedPromiseTask(t, p)
	company := e.SeedCompany(t, "Kunde GmbH", nil)
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, company_id, source, captured_by)
		VALUES ('employment', $1, $2, 'manual', 'human:x')`, p.Contact.UUID, company)
	at := p.SentAt.AddDate(0, 0, 7)
	e.LogThreadMail(e.Admin(), t, p.Contact, "thread-listing", p.Address, "outbound", p.SentAt.AddDate(0, 0, 6))

	page, err := company360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects,
		approvals.NewService(InstallationDB(e.Pool)), func() time.Time { return at }).Assemble(e.Admin(), ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatal(err)
	}
	var asked *commonapi.WorklistMayBeDone
	for _, step := range page.NextSteps.Data {
		if ids.UUID(step.ActivityId) == task {
			asked = step.MayBeDone
			if step.Overdue {
				t.Error("the company page calls a task overdue while it asks whether it is done")
			}
		}
	}
	want := worklistQuestion(t, e, task, at)
	if asked == nil || want == nil {
		t.Fatalf("company page asked %+v, Worklist asked %+v, want one question on both", asked, want)
	}
	if asked.ClaimKey != want.ClaimKey || asked.EvidenceFingerprint != want.EvidenceFingerprint ||
		asked.EmailActivityId != want.EmailActivityId || asked.ContactId != want.ContactId {
		t.Errorf("company page asked %+v, Worklist asked %+v", asked, want)
	}

	// A colleague who may read the task and not complete it is asked nothing.
	readOnly := integration.AdminPerms
	readOnly.RoleKeys = nil
	readOnly.Objects = maps.Clone(integration.AdminPerms.Objects)
	readOnly.Objects["activity"] = principal.ObjectGrant{Read: true}
	reader, err := company360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects,
		approvals.NewService(InstallationDB(e.Pool)), func() time.Time { return at }).Assemble(e.As(e.Rep1, nil, readOnly), ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatal(err)
	}
	seen := false
	for _, step := range reader.NextSteps.Data {
		if ids.UUID(step.ActivityId) == task {
			seen = true
			if step.MayBeDone != nil {
				t.Errorf("a reader who may not complete the task was asked: %+v", step.MayBeDone)
			}
		}
	}
	if !seen {
		t.Fatal("the read-only reader does not see the task, so the case proves nothing")
	}
}
