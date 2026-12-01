// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"slices"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestFocusDoesNotFillAQuietDayWithMaintenance(t *testing.T) {
	day := crmcontracts.Attention{
		AsOf:        rankInstant,
		NoticeCases: lane(item("future-privacy", "notice_case", withDue(rankInstant.Add(20*24*time.Hour)))),
		NeedsYou:    []crmcontracts.AttentionItem{item("hygiene", "approval", withKind("capture_counterparty"))},
		Planned:     []crmcontracts.AttentionItem{item("future-task", "task", withDue(rankInstant.Add(24*time.Hour)))},
	}
	out := (&Service{}).worklistFrom(context.Background(), day, "all", "", 25, waitingRead{}, worklistCursor{}, nil)
	if out.Focus == nil || len(out.Focus.Items) != 0 || out.Focus.Total != 0 {
		t.Fatalf("maintenance filled focus: %+v", out.Focus)
	}
	if len(out.Queue) != 3 {
		t.Fatalf("maintenance disappeared from queue: %+v", out.Queue)
	}
}

func TestFocusSelectsBeforePaginationAndQueueFiltering(t *testing.T) {
	day := crmcontracts.Attention{
		AsOf:        rankInstant,
		Planned:     []crmcontracts.AttentionItem{item("due", "task", withDue(rankInstant.Add(-time.Hour)))},
		NoticeCases: lane(item("legal", "notice_case", withDue(rankInstant.Add(24*time.Hour)))),
	}
	for _, filter := range []string{"all", "tasks", "decisions"} {
		out := (&Service{}).worklistFrom(context.Background(), day, "all", filter, 1, waitingRead{}, worklistCursor{}, nil)
		if out.Focus == nil || len(out.Focus.Items) != 2 || out.Focus.Items[0].Id != "legal" || out.Focus.Items[1].Id != "due" {
			t.Fatalf("%s page cut hid eligible work: %+v", filter, out.Focus)
		}
		if len(out.Queue) > 1 {
			t.Fatalf("queue ignored page limit: %d", len(out.Queue))
		}
	}
}

func TestFocusPreservesRankingAndReportsUrgentOverflowWithoutAPageCursor(t *testing.T) {
	day := crmcontracts.Attention{AsOf: rankInstant}
	for i := range 8 {
		day.Planned = append(day.Planned, item(string(rune('a'+i)), "task", withDue(rankInstant.Add(-time.Duration(i+1)*time.Hour))))
	}
	out := (&Service{}).worklistFrom(context.Background(), day, "all", "all", 25, waitingRead{}, worklistCursor{}, nil)
	if out.NextCursor != nil || out.Focus == nil || len(out.Focus.Items) != 6 || out.Focus.Total != 8 || out.Focus.UrgentRemaining != 2 {
		t.Fatalf("wrong focus overflow: %+v", out.Focus)
	}
	for i, row := range out.Focus.Items {
		if row.Id != out.Queue[i].Id {
			t.Fatalf("focus reranked %s against %s", row.Id, out.Queue[i].Id)
		}
	}
}

func TestFocusUsesOrdinaryRankingWhileTheQueueKeepsPins(t *testing.T) {
	day := crmcontracts.Attention{
		AsOf: rankInstant,
		Planned: []crmcontracts.AttentionItem{
			item("later", "task", withDue(rankInstant.Add(-time.Hour))),
			item("earlier", "task", withDue(rankInstant.Add(-2*time.Hour))),
		},
		NoticeCases: lane(item("future", "notice_case", withDue(rankInstant.Add(30*24*time.Hour)))),
	}
	svc := &Service{pinned: map[RowRef]bool{
		{Source: "notice_case", RowID: "future"}: true,
		{Source: "task", RowID: "later"}:         true,
	}}
	for _, filter := range []string{"all", "decisions", "system"} {
		t.Run(filter, func(t *testing.T) {
			out := svc.worklistFrom(context.Background(), day, filter, "all", 25, waitingRead{}, worklistCursor{}, nil)
			if out.Focus == nil || len(out.Focus.Items) != 2 || out.Focus.Items[0].Id != "earlier" {
				t.Fatalf("personal pins changed focus: %+v", out.Focus)
			}
			for _, row := range out.Focus.Items {
				if row.Level == levelPinned {
					t.Fatalf("focus retained pin priority: %+v", row)
				}
				for _, why := range row.Because {
					if why.Kind == "pinned" {
						t.Fatalf("focus retained a pin marker: %+v", row)
					}
				}
			}
			if filter == "all" && (len(out.Queue) != 3 || out.Queue[0].Level != levelPinned) {
				t.Fatalf("focus removal changed personal queue pins: %+v", out.Queue)
			}
		})
	}
}

