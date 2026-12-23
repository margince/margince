// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// chasedPromise is a customer's promise read out of a meeting, and the
// follow-up task its logger accepted to chase it.
type chasedPromise struct {
	*transcriptEnv
	claim, followUp, customer ids.UUID
}

func seedChasedPromise(t *testing.T) chasedPromise {
	t.Helper()
	e := setupTranscript(t)
	e.GrantRole(t, e.Rep1, "rep")
	e.GrantRole(t, e.AdminUser, "admin")
	customer, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{FullName: "Frédéric de Gombert"})
	if err != nil {
		t.Fatalf("creating the customer: %v", err)
	}
	e.linkTranscriptContact(t, ids.UUID(customer.Id))
	reply, err := json.Marshal(map[string]any{"proposals": []map[string]any{{
		"summary": "Send the revised pricing.", "owner": "Frédéric de Gombert", "promiser_ref": "contact:" + customer.Id.String(),
		"due_date": clocktest.Now(t).AddDate(0, 0, 7).Format(time.DateOnly), "source_lines": []int{3}, "confidence": 0.9,
		"commitment": &commitmentMeaning{State: "open", DeadlinePrecision: "day", DeadlineQuote: "Friday"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	read := e.read(t, cannedBrain{reply: string(reply)})
	if len(read.ProposalIDs) != 1 {
		t.Fatalf("want one follow-up proposal, got %d", len(read.ProposalIDs))
	}
	if _, err := e.svc.Decide(e.ctx, ids.From[ids.ApprovalKind](read.ProposalIDs[0]), true, nil); err != nil {
		t.Fatalf("accepting the follow-up: %v", err)
	}
	return chasedPromise{
		transcriptEnv: e, customer: ids.UUID(customer.Id),
		claim:    ids.MustParse(e.wsString(t, `SELECT id::text FROM conversation_claim WHERE kind = 'commitment_theirs'`)),
		followUp: ids.MustParse(e.wsString(t, `SELECT id::text FROM activity WHERE kind = 'task'`)),
	}
}

func (c chasedPromise) settle(t *testing.T, status string) {
	t.Helper()
	if err := c.Contacts.SettleConversationClaim(c.Admin(), c.claim, status); err != nil {
		t.Fatalf("settling the customer's promise %s: %v", status, err)
	}
	kept := keptCommitment{transcriptEnv: c.transcriptEnv, claim: c.claim, settle: NewCommitmentSettleTrigger(c.Pool, slog.Default())}
	kept.deliver(t, kept.newest(t, eventClaimChanged, `envelope->'payload'->>'claim_id' = $2`, c.claim.String()))
}

func (c chasedPromise) followUpDone(t *testing.T) string {
	t.Helper()
	return c.wsString(t, `SELECT is_done::text FROM activity WHERE id = $1`, c.followUp)
}

// The follow-up is the logger's to chase, so finishing it says nothing about
// whether the customer kept their word.
func TestAFollowUpIsTiedToThePromiseItChasesWithoutStandingForIt(t *testing.T) {
	t.Parallel()
	c := seedChasedPromise(t)
	claims, err := c.Contacts.ClaimsOnOrChasedByTasks(c.ctx, []ids.UUID{c.followUp})
	if err != nil {
		t.Fatalf("reading the promise the follow-up chases: %v", err)
	}
	if len(claims) != 1 || claims[0].ID != c.claim || claims[0].Contact != c.customer || !claims[0].Chased ||
		claims[0].Task == nil || *claims[0].Task != c.followUp {
		t.Fatalf("the follow-up reads %+v, want only the customer's promise, marked chased", claims)
	}
	onTask, err := c.Contacts.ClaimsOnTasks(c.ctx, []ids.UUID{c.followUp})
	if err != nil || len(onTask) != 0 {
		t.Fatalf("the follow-up stands for %d promise(s), %v; want none, so Done leaves the customer's promise open", len(onTask), err)
	}
}

func TestAKeptCustomerPromiseCompletesItsFollowUp(t *testing.T) {
	t.Parallel()
	c := seedChasedPromise(t)
	c.settle(t, claimStatusDone)
	if done := c.followUpDone(t); done != "true" {
		t.Errorf("the customer kept the promise and its follow-up is still open (is_done %s)", done)
	}
}

func TestADismissedCustomerPromiseCompletesItsFollowUp(t *testing.T) {
	t.Parallel()
	c := seedChasedPromise(t)
	c.settle(t, claimStatusDismissed)
	if done := c.followUpDone(t); done != "true" {
		t.Errorf("the promise was dismissed and its follow-up is still open (is_done %s)", done)
	}
}
