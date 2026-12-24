// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"encoding/json"
	"maps"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	assignmentsapi "github.com/margince/margince/backend/internal/contracts/assignments"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/assignments"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// staffedDeal is a deal Rep3 owns that Rep2 may not edit. Rep1 holds two live
// responsibilities on it: the deal-team label Margince added, and an account manager.
type staffedDeal struct {
	deal      ids.UUID
	automatic ids.UUID
	personal  ids.UUID
}

func staffDealFor(t *testing.T, e *integration.Env, name string) staffedDeal {
	t.Helper()
	pipeline, stage, _ := integration.DealFixture(t, e)
	return staffDealIn(t, e, name, pipeline, stage)
}

func staffDealIn(t *testing.T, e *integration.Env, name string, pipeline ids.PipelineID, stage ids.StageID) staffedDeal {
	t.Helper()
	deal := e.SeedDeal(t, name, pipeline, stage, &e.Rep3)
	store := assignments.NewStore(e.DB())
	give := func(roleKey, source string) ids.UUID {
		role, err := ids.Parse(e.WsScalar(t, `SELECT id::text FROM record_role WHERE key=$1`, roleKey))
		if err != nil {
			t.Fatal(err)
		}
		created, err := store.CreateAssignment(e.Admin(), assignments.CreateAssignmentInput{
			RecordType: assignmentsapi.AssignmentRecordTypeDeal, RecordID: deal,
			SubjectKind: assignmentsapi.AssignmentSubjectKindUser, SubjectID: e.Rep1, RoleID: role, Source: source,
		})
		if err != nil {
			t.Fatal(err)
		}
		return ids.UUID(created.Id)
	}
	return staffedDeal{deal: deal, automatic: give("deal_team", assignments.AutomaticSource), personal: give("account_manager", "")}
}

func assignmentEnded(t *testing.T, e *integration.Env, assignment ids.UUID) bool {
	t.Helper()
	return e.WsCount(t, `SELECT count(*) FROM record_assignment WHERE id=$1 AND archived_at IS NOT NULL`, assignment) == 1
}

func TestHandoverEndsTheAutomaticLabelAndNamesWhatCouldNotMove(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	memberManagerFor(t, e)
	staffed := staffDealFor(t, e, "Receiver cannot edit")
	deactivate(t, e, e.Rep1)

	result, err := handoverSeamFor(e).HandOver(integration.OnSeat(e.Admin(), principal.SeatFull), e.Rep1, e.Rep2)
	if err != nil {
		t.Fatal(err)
	}
	if !assignmentEnded(t, e, staffed.automatic) {
		t.Fatal("the label Margince added stayed live")
	}
	if got := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_type='record_assignment' AND entity_id=$1 AND action='archive'`, staffed.automatic); got != 1 {
		t.Fatalf("ending the label wrote %d audit rows", got)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM event_outbox o JOIN audit_log a ON a.id=(o.envelope->'trace'->>'audit_log_id')::uuid WHERE a.entity_id=$1 AND a.action='archive'`, staffed.automatic); got != 1 {
		t.Fatalf("ending the label wrote %d events", got)
	}
	if assignmentEnded(t, e, staffed.personal) || result.Left.RecordAssignment != 1 || result.Moved.RecordAssignment != 0 {
		t.Fatalf("the hand-set responsibility must stay and be the only one counted: %+v", result)
	}
	if len(result.LeftRecords) != 1 {
		t.Fatalf("left records = %+v", result.LeftRecords)
	}
	entry := result.LeftRecords[0]
	if entry.RecordType != identityapi.UserHandoverStayedRecordTypeDeal || entry.Name != "Receiver cannot edit" ||
		entry.Stayed == nil || *entry.Stayed != "Account manager" || entry.Reason != identityapi.UserHandoverStayedReasonReceiverCannotEdit {
		t.Fatalf("stayed entry = %+v", entry)
	}
}

func TestHandoverMovesAResponsibilitySetByHand(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	memberManagerFor(t, e)
	staffed := staffDealFor(t, e, "Receiver can edit")
	e.WsExec(t, `INSERT INTO role_assignment(user_id,role_id) SELECT $1::uuid,id FROM role WHERE key='admin'`, e.Rep2)
	deactivate(t, e, e.Rep1)

	result, err := handoverSeamFor(e).HandOver(integration.OnSeat(e.Admin(), principal.SeatFull), e.Rep1, e.Rep2)
	if err != nil {
		t.Fatal(err)
	}
	if result.Moved.RecordAssignment != 1 || len(result.LeftRecords) != 0 || result.Left.RecordAssignment != 0 {
		t.Fatalf("handover = %+v", result)
	}
	if got := e.WsScalar(t, `SELECT user_id::text FROM record_assignment WHERE id=$1`, staffed.personal); got != e.Rep2.String() {
		t.Fatalf("account manager went to %s", got)
	}
}

