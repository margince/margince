// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"errors"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func aboutRecord(kind commonapi.AttentionSubjectType, id ids.UUID) *commonapi.AttentionSubject {
	return &commonapi.AttentionSubject{Type: kind, Id: openapi_types.UUID(id)}
}

func TestADealWithATaskAndAMailIsOneRowInDealsAndNoneInOtherWork(t *testing.T) {
	t.Parallel()
	mine, theirs := ids.UUID{1}, ids.UUID{2}
	system := destinationSystemHealth
	queue := []briefapi.WorklistItem{
		{Id: "a", Source: briefapi.WorklistItemSourceTask, Subject: aboutRecord(subjectDeal, mine)},
		{Id: "b", Source: briefapi.WorklistItemSourceCustomerWaiting, Subject: aboutRecord(subjectDeal, mine)},
		{Id: "c", Source: briefapi.WorklistItemSourceTask, Subject: aboutRecord(subjectDeal, theirs)},
		{Id: "d", Source: briefapi.WorklistItemSourceMeeting, Subject: aboutRecord(subjectDeal, mine)},
		{Id: "e", Source: briefapi.WorklistItemSourceDealAtRisk, Subject: aboutRecord(subjectDeal, theirs)},
		{Id: "f", Source: briefapi.WorklistItemSourceApproval},
		{Id: "g", Source: briefapi.WorklistItemSourceCaptureHealth, Destination: &system},
		{Id: "h", Source: briefapi.WorklistItemSourceLeadResponse, Subject: aboutRecord(subjectLead, ids.UUID{3})},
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
	approval := briefapi.WorklistItem{
		Id: "approval", Source: briefapi.WorklistItemSourceApproval, Category: categoryDecisions,
		Subject: aboutRecord(subjectDeal, mine), DueAt: &expires,
	}
	other, _, _ := sortHomeDay([]briefapi.WorklistItem{approval}, map[ids.UUID]bool{mine: true}, nil)
	if len(other) != 1 || other[0].Id != "approval" {
		t.Fatalf("other work = %v, want the decision: a deal row has no place to show it", other)
	}
	if c := homeCounts(nil, other, 0, nil, now, time.UTC); c.OtherThings != 1 {
		t.Errorf("other things = %d, want 1: a decision's date is when it expires, and it is owed now", c.OtherThings)
	}
}

func TestTheCountsAreOnePassOverTheRowsOfTheAnswer(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	row := func(state commonapi.HomeDealRowState, counts, isNew bool) commonapi.HomeDealRow {
		return commonapi.HomeDealRow{State: state, CountsForToday: counts, NewSinceBrief: isNew}
	}
	rows := []commonapi.HomeDealRow{
		row(commonapi.HomeDealRowStateActNow, true, true),
		row(commonapi.HomeDealRowStateActNow, false, false),
		row(commonapi.HomeDealRowStateReview, true, false),
		row(commonapi.HomeDealRowStateSuggested, true, false),
		row(commonapi.HomeDealRowStateWaiting, true, false),
	}
	later := now.AddDate(0, 0, 3)
	other := []briefapi.WorklistItem{{Id: "undated"}, {Id: "today", DueAt: &now}, {Id: "later", DueAt: &later}}
	c := homeCounts(rows, other, 2, nil, now, time.UTC)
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
	if failed.State != briefapi.HomeSectionStateStateFailed || failed.EmptyReason == nil ||
		*failed.EmptyReason != briefapi.HomeSectionStateEmptyReasonSourceUnreadable {
		t.Errorf("a failed section = %+v, want failed and unreadable", failed)
	}
	partial := sectionOf(3, nil, []string{"accounting_sync"}, false)
	if partial.State != briefapi.HomeSectionStateStatePartial || partial.EmptyReason != nil || partial.FailedSources == nil {
		t.Errorf("a partial section = %+v, want partial, named, with rows", partial)
	}
	quiet := sectionOf(0, nil, nil, true)
	if quiet.EmptyReason == nil || *quiet.EmptyReason != briefapi.HomeSectionStateEmptyReasonWorkOutsideToday {
		t.Errorf("an empty section with later work = %+v, want work outside today", quiet)
	}
}

func TestHomeOnlyFoldsTheTaskThatTheDealActionOpens(t *testing.T) {
	t.Parallel()
	mine := ids.UUID{1}
	queue := []briefapi.WorklistItem{
		{Id: "draft", Source: sourceTask, Subject: aboutRecord(subjectDeal, mine)},
		{Id: "order", Source: sourceTask, Subject: aboutRecord(subjectDeal, mine)},
	}
	other, _, _ := sortHomeDay(queue, map[ids.UUID]bool{mine: true}, map[string]bool{"order": true})
	if len(other) != 1 || other[0].Id != "draft" {
		t.Fatalf("the separate promise was lost or counted twice: %+v", other)
	}
}

func TestHomeCarriesOnlyTheRepresentedTasksConversation(t *testing.T) {
	task := openapi_types.UUID(ids.NewV7())
	mail := openapi_types.UUID(ids.NewV7())
	other := openapi_types.UUID(ids.NewV7())
	action := &commonapi.HomeDealAction{TaskId: &task, Kind: commonapi.HomeDealActionKindOpenTask}
	move := &commonapi.WorklistMove{TaskId: &task, ActivityId: &mail, Basis: &commonapi.WorkEvidenceBasis{SourceActivityId: mail}, Action: commonapi.WorklistMoveActionDraftReply}
	deals := []commonapi.HomeDealRow{{Action: action}}
	queue := []briefapi.WorklistItem{
		{Id: task.String(), Source: sourceTask, Move: move, Title: new("Send proposal")},
		{Id: other.String(), Source: sourceTask, Move: &commonapi.WorklistMove{TaskId: &other}},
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
	rows := []commonapi.HomeDealRow{{State: commonapi.HomeDealRowStateActNow, CountsForToday: true, Action: &commonapi.HomeDealAction{TaskId: &task, Kind: commonapi.HomeDealActionKindOpenTask}}}
	queue := []briefapi.WorklistItem{
		{Source: sourceTask, Id: task.String(), Subject: aboutRecord(subjectDeal, deal), Urgent: new(true)},
		{Source: sourceTask, Id: "call", Subject: aboutRecord(subjectLead, ids.NewV7()), Urgent: new(true)},
	}
	other, _, _ := sortHomeDay(queue, map[ids.UUID]bool{deal: true}, map[string]bool{task.String(): true})
	counts := homeCounts(rows, other, 0, nil, time.Time{}, time.UTC)
	if len(other) != 2 || counts.OtherThings != 1 || counts.WorkThrough != 2 {
		t.Fatalf("lost or double-counted task: %+v, %+v", other, counts)
	}
}

func TestDealCheckCountsOnlyAnIndependentSellerTaskTwice(t *testing.T) {
	task := openapi_types.UUID(ids.NewV7())
	deal := openapi_types.UUID(ids.NewV7())
	for _, mode := range []briefapi.HomePlanMode{briefapi.HomePlanModePersonal, briefapi.HomePlanModeDated} {
		row := commonapi.HomeDealRow{
			Id: deal, State: commonapi.HomeDealRowStateActNow, CountsForToday: true,
			ReaderRole: commonapi.HomeDealRowReaderRoleDealOwner, Action: &commonapi.HomeDealAction{TaskId: &task},
			Source: commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKindTask},
		}
		check := briefapi.HomeDecision{Action: briefapi.HomeDecisionActionCheck, Obligation: "deal:" + deal.String(), Why: "Confirm the dimensions with Sam"}
		checkTask := briefapi.HomeDecision{Action: briefapi.HomeDecisionActionCheck, Obligation: "activity:" + task.String(), Why: "Review the dimensions"}
		verify := func(want int, items ...briefapi.HomeDecision) {
			t.Helper()
			home := briefapi.HomeDeals{Deals: []commonapi.HomeDealRow{row}, Plan: &briefapi.HomePlan{Mode: mode, Items: items}}
			home.Counts = homeCounts(home.Deals, nil, 0, nil, time.Time{}, time.UTC)
			countSeparateTasks(&home, planChecks(items))
			split := home.Deals[0].SeparateTask
			if home.Counts.WorkThrough != want || (split != nil && *split) != (want == 2) {
				t.Fatalf("%s: want %d steps, got %+v", mode, want, home.Counts)
			}
		}
		verify(2, check)
		verify(1, check, checkTask)
		verify(1, checkTask)
		checkTask.PriorityOnly = new(true)
		verify(2, checkTask, check)
		row.CountsForToday = false
		verify(1, check)
		row.State = commonapi.HomeDealRowStateScheduled
		verify(0, check)
		row.State, row.CountsForToday = commonapi.HomeDealRowStateActNow, true
		row.Source.TaskAssigneeId = &deal
		verify(1, check)
		row.Source.TaskAssigneeId = nil
		row.PauseEndsAt = new(time.Time)
		verify(0, check)
	}
}

func TestHomeGroupsOnlyTheWaitingMessageThatTheDealRepresents(t *testing.T) {
	mail := openapi_types.UUID(ids.NewV7())
	deal := commonapi.HomeDealRow{
		Id: openapi_types.UUID(ids.NewV7()), State: commonapi.HomeDealRowStateActNow, CountsForToday: true,
		Source: commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKindRequest, Ref: &commonapi.AttentionSubject{Id: mail}},
	}
	waiting := []briefapi.WorklistItem{{Id: mail.String(), Source: sourceWaiting, Level: levelPinned, Because: []briefapi.WorklistReason{{Kind: briefapi.WorklistReasonKindPinned}}}, {Id: "other", Source: sourceWaiting}}
	checks := planChecks([]briefapi.HomeDecision{{Obligation: reviewKey(deal), Action: briefapi.HomeDecisionActionCheck}})
	both, _ := mergeHomeSteps(waiting[:1], []commonapi.HomeDealRow{deal}, nil, checks)
	if len(both) != 1 || both[0].Id != mail.String() {
		t.Fatal("a check with a colleague absorbed the buyer reply")
	}
	other, pins := mergeHomeSteps(waiting, []commonapi.HomeDealRow{deal}, nil, nil)
	if len(other) != 1 || other[0].Id != "other" || len(pins) != 1 || pins[0] != reviewKey(deal) {
		t.Fatalf("want the pin on the deal and the second mail separate, got %+v and %v", other, pins)
	}
}

