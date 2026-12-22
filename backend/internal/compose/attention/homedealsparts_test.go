// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"errors"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func aboutRecord(kind crmcontracts.AttentionSubjectType, id ids.UUID) *crmcontracts.AttentionSubject {
	return &crmcontracts.AttentionSubject{Type: kind, Id: openapi_types.UUID(id)}
}

func TestADealWithATaskAndAMailIsOneRowInDealsAndNoneInOtherWork(t *testing.T) {
	t.Parallel()
	mine, theirs := ids.UUID{1}, ids.UUID{2}
	system := destinationSystemHealth
	queue := []crmcontracts.WorklistItem{
		{Id: "a", Source: crmcontracts.WorklistItemSourceTask, Subject: aboutRecord(subjectDeal, mine)},
		{Id: "b", Source: crmcontracts.WorklistItemSourceCustomerWaiting, Subject: aboutRecord(subjectDeal, mine)},
		{Id: "c", Source: crmcontracts.WorklistItemSourceTask, Subject: aboutRecord(subjectDeal, theirs)},
		{Id: "d", Source: crmcontracts.WorklistItemSourceMeeting, Subject: aboutRecord(subjectDeal, mine)},
		{Id: "e", Source: crmcontracts.WorklistItemSourceDealAtRisk, Subject: aboutRecord(subjectDeal, theirs)},
		{Id: "f", Source: crmcontracts.WorklistItemSourceApproval},
		{Id: "g", Source: crmcontracts.WorklistItemSourceCaptureHealth, Destination: &system},
		{Id: "h", Source: crmcontracts.WorklistItemSourceLeadResponse, Subject: aboutRecord(subjectLead, ids.UUID{3})},
	}
	other, meetings, systemRows := sortHomeDay(queue, map[ids.UUID]bool{mine: true}, map[string]bool{"a": true})
	var got []string
	for _, item := range other {
		got = append(got, item.Id)
	}
	if want := []string{"c", "f"}; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("other work = %v, want %v: a colleague's deal task and the decision stay, the deal's own rows and the lead's do not", got, want)
	}
	if len(meetings) != 1 || meetings[0].Id != "d" {
		t.Errorf("meetings = %v, want the one meeting of the day", meetings)
	}
	if len(systemRows) != 1 || systemRows[0].Id != "g" {
		t.Errorf("system rows = %v, want the one health row, apart from the day's work", systemRows)
	}
}

func TestADecisionAboutTheReadersDealStaysInOtherWorkAndCountsToday(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	expires := now.AddDate(0, 0, 2)
	mine := ids.UUID{1}
	approval := crmcontracts.WorklistItem{
		Id: "approval", Source: crmcontracts.WorklistItemSourceApproval, Category: categoryDecisions,
		Subject: aboutRecord(subjectDeal, mine), DueAt: &expires,
	}
	other, _, _ := sortHomeDay([]crmcontracts.WorklistItem{approval}, map[ids.UUID]bool{mine: true}, nil)
	if len(other) != 1 || other[0].Id != "approval" {
		t.Fatalf("other work = %v, want the decision: a deal row has no place to show it", other)
	}
	if c := homeCounts(nil, other, 0, 0, now, time.UTC); c.OtherThings != 1 {
		t.Errorf("other things = %d, want 1: a decision's date is when it expires, and it is owed now", c.OtherThings)
	}
}

func TestTheCountsAreOnePassOverTheRowsOfTheAnswer(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	row := func(state crmcontracts.HomeDealRowState, counts, isNew bool) crmcontracts.HomeDealRow {
		return crmcontracts.HomeDealRow{State: state, CountsForToday: counts, NewSinceBrief: isNew}
	}
	rows := []crmcontracts.HomeDealRow{
		row(crmcontracts.HomeDealRowStateActNow, true, true),
		row(crmcontracts.HomeDealRowStateActNow, false, false),
		row(crmcontracts.HomeDealRowStateReview, true, false),
		row(crmcontracts.HomeDealRowStateSuggested, true, false),
		row(crmcontracts.HomeDealRowStateWaiting, true, false),
	}
	later := now.AddDate(0, 0, 3)
	other := []crmcontracts.WorklistItem{{Id: "undated"}, {Id: "today", DueAt: &now}, {Id: "later", DueAt: &later}}
	c := homeCounts(rows, other, 2, 0, now, time.UTC)
	if c.DealsNeedYou != 2 || c.Suggested != 1 || c.OpenDeals != 5 || c.OtherThings != 2 || c.SystemIssues != 2 || c.NewSinceBrief != 1 {
		t.Errorf("counts = %+v", c)
	}
	// The Act now deal with no permitted channel is in by_state and in no other count.
	if c.ByState.ActNow != 2 || c.ByState.Review != 1 || c.ByState.Suggested != 1 {
		t.Errorf("by_state = %+v, want every row", c.ByState)
	}
	if c.WorkThrough != c.DealsNeedYou+c.Suggested+c.OtherThings {
		t.Errorf("work through = %d, want %d + %d + %d", c.WorkThrough, c.DealsNeedYou, c.Suggested, c.OtherThings)
	}
}