func TestHandoverBeforeDeactivationLeavesTheAutomaticLabel(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	memberManagerFor(t, e)
	staffed := staffDealFor(t, e, "Colleague still works here")
	e.WsExec(t, `UPDATE record_assignment SET archived_at=now() WHERE id=$1`, staffed.personal)

	result, err := handoverSeamFor(e).HandOver(integration.OnSeat(e.Admin(), principal.SeatFull), e.Rep1, e.Rep2)
	if err != nil {
		t.Fatal(err)
	}
	if assignmentEnded(t, e, staffed.automatic) || result.Left.RecordAssignment != 0 || result.Moved.RecordAssignment != 0 {
		t.Fatalf("an active member's label must stay out of the handover: %+v", result)
	}
}

func TestAHandoverNeverNamesARecordTheCallerMayNotRead(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	memberManagerFor(t, e)
	staffDealFor(t, e, "Another owner's deal")
	deactivate(t, e, e.Rep1)
	blind := integration.AdminPerms
	blind.Objects = maps.Clone(blind.Objects)
	blind.Objects["deal"] = principal.ObjectGrant{}
	caller := integration.OnSeat(e.As(e.AdminUser, nil, blind), principal.SeatFull)

	result, err := handoverSeamFor(e).HandOver(caller, e.Rep1, e.Rep2)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.LeftRecords) != 0 {
		t.Fatalf("the list named a record the caller may not read: %+v", result.LeftRecords)
	}
}

func TestRemovingAMemberWhoseOnlyLeftoverIsTheAutomaticLabel(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	manager := memberManagerFor(t, e)
	staffed := staffDealFor(t, e, "Only the label")
	e.WsExec(t, `UPDATE record_assignment SET archived_at=now() WHERE id=$1`, staffed.personal)
	deactivate(t, e, e.Rep1)
	ctx := integration.OnSeat(e.As(e.AdminUser, nil, integration.AdminWithSignals), principal.SeatFull)
	preview, err := manager.Preview(ctx, e.Rep1, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	actor, err := manager.service.MemberAdministrator(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.service.RetireMember(ctx, actor, ids.From[ids.UserKind](e.Rep1), nil, preview.Token, false); err != nil {
		t.Fatalf("the automatic label blocked the removal: %v", err)
	}
	if !assignmentEnded(t, e, staffed.automatic) {
		t.Fatal("the label outlived the member")
	}
}

func listedDeals(t *testing.T, raw string) map[string]bool {
	t.Helper()
	var replayed identityapi.UserHandoverResult
	if err := json.Unmarshal([]byte(raw), &replayed); err != nil {
		t.Fatal(err)
	}
	named := map[string]bool{}
	for _, entry := range replayed.LeftRecords {
		named[entry.Name] = true
	}
	return named
}

func TestAReplayedHandoverNamesOnlyWhatTheCallerMayStillReadAndIsLive(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	memberManagerFor(t, e)
	pipeline, stage, _ := integration.DealFixture(t, e)
	staffDealIn(t, e, "Revoked deal", pipeline, stage)
	archived := staffDealIn(t, e, "Archived deal", pipeline, stage)
	deactivate(t, e, e.Rep1)
	admin := integration.OnSeat(e.Admin(), principal.SeatFull)
	result, err := handoverSeamFor(e).HandOver(admin, e.Rep1, e.Rep2)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	restore := handoverReplayRestore(newAttentionNames(e.DB()))
	replay := func(ctx context.Context) map[string]bool {
		body, err := restore(ctx, handoverRoute, string(stored))
		if err != nil {
			t.Fatal(err)
		}
		return listedDeals(t, body)
	}
	if got := replay(admin); !got["Revoked deal"] || !got["Archived deal"] {
		t.Fatalf("an unchanged replay lost a record: %v", got)
	}
	if _, err := e.Deals.ArchiveDeal(e.Admin(), ids.From[ids.DealKind](archived.deal), nil); err != nil {
		t.Fatal(err)
	}
	if got := replay(admin); !got["Revoked deal"] || got["Archived deal"] {
		t.Fatalf("a replay after the archive named %v", got)
	}
	blind := integration.AdminPerms
	blind.Objects = maps.Clone(blind.Objects)
	blind.Objects["deal"] = principal.ObjectGrant{}
	if got := replay(e.As(e.AdminUser, nil, blind)); len(got) != 0 {
		t.Fatalf("a caller without deal access was handed %v", got)
	}
}

func TestTheHandoverStayedListIsCappedAfterTheReadFilter(t *testing.T) {
	t.Parallel()
	entries := make([]identityapi.UserHandoverStayed, maxStayedRecords+3)
	listed, more := capStayedRecords(entries)
	if len(listed) != maxStayedRecords || more != 3 {
		t.Fatalf("capped to %d with %d more", len(listed), more)
	}
	listed, more = capStayedRecords(entries[:2])
	if len(listed) != 2 || more != 0 {
		t.Fatalf("a short list became %d with %d more", len(listed), more)
	}
}
