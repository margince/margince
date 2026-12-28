// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

const reconfirmQuote = "Security requests 12 June. Jules has not accepted the earlier date."

// stageStoredCommitment stages a commitment card through the production writer
// for the admin, and returns its id. reconfirm marks the shape the removed chat
// reconfirmation used to stage.
func stageStoredCommitment(t *testing.T, e *integration.Env, company, note ids.UUID, locator string, reconfirm bool) ids.ApprovalID {
	t.Helper()
	owner := e.AdminUser
	dispatcher := NewCommitmentDispatcher(e.Pool, NewApprovalsService(InstallationDB(e.Pool)))
	commitment := Commitment{SourceActivityID: note, Locator: locator, Evidence: approvals.Evidence{SourceType: string(recordTypeActivity), SourceID: note, Snippet: reconfirmQuote}}
	proposal := CommitmentTaskProposal{
		ReconfirmSource: reconfirm, PromiserSeatID: &owner, SourceActivityID: note, Summary: "Question " + locator, SeatID: &owner,
		Quote: reconfirmQuote, Locator: locator, Body: "Question " + locator,
		Links: []activities.ActivityLinkInput{{EntityType: "company", EntityID: company}},
	}
	var staged ids.UUID
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		var err error
		_, staged, err = dispatcher.stageCommitmentProposal(e.Admin(), tx, commitment, proposal, ids.Nil, owner, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if staged.IsZero() {
		t.Fatalf("the writer staged no card for %s", locator)
	}
	return ids.From[ids.ApprovalKind](staged)
}

func seedChatNote(t *testing.T, e *integration.Env, company ids.UUID, key string) ids.UUID {
	t.Helper()
	source := provenance.ChatSummarySource
	raw := map[string]any{"provider": "slack", "generated_fingerprint": activities.ChatSummaryFingerprint("Earlier date", "Jules accepted 14 June.")}
	note, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "note", Subject: new("Earlier date"), Body: new("Jules accepted 14 June."), Source: provenance.ChatSummaryOrigin,
		SourceSystem: &source, SourceID: &key, Raw: &raw, Origin: activities.OriginAgent,
		Links: []activities.ActivityLinkInput{{EntityType: "company", EntityID: company}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(note.Id)
}

// A card stored before chat summaries stopped asking reconfirmation questions
// previews as stale, and approving it writes no task.
func TestAStoredReconfirmationCardIsStaleAndCreatesNoTask(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	e.GrantRole(t, e.AdminUser, "admin")
	company := e.SeedCompany(t, "Pilot account", &e.AdminUser)
	card := stageStoredCommitment(t, e, company, seedChatNote(t, e, company, "stored-root"), "stored-reconfirm", true)
	svc := NewApprovalsServiceWithEffects(e.Pool)

	wire, err := svc.GetWire(e.Admin(), card)
	if err != nil || wire.Preview == nil || wire.Preview.State != previewStaleState {
		t.Fatalf("preview of a stored reconfirmation card = %+v, %v; want state %q", wire.Preview, err, previewStaleState)
	}
	if _, err := svc.Decide(e.Admin(), card, true, nil); err == nil {
		t.Fatal("approving a stored reconfirmation card succeeded")
	}
	if n := e.WsCount(t, `SELECT count(*) FROM activity WHERE kind = 'task'`); n != 0 {
		t.Fatalf("%d task(s) written by approving a stored reconfirmation card, want none", n)
	}
}

// The data task withdraws stored reconfirmation cards, so the Worklist and
// Home count, the tool listing and the stored row all agree. A commitment card
// that is not a reconfirmation stays pending.
func TestTheDataTaskWithdrawsStoredReconfirmationCardsOnEverySurface(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	e.GrantRole(t, e.AdminUser, "admin")
	company := e.SeedCompany(t, "Pilot account", &e.AdminUser)
	old := stageStoredCommitment(t, e, company, seedChatNote(t, e, company, "first-root"), "stored-reconfirm", true)
	kept := stageStoredCommitment(t, e, company, seedChatNote(t, e, company, "second-root"), "stored-promise", false)
	svc := NewApprovalsServiceWithEffects(e.Pool)
	status := "pending"

	if n := e.WsCount(t, `SELECT count(*) FROM approval WHERE kind = 'commitment_task' AND status = 'pending'`); n != 2 {
		t.Fatalf("pending commitment cards before the task = %d, want both", n)
	}
	inbox := approvalInbox{svc: svc}
	if page, err := inbox.ListApprovals(e.Admin(), agents.ApprovalQuery{}); err != nil || len(page.Approvals) != 2 {
		t.Fatalf("tool listing before the task = %+v, %v; want both cards, the stale one included", page, err)
	}
	system := principal.SystemActing(e.Admin(), "system:datatask-test")
	if err := database.WithTx(system, e.Pool, func(tx pgx.Tx) error {
		_, err := approvals.WithdrawReconfirmCardsTx(system, tx, datatask.BatchIn{Limit: 50, RunID: ids.NewV7()})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	rows, _, err := svc.ListWire(e.Admin(), approvals.ListInput{Status: &status, RequestedForReader: true, Limit: 20})
	if err != nil || len(rows) != 1 || ids.UUID(rows[0].Id) != kept.UUID {
		t.Fatalf("Worklist cards after the task = %d, %v; want only the promise card", len(rows), err)
	}
	if count, err := svc.CountPending(e.Admin(), approvals.ListInput{RequestedForReader: true}); err != nil || count.Count != 1 {
		t.Fatalf("pending count after the task = %+v, %v; want 1", count, err)
	}
	page, err := inbox.ListApprovals(e.Admin(), agents.ApprovalQuery{})
	if err != nil || len(page.Approvals) != 1 {
		t.Fatalf("tool listing after the task = %+v, %v; want one card", page, err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval WHERE id = $1 AND status = 'expired'`, old); n != 1 {
		t.Fatal("the stored reconfirmation card is not closed")
	}
	if n := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_type = 'approval' AND entity_id = $1 AND after->>'status' = 'expired'`, old); n != 1 {
		t.Fatalf("the withdrawal wrote %d audit rows, want one", n)
	}
}