func TestFocusDistinguishesMeetingPreparationFromSchedule(t *testing.T) {
	for _, test := range []struct {
		kind  string
		delay time.Duration
		want  bool
	}{
		{"prepared", time.Hour, false},
		{meetingKindUnprepared, time.Hour, true},
		{meetingKindUnprepared, 48 * time.Hour, false},
	} {
		row := classifyMeeting(item("meeting", "meeting", withKind(test.kind), withDue(rankInstant.Add(test.delay))), rankInstant)
		if got := focusEligible(row, rankInstant); got != test.want {
			t.Errorf("%s in %v: got %v", test.kind, test.delay, got)
		}
	}
}

func TestFocusKeepsPromisesDueLaterToday(t *testing.T) {
	// These two lanes already read through the installation's end of today.
	day := crmcontracts.Attention{AsOf: rankInstant, Commitments: lane(item("promise", "conversation_claim", withDue(rankInstant.Add(time.Hour))))}
	svc := &Service{planRows: []ranked{{item: crmcontracts.WorklistItem{Id: "plan", Source: sourceWeeklyCommitment, Level: levelPromise}, ownerRef: ownedBy(ids.NewV7()), deadlineAt: rankInstant.Add(time.Hour)}}}
	out := svc.worklistFrom(context.Background(), day, "all", "all", 25, waitingRead{}, worklistCursor{}, nil)
	if out.Focus == nil || len(out.Focus.Items) != 2 {
		t.Fatalf("today's promises disappeared: %+v", out.Focus)
	}
}

func TestFocusLeavesInformationalNoticesInUpdatesEvenWhenPinned(t *testing.T) {
	day := crmcontracts.Attention{AsOf: rankInstant, Notices: lane(item("notice", "notice", withDetail("The deal changed stage")))}
	svc := &Service{}
	out := svc.worklistFrom(context.Background(), day, "all", "all", 25, waitingRead{}, worklistCursor{}, nil)
	if len(out.Queue) != 1 || out.Focus == nil || len(out.Focus.Items) != 0 {
		t.Fatalf("informational notice filled focus: %+v", out.Focus)
	}
	svc.pinned = map[RowRef]bool{{Source: "notice", RowID: "notice"}: true}
	out = svc.worklistFrom(context.Background(), day, "all", "all", 25, waitingRead{}, worklistCursor{}, nil)
	if len(out.Focus.Items) != 0 || out.Focus.UrgentRemaining != 0 {
		t.Fatalf("queue pin promoted an informational notice into focus: %+v", out.Focus)
	}
}

func TestFocusDoesNotSubtractAnEntireBatchFromUrgentObligations(t *testing.T) {
	urgent := candidate("urgent", levelPromise)
	routine := candidate("routine", levelRoutine)
	batch := candidate("group", levelPromise)
	batch.item.Source = "batch"
	batch.item.Batch = &crmcontracts.WorklistBatch{Count: 10}
	focus := focusOf([]ranked{batch}, []ranked{urgent, routine}, rankInstant, ids.UUID{})
	if focus.UrgentRemaining != 1 {
		t.Fatalf("batch count erased an urgent obligation: %+v", focus)
	}
}

func TestFocusPrioritizesOnlyAVerifiedAccountTerminationDecision(t *testing.T) {
	owner := crmcontracts.Approval{Id: [16]byte{1}}.Id
	for _, state := range []string{"ready", "stale", "incomplete", "unavailable"} {
		t.Run(state, func(t *testing.T) {
			approval := crmcontracts.Approval{
				Kind: "lifecycle_change", Summary: new("Review account termination"), RequestedDeciderId: &owner,
				Preview: &crmcontracts.ApprovalPreview{Version: 1, State: state, Changes: []crmcontracts.ApprovalPreviewChange{{Field: "status", After: crmcontracts.ApprovalPreviewValue{Kind: "enum", Text: "former_customer"}}}},
			}
			termination := approvalItem(approval, nil)
			row := classifyDecision(termination, rankInstant)
			if got := focusEligible(row, rankInstant); got != (state == "ready") {
				t.Fatalf("%s preview focus eligible = %v", state, got)
			}
			if state == "ready" {
				if row.item.Level != levelWaiting || row.item.Because[0].Kind != "account_termination" {
					t.Fatalf("termination did not explain its priority: %+v", row.item)
				}
				routine := classifyDecision(item("reply", "approval", withKind("send_email")), rankInstant)
				focus := focusOf([]ranked{routine, row}, []ranked{routine, row}, rankInstant, ids.UUID{})
				if len(focus.Items) != 2 || focus.Items[0].Kind == nil || *focus.Items[0].Kind != "lifecycle_change" {
					t.Fatalf("blocking send outranked verified termination: %+v", focus.Items)
				}
			}
		})
	}
}