func TestHomeUsesTheReviewedResponseOnceAndKeepsTheDrawing(t *testing.T) {
	deal, mail, answer, drawing := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	task := briefapi.WorklistItem{Level: levelPromise, Source: sourceTask, Id: answer.String(), Subject: aboutRecord(subjectDeal, deal), SourceRecord: aboutRecord("activity", mail), TaskType: new(commonapi.TaskTypeReply), Urgent: new(true)}
	promise := task
	promise.Id, promise.SourceRecord = drawing.String(), aboutRecord("activity", ids.NewV7())
	waiting := briefapi.WorklistItem{Source: sourceWaiting, Id: mail.String(), Subject: task.Subject, Consequence: buyerWaits, Level: levelWaiting}
	row := commonapi.HomeDealRow{
		Id: openapi_types.UUID(deal), State: commonapi.HomeDealRowStateActNow, CountsForToday: true,
		Action: &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindCreateTask},
		Source: commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKindRequest, Ref: task.SourceRecord},
	}
	home := briefapi.HomeDeals{
		Deals: []commonapi.HomeDealRow{row}, OtherWork: []briefapi.WorklistItem{waiting, promise, task},
		Plan: &briefapi.HomePlan{Items: []briefapi.HomeDecision{{Obligation: workObligation(task), Action: briefapi.HomeDecisionActionAct}}},
	}
	linkRequestTasks(&home, nil, time.UTC)
	action := home.Deals[0].Action
	if action.Kind != commonapi.HomeDealActionKindOpenTask || action.TaskId == nil || action.TaskId.String() != task.Id {
		t.Fatalf("expected the existing answer task, got %+v", action)
	}
	counts := homeCounts(home.Deals, home.OtherWork, 0, nil, time.Time{}, time.UTC)
	order := homeOrder(home)
	if counts.WorkThrough != 2 || len(order) != 2 || order[0].Obligation != workObligation(task) || order[0].Origin != briefapi.HomePriorityRefOriginReviewed || order[1].Obligation != workObligation(promise) {
		t.Fatalf("expected answer then drawing, got %v and %d items", order, counts.WorkThrough)
	}
	for _, key := range []string{workObligation(task), workObligation(waiting), "deal:" + deal.String()} {
		checked := briefapi.HomeDeals{Deals: []commonapi.HomeDealRow{row}, OtherWork: []briefapi.WorklistItem{waiting, task}}
		checks := map[string]bool{key: true}
		linkRequestTasks(&checked, checks, time.UTC)
		if checked.Deals[0].Action.TaskId != nil || len(checked.OtherWork) != 2 {
			t.Fatalf("lost check on %s", key)
		}
	}
	mailPlan := briefapi.HomePlan{Items: []briefapi.HomeDecision{{Obligation: workObligation(waiting)}, {Obligation: workObligation(promise)}, {Obligation: workObligation(task), Why: "Answer price"}}}
	retainRequestRank(&mailPlan, workObligation(waiting), workObligation(task))
	if len(mailPlan.Items) != 2 || mailPlan.Items[0].Why != "Answer price" || mailPlan.Items[1].Obligation != workObligation(promise) {
		t.Fatalf("lost reviewed position: %v", mailPlan)
	}
	failed := row
	failed.Source.DeliveryIssue = new(commonapi.HomeDealSourceDeliveryIssue)
	delivery := briefapi.HomeDeals{Deals: []commonapi.HomeDealRow{failed}, OtherWork: []briefapi.WorklistItem{waiting, task}}
	linkRequestTasks(&delivery, nil, time.UTC)
	steps, _ := mergeHomeSteps(delivery.OtherWork, delivery.Deals, nil, nil)
	if delivery.Deals[0].Action.TaskId != nil || len(steps) != 1 || steps[0].Id != task.Id {
		t.Fatal("delivery issue must cover its own mail without taking over the task")
	}
	later := task
	later.DueAt = new(time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC))
	unrelated := task
	unrelated.Subject = aboutRecord(subjectDeal, ids.NewV7())
	for _, other := range []briefapi.WorklistItem{promise, later, unrelated} {
		separate := briefapi.HomeDeals{Deals: []commonapi.HomeDealRow{row}, OtherWork: []briefapi.WorklistItem{waiting, other}}
		linkRequestTasks(&separate, nil, time.UTC)
		if separate.Deals[0].Action.TaskId != nil || len(separate.OtherWork) != 2 {
			t.Fatalf("unrelated or later work hid a request: %v", other)
		}
	}
}