func TestAFailedSourceIsNamedAndNeverReadsAsAnEmptySection(t *testing.T) {
	t.Parallel()
	failed := sectionOf(0, errors.New("down"), nil, false)
	if failed.State != crmcontracts.HomeSectionStateStateFailed || failed.EmptyReason == nil ||
		*failed.EmptyReason != crmcontracts.HomeSectionStateEmptyReasonSourceUnreadable {
		t.Errorf("a failed section = %+v, want failed and unreadable", failed)
	}
	partial := sectionOf(3, nil, []string{"accounting_sync"}, false)
	if partial.State != crmcontracts.HomeSectionStateStatePartial || partial.EmptyReason != nil || partial.FailedSources == nil {
		t.Errorf("a partial section = %+v, want partial, named, with rows", partial)
	}
	quiet := sectionOf(0, nil, nil, true)
	if quiet.EmptyReason == nil || *quiet.EmptyReason != crmcontracts.HomeSectionStateEmptyReasonWorkOutsideToday {
		t.Errorf("an empty section with later work = %+v, want work outside today", quiet)
	}
}

func TestHomeOnlyFoldsTheTaskThatTheDealActionOpens(t *testing.T) {
	t.Parallel()
	mine := ids.UUID{1}
	queue := []crmcontracts.WorklistItem{
		{Id: "draft", Source: sourceTask, Subject: aboutRecord(subjectDeal, mine)},
		{Id: "order", Source: sourceTask, Subject: aboutRecord(subjectDeal, mine)},
	}
	other, _, _ := sortHomeDay(queue, map[ids.UUID]bool{mine: true}, map[string]bool{"order": true})
	if len(other) != 1 || other[0].Id != "draft" {
		t.Fatalf("the separate promise was lost or counted twice: %+v", other)
	}
}

func TestHomeReviewReordersLeadsWithoutRemovingRoutineWork(t *testing.T) {
	t.Parallel()
	rows := []crmcontracts.HomeLeadRow{{Id: openapi_types.UUID{1}}, {Id: openapi_types.UUID{2}}}
	key := "lead:" + rows[1].Id.String()
	orderReviewedLeads(rows, &crmcontracts.HomeReview{First: &key, Decisions: []crmcontracts.HomeDecision{{Obligation: key, Action: crmcontracts.HomeDecisionActionAct}}})
	if rows[0].Id[0] != 2 || rows[1].Id[0] != 1 || rows[1].Rank != 1 {
		t.Fatalf("wrong lead order: %+v", rows)
	}
}

func TestHomeCarriesOnlyTheRepresentedTasksConversation(t *testing.T) {
	task := openapi_types.UUID(ids.NewV7())
	mail := openapi_types.UUID(ids.NewV7())
	other := openapi_types.UUID(ids.NewV7())
	action := &crmcontracts.HomeDealAction{TaskId: &task, Kind: crmcontracts.HomeDealActionKindOpenTask}
	move := &crmcontracts.WorklistMove{TaskId: &task, ActivityId: &mail, Basis: &crmcontracts.WorkEvidenceBasis{SourceActivityId: mail}, Action: crmcontracts.WorklistMoveActionDraftReply}
	deals := []crmcontracts.HomeDealRow{{Action: action}}
	queue := []crmcontracts.WorklistItem{
		{Id: task.String(), Source: sourceTask, Move: move, Title: new("Send proposal")},
		{Id: other.String(), Source: sourceTask, Move: &crmcontracts.WorklistMove{TaskId: &other}},
	}
	carryReviewMoves(deals, queue)
	if action.FollowUpMove != move || action.TaskSubject == nil || *action.TaskSubject != "Send proposal" {
		t.Fatal("deal lost the represented task's conversation")
	}
	deals[0].PrivateCheck = new(true)
	action.FollowUpMove = nil
	carryReviewMoves(deals, queue)
	if action.FollowUpMove != nil {
		t.Fatal("internal check offered a customer reply")
	}
}

func TestUrgentTaskKeepsItsDrawerControlsAndCountsOnce(t *testing.T) {
	task := openapi_types.UUID(ids.NewV7())
	deal := ids.NewV7()
	rows := []crmcontracts.HomeDealRow{{State: crmcontracts.HomeDealRowStateActNow, CountsForToday: true, Action: &crmcontracts.HomeDealAction{TaskId: &task, Kind: crmcontracts.HomeDealActionKindOpenTask}}}
	queue := []crmcontracts.WorklistItem{
		{Source: sourceTask, Id: task.String(), Subject: aboutRecord(subjectDeal, deal), Urgent: new(true)},
		{Source: sourceTask, Id: "call", Subject: aboutRecord(subjectLead, ids.NewV7()), Urgent: new(true)},
	}
	other, _, _ := sortHomeDay(queue, map[ids.UUID]bool{deal: true}, map[string]bool{task.String(): true})
	counts := homeCounts(rows, other, 0, 0, time.Time{}, time.UTC)
	if len(other) != 2 || counts.OtherThings != 1 || counts.WorkThrough != 2 {
		t.Fatalf("lost or double-counted task: %+v, %+v", other, counts)
	}
}