func TestFocusRequiresTerminationResponsibilityAndAnAvailableDecision(t *testing.T) {
	for _, approval := range []crmcontracts.Approval{
		{Kind: "lifecycle_change", Preview: &crmcontracts.ApprovalPreview{Version: 1, State: "ready", Changes: []crmcontracts.ApprovalPreviewChange{{Field: "status", After: crmcontracts.ApprovalPreviewValue{Kind: "enum", Text: "former_customer"}}}}},
		{Kind: "lifecycle_change", RequestedDeciderId: new(crmcontracts.Approval{}.Id)},
	} {
		if focusEligible(classifyDecision(approvalItem(approval, nil), rankInstant), rankInstant) {
			t.Fatal("a termination without responsibility or verified evidence entered focus")
		}
	}
}

func TestTerminationFocusKeepsPreviewConflictsAndOtherTransitionsInReview(t *testing.T) {
	for _, test := range []struct {
		target  string
		blocked bool
	}{{"customer", false}, {"former_customer", true}} {
		approval := crmcontracts.Approval{
			Kind: "lifecycle_change", RequestedDeciderId: new(crmcontracts.Approval{Id: [16]byte{1}}.Id),
			Preview: &crmcontracts.ApprovalPreview{Version: 1, State: "ready", Changes: []crmcontracts.ApprovalPreviewChange{{Field: "status", After: crmcontracts.ApprovalPreviewValue{Kind: "enum", Text: test.target}}}},
		}
		if test.blocked {
			approval.Preview.Conflicts = &[]crmcontracts.ApprovalPreviewConflict{{BlocksApproval: true}}
		}
		row := classifyDecision(approvalItem(approval, nil), rankInstant)
		if focusEligible(row, rankInstant) {
			t.Fatalf("target %s blocked %v entered focus", test.target, test.blocked)
		}
	}
}

// Every source the catalog sends to System health stays out of Focus, however
// urgent its row; Home names how many there are instead.
func TestFocusLeavesSystemHealthToItsOwnView(t *testing.T) {
	var checked int
	for source, kind := range worklistKinds {
		if kind.destination != destinationSystemHealth {
			continue
		}
		checked++
		row := ranked{
			item:       crmcontracts.WorklistItem{Id: string(source), Source: source},
			deadlineAt: rankInstant.Add(-time.Hour),
			overdue:    true,
		}
		if focusEligible(row, rankInstant) {
			t.Errorf("an overdue %s row takes a Focus card; it belongs on System health", source)
		}
	}
	if checked == 0 {
		t.Fatal("the catalog sends no source to System health, so this test checked nothing")
	}
}

func TestFocusCountsEveryEligibleCardPerCategoryBeforeTheCut(t *testing.T) {
	day := crmcontracts.Attention{AsOf: rankInstant}
	for i := range 7 {
		day.Planned = append(day.Planned, item(string(rune('a'+i)), "task", withDue(rankInstant.Add(-time.Duration(i+1)*time.Hour))))
	}
	day.NoticeCases = lane(
		item("legal-1", "notice_case", withDue(rankInstant.Add(24*time.Hour))),
		item("legal-2", "notice_case", withDue(rankInstant.Add(25*time.Hour))),
	)
	out := (&Service{}).worklistFrom(context.Background(), day, "all", "all", 25, waitingRead{}, worklistCursor{}, nil)
	if out.Focus == nil || len(out.Focus.Items) != focusLimit || out.Focus.Total != 9 || out.Focus.ByCategory == nil {
		t.Fatalf("focus did not count past its cut: %+v", out.Focus)
	}
	want := []crmcontracts.WorklistFocusCount{
		{Category: crmcontracts.WorklistFocusCountCategorySystem, Total: 2},
		{Category: crmcontracts.WorklistFocusCountCategoryTasks, Total: 7},
	}
	if !slices.Equal(*out.Focus.ByCategory, want) {
		t.Fatalf("per-category totals = %+v, want %+v", *out.Focus.ByCategory, want)
	}
	sum := 0
	for _, count := range *out.Focus.ByCategory {
		sum += count.Total
	}
	if sum != out.Focus.Total {
		t.Fatalf("per-category totals add up to %d, focus total is %d", sum, out.Focus.Total)
	}
}

// focusCountsOf converts an item's category into the count's; the two enums
// agree only because the contract repeats the list.
func TestEveryItemCategoryIsAFocusCountCategory(t *testing.T) {
	t.Parallel()
	for _, category := range contractEnum(t, "WorklistItemCategory") {
		if !crmcontracts.WorklistFocusCountCategory(category).Valid() {
			t.Errorf("%q is a WorklistItem.category that WorklistFocusCount.category does not declare", category)
		}
	}
}
