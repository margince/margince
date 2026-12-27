// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestPersonalReviewNeverConvertsAnInternalCheckIntoBuyerOutreach(t *testing.T) {
	t.Parallel()
	check := commonapi.HomeDealRow{Id: openapi_types.UUID{1}, CountsForToday: true, Action: &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindEmail}, Contact: &commonapi.HomeDealContact{}}
	first := reviewKey(check)
	input := homereview.Result{At: signalsNow, First: first, Revision: "revision", Partial: true, Decisions: []homereview.Decision{{ID: first, Action: "check", Why: "Check with the owner first."}}}
	priorities := PersonalPriorities(input, true)
	priorities.Describe(&check, time.Time{})
	if !check.CountsForToday || check.PrivateCheck == nil || !*check.PrivateCheck || check.Contact != nil || check.Action != nil || check.Sentence.Text != input.Decisions[0].Why {
		t.Fatalf("internal check offered the wrong contact: %+v", check)
	}
	if priorities.Review.First == nil || *priorities.Review.First != first || priorities.Review.Coverage != briefapi.HomeReviewCoveragePartial {
		t.Fatalf("first action or coverage was lost: %+v", priorities.Review)
	}
	check.State = commonapi.HomeDealRowStateWaiting
	totals := homeCounts([]commonapi.HomeDealRow{check}, nil, 0, nil, signalsNow, time.UTC)
	if totals.DealsNeedYou != 1 || totals.WorkThrough != 1 || totals.ByState.Waiting != 1 {
		t.Fatalf("buyer waits but seller owes a check: %+v", totals)
	}
	rows := []commonapi.HomeDealRow{{Id: openapi_types.UUID{2}}, check}
	rows = orderedDeals(priorities, rows)
	if rows[0].Id != check.Id || rows[1].Rank != 1 {
		t.Fatal("unassessed work hid the priority")
	}
	unavailable := PersonalPriorities(input, false).Review
	if unavailable.First != nil || len(unavailable.Decisions) > 0 || unavailable.Coverage != briefapi.HomeReviewCoverageUnavailable {
		t.Fatalf("missing access revived old advice: %+v", unavailable)
	}
}

func TestPersonalReviewPreservesIndependentTaskAndHonoursPause(t *testing.T) {
	t.Parallel()
	row := commonapi.HomeDealRow{Id: openapi_types.UUID{1}, CountsForToday: true}
	input := homereview.Result{At: signalsNow, Decisions: []homereview.Decision{{ID: reviewKey(row), Action: "wait", Why: "The buyer asked to wait."}}}
	priorities := PersonalPriorities(input, true)
	task := row
	task.Action = &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindOpenTask, TaskId: &openapi_types.UUID{2}}
	priorities.Describe(&task, time.Time{})
	if !task.CountsForToday || task.Action == nil || task.Sentence.Text != "" {
		t.Fatal("waiting on a deal suppressed or rewrote a different obligation")
	}
	priorities.Describe(&row, time.Time{})
	if row.CountsForToday || row.State != commonapi.HomeDealRowStateWaiting {
		t.Fatal("waiting work is still active")
	}
	row.PauseEndsAt = &signalsNow
	row.Sentence.Text = "Paused"
	priorities.Describe(&row, time.Time{})
	if row.Sentence.Text != "Paused" {
		t.Fatal("personal review replaced a pause")
	}
}

// owedRows are the rows where the seller owes the buyer something.
func owedRows() []commonapi.HomeDealRow {
	rows := []commonapi.HomeDealRow{
		{State: commonapi.HomeDealRowStateActNow},
		{Source: commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKindRequest}},
		{Due: &commonapi.HomeDealDue{At: signalsNow, Owner: commonapi.HomeDealDueOwnerSeller}},
	}
	for i := range rows {
		rows[i].Action = &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindEmail}
		rows[i].Contact = &commonapi.HomeDealContact{}
		rows[i].CountsForToday = true
	}
	return rows
}

func TestPersonalReviewCannotDismissAReplyOrAnOverduePromise(t *testing.T) {
	t.Parallel()
	for _, action := range []string{"wait", "skip"} {
		for _, row := range owedRows() {
			p := PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{{ID: reviewKey(row), Action: action, Why: "No action."}}}, true)
			p.Describe(&row, time.Time{})
			if !row.CountsForToday || row.Action == nil || row.Sentence.Text != "" {
				t.Fatalf("%s hid the outstanding work: %+v", action, row)
			}
		}
	}
}

// A private check can sit next to a reply the buyer waits for. Asking the
// partner before answering is one; the row shows it with the reply.
func TestACheckOnOwedWorkShowsItsAdviceAndKeepsTheWork(t *testing.T) {
	t.Parallel()
	const advice = "Ask the partner whether September works before you answer the buyer."
	for _, row := range owedRows() {
		p := PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{{ID: reviewKey(row), Action: "check", Why: advice}}}, true)
		p.Describe(&row, time.Time{})
		if !row.CountsForToday || row.Action == nil || row.Contact == nil {
			t.Fatalf("the check hid the outstanding work: %+v", row)
		}
		if row.Sentence.Text != advice || row.Sentence.MadeBy != commonapi.HomeDealSentenceMadeByModel {
			t.Fatalf("the check's advice is missing next to the work: %+v", row.Sentence)
		}
	}
}

func TestOnlyActivePrioritiesCanOutrankUnassessedWork(t *testing.T) {
	t.Parallel()
	urgent := commonapi.HomeDealRow{Id: openapi_types.UUID{1}, State: commonapi.HomeDealRowStateActNow}
	other := commonapi.HomeDealRow{Id: openapi_types.UUID{2}}
	for _, action := range []string{"skip", "wait", "routine", "unknown", "act", "check"} {
		p := PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{{ID: reviewKey(other), Action: action}}}, true)
		rows := []commonapi.HomeDealRow{urgent, other}
		rows = orderedDeals(p, rows)
		if moved := rows[0].Id == other.Id; moved != (action == "act" || action == "check") {
			t.Errorf("%s moved ahead of the unassessed request: %v", action, moved)
		}
	}
}

var signalsNow = time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)

func workNextRow(state commonapi.HomeDealRowState) commonapi.HomeDealRow {
	return commonapi.HomeDealRow{
		State: state, ReaderRole: commonapi.HomeDealRowReaderRoleDealOwner, CountsForToday: true,
	}
}

// workNextAgo is when the deal's newest exchange happened, that many days back.
func workNextAgo(days int) time.Time { return signalsNow.Add(-time.Duration(days) * 24 * time.Hour) }

func TestADealContactedYesterdayIsNotProposedWhateverItsSourceSays(t *testing.T) {
	t.Parallel()
	old := workNextAgo(30)
	row := workNextRow(commonapi.HomeDealRowStateWaiting)
	row.Source.At = &old
	if workNextEligible(row, workNextAgo(1), signalsNow) {
		t.Error("the reader wrote to the buyer yesterday, so the deal is not quiet")
	}
	if !workNextEligible(row, time.Time{}, signalsNow) {
		t.Error("a deal with no exchange at all is quiet")
	}
}

func TestOnlyAQuietOwnDealOfTheRightStateIsProposedToWorkNext(t *testing.T) {
	t.Parallel()
	if !workNextEligible(workNextRow(commonapi.HomeDealRowStateWaiting), workNextAgo(10), signalsNow) {
		t.Error("a deal quiet for ten days is proposed")
	}
	if workNextEligible(workNextRow(commonapi.HomeDealRowStateWaiting), workNextAgo(2), signalsNow) {
		t.Error("a deal the buyer was written to two days ago waits for the buyer")
	}
	if workNextEligible(workNextRow(commonapi.HomeDealRowStateSuggested), workNextAgo(10), signalsNow) {
		t.Error("a Suggested deal is a full row, never a proposal")
	}
	planned := workNextRow(commonapi.HomeDealRowStateScheduled)
	planned.Due = &commonapi.HomeDealDue{At: signalsNow.Add(5 * time.Hour)}
	if workNextEligible(planned, workNextAgo(10), signalsNow) {
		t.Error("a deal already planned for today is not proposed")
	}
	refused := workNextRow(commonapi.HomeDealRowStateWaiting)
	refused.NotRight = &commonapi.HomeDealNotRight{}
	if workNextEligible(refused, workNextAgo(10), signalsNow) {
		t.Error("a deal the seller refused is not proposed")
	}
	colleague := workNextRow(commonapi.HomeDealRowStateWaiting)
	colleague.ReaderRole = commonapi.HomeDealRowReaderRoleAccountOwner
	if workNextEligible(colleague, workNextAgo(10), signalsNow) {
		t.Error("a deal a colleague owns is not the reader's to work")
	}
}

func TestAnyBuyerSignalThatCountsEmptiesTheWorkNextList(t *testing.T) {
	t.Parallel()
	if !needsReaderNow(workNextRow(commonapi.HomeDealRowStateSuggested)) {
		t.Error("a Suggested row is a buyer signal")
	}
	unreachable := workNextRow(commonapi.HomeDealRowStateActNow)
	unreachable.CountsForToday = false
	if needsReaderNow(unreachable) {
		t.Error("a row whose contact may not be reached counts for nothing today")
	}
	if needsReaderNow(workNextRow(commonapi.HomeDealRowStateWaiting)) {
		t.Error("a waiting row is no signal")
	}
}

func TestQuietDealKeepsItsSourceInsteadOfAnExplanationOfInaction(t *testing.T) {
	t.Parallel()
	row := commonapi.HomeDealRow{Id: openapi_types.UUID{1}, Source: commonapi.HomeDealSource{At: &signalsNow}, Sentence: commonapi.HomeDealSentence{Text: "No next step recorded.", StatesAbsence: new(true)}}
	p := PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{{ID: reviewKey(row), Action: "skip", Why: "No open obligation."}}}, true)
	p.Describe(&row, time.Time{})
	if p.Review.Decisions[0].Why != "" || row.Sentence.Text != "" || row.Sentence.StatesAbsence != nil || row.Source.At != &signalsNow || row.Action != nil {
		t.Fatalf("idle review replaced the source: %+v", row)
	}
}

func TestOwnedDealKeepsItsAdviceWithoutAddingToToday(t *testing.T) {
	t.Parallel()
	for _, role := range []commonapi.HomeDealRowReaderRole{commonapi.HomeDealRowReaderRoleDealOwner, commonapi.HomeDealRowReaderRoleBoth} {
		row := commonapi.HomeDealRow{Id: openapi_types.UUID{1}, ReaderRole: role, State: commonapi.HomeDealRowStateReview, CountsForToday: true, Action: &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindCreateTask}}
		const next = "Ask which quote the buyer received before you prepare another."
		p := PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{{ID: reviewKey(row), Action: "routine", Why: next}}}, true)
		p.Describe(&row, time.Time{})
		if row.CountsForToday || row.Sentence.Text != next || row.Sentence.MadeBy != commonapi.HomeDealSentenceMadeByModel || p.Review.First != nil {
			t.Fatalf("lost or promoted quiet advice: %+v", row)
		}
	}
}

func TestPendingReviewCannotPutLiveWorkOnHold(t *testing.T) {
	row := commonapi.HomeDealRow{Id: openapi_types.UUID{1}, State: commonapi.HomeDealRowStateReview, CountsForToday: true, Action: &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindCreateTask}}
	p := PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{{ID: reviewKey(row), Action: "wait", Why: "Check next week."}}}, true)
	p.Review.Coverage = briefapi.HomeReviewCoveragePending
	p.Describe(&row, time.Time{})
	if !row.CountsForToday || row.Action == nil || row.State != commonapi.HomeDealRowStateReview || row.Sentence.Text != "Check next week." {
		t.Fatalf("pending review changed live work: %+v", row)
	}
}

func TestEarlierCheckCannotHideANewTask(t *testing.T) {
	newer := signalsNow.Add(-time.Minute)
	row := commonapi.HomeDealRow{Id: openapi_types.UUID{1}, CountsForToday: true, Action: &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindCreateTask}, Source: commonapi.HomeDealSource{At: &newer}, Sentence: commonapi.HomeDealSentence{Text: "The buyer replied."}}
	p := PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{{ID: reviewKey(row), Action: "check", Why: "Check with the owner."}}}, true)
	p.Review.Coverage = briefapi.HomeReviewCoveragePending
	p.Describe(&row, signalsNow.Add(time.Minute))
	if !row.CountsForToday || row.Action == nil || row.Sentence.Text != "The buyer replied." {
		t.Fatalf("old check replaced new work: %+v", row)
	}
}

func TestCompactPriorityKeepsTheFullReason(t *testing.T) {
	t.Parallel()
	const why = "Ask Ari about delivery.\nThe buyer needs dates today."
	review := PersonalPriorities(homereview.Result{Decisions: []homereview.Decision{
		{ID: "a", Action: "act", Why: why}, {ID: "b", Action: "check", Why: "Check the price."}, {ID: "c", Action: "routine", Why: why},
	}}, true).Review
	if d := review.Decisions[0]; d.Headline == nil || *d.Headline != "Ask Ari about delivery." || d.Why != why {
		t.Fatalf("action or proof lost: %+v", d)
	}
	if review.Decisions[1].Headline != nil || review.Decisions[2].Headline != nil {
		t.Fatal("old or routine copy became a headline")
	}
}

func TestRoutineContextDoesNotTurnAccountOwnershipIntoOutreach(t *testing.T) {
	t.Parallel()
	row := commonapi.HomeDealRow{Id: openapi_types.UUID{1}, ReaderRole: commonapi.HomeDealRowReaderRoleAccountOwner, Action: &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindEmail}, Contact: &commonapi.HomeDealContact{}, CountsForToday: true}
	key := reviewKey(row)
	const why = "Jo sent the revised terms on Tuesday."
	p := PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{{ID: key, Action: "routine", Why: why}}}, true)
	pending, updated := row, row
	p.Describe(&row, time.Time{})
	if row.Sentence.Text != why || row.CountsForToday || row.Contact != nil || row.Action != nil {
		t.Fatalf("routine advice prompted outreach: %+v", row)
	}
	p.Review.Coverage = briefapi.HomeReviewCoveragePending
	p.Describe(&pending, time.Time{})
	if pending.Sentence.Text != why || pending.CountsForToday || pending.Contact != nil || pending.Action != nil {
		t.Fatalf("pending advice prompted outreach: %+v", pending)
	}
	row.Action = &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindOpenTask, TaskId: &openapi_types.UUID{2}}
	row.Sentence.Text = ""
	row.CountsForToday = true
	p.Describe(&row, time.Time{})
	if row.Sentence.Text != why || !row.CountsForToday || row.Action == nil || row.Action.TaskId == nil {
		t.Fatalf("lost task or deal context: %+v", row)
	}
	p.Describe(&updated, signalsNow.Add(time.Minute))
	if updated.Sentence.Text != "" || updated.Action == nil || !updated.CountsForToday {
		t.Fatalf("stale assessment cleared newer work: %+v", updated)
	}
}

func TestDealContextNeverReplacesTheTaskButton(t *testing.T) {
	t.Parallel()
	for _, action := range []string{"wait", "act", "check", "skip"} {
		row := commonapi.HomeDealRow{Id: openapi_types.UUID{1}, CountsForToday: true, Action: &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindOpenTask, TaskId: &openapi_types.UUID{2}}}
		p := PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{{ID: "deal:" + row.Id.String(), Action: action, Why: "Follow the terms."}}}, true)
		p.Describe(&row, time.Time{})
		if !row.CountsForToday || row.Action == nil || row.Action.Kind != commonapi.HomeDealActionKindOpenTask || (row.Sentence.Text != "") != (action == "act" || action == "check") {
			t.Fatalf("%s changed the task: %+v", action, row)
		}
	}
}

// A calm mail the reviewer left to its deal does not make the day read partial.
func TestACalmMailLeftOutKeepsTheReviewComplete(t *testing.T) {
	t.Parallel()
	review := homereview.Result{At: signalsNow, Revision: "revision", Unassessed: []string{"mail:calm"}}
	if got := PersonalPriorities(review, true).Review.Coverage; got != briefapi.HomeReviewCoverageComplete {
		t.Fatalf("coverage %s", got)
	}
	review.Partial = true
	if got := PersonalPriorities(review, true).Review.Coverage; got != briefapi.HomeReviewCoveragePartial {
		t.Fatalf("a partial review read %s", got)
	}
}

func TestADealPauseStopsTheReadersCheckOnAColleaguesDeal(t *testing.T) {
	row := commonapi.HomeDealRow{Id: openapi_types.UUID{1}, ReaderRole: commonapi.HomeDealRowReaderRoleAccountOwner, State: commonapi.HomeDealRowStateWaiting}
	key := reviewKey(row)
	priorities := PersonalPriorities(homereview.Result{At: signalsNow, First: key, Decisions: []homereview.Decision{{ID: key, Action: "check", Why: "Ask the owner privately."}}}, true)
	priorities.Describe(&row, time.Time{})
	if !needsReaderNow(row) || row.PrivateCheck == nil || !*row.PrivateCheck {
		t.Fatalf("missing personal check: %+v", row)
	}
	row.PauseEndsAt = new(signalsNow.Add(time.Hour))
	row.Sentence.Text = "Paused"
	priorities.Describe(&row, time.Time{})
	if row.Sentence.Text != "Paused" || row.PrivateCheck != nil || row.CountsForToday || len(ReviewedRanks(&priorities.Review)) != 0 {
		t.Fatalf("paused check remained active: %+v, %+v", row, priorities.Review)
	}
	if first := priorities.Review.First; first == nil || *first != key || priorities.Review.Decisions[0].Action != briefapi.HomeDecisionActionUnknown {
		t.Fatalf("the paused first lost its mark, so the next action cannot take its place: %+v", priorities.Review)
	}
}

func TestOnlyChecksStillPresentInTheReviewReadTheirSources(t *testing.T) {
	task := ids.NewV7()
	p := HomePriorities{evidence: map[string]ids.UUID{"deal:gone": task}}
	if got := p.CheckSources(); len(got) != 0 {
		t.Fatalf("orphaned evidence: %v", got)
	}
	p.ReconcileChecks(map[ids.UUID]activities.HomeSource{task: {TaskDone: true}}, signalsNow)
	if len(p.Review.Decisions) != 0 {
		t.Fatalf("orphaned decision: %+v", p.Review)
	}
}

func TestAReviewExplainsOnlyTheWorkAndMessageItRead(t *testing.T) {
	t.Parallel()
	id := ids.NewV7()
	key := "activity:" + id.String()
	move := &commonapi.WorklistMove{TaskVersion: new(int64(2)), Basis: &commonapi.WorkEvidenceBasis{SourceActivityId: openapi_types.UUID(ids.NewV7()), SourceVersion: new(int64(7))}}
	result := homereview.Result{First: key, WorkVersions: map[string]string{key: activities.ReviewVersion(move)}, Decisions: []homereview.Decision{{ID: key, Action: "act", Why: "Follow up on pricing."}}}
	check := func(current bool) {
		t.Helper()
		p := PersonalPriorities(result, true)
		p.Review.Coverage = briefapi.HomeReviewCoveragePending
		p.ReconcileChecks(map[ids.UUID]activities.HomeSource{id: {FollowUpMove: move}}, signalsNow)
		active := p.Review.Decisions[0].Action == briefapi.HomeDecisionActionAct
		if p.Review.First == nil || active != current || (p.Review.Decisions[0].Why != "") != current {
			t.Fatalf("current=%t, review=%+v", current, p.Review)
		}
	}
	move.Basis.EvaluatedAt = move.Basis.EvaluatedAt.Add(time.Hour)
	check(true)
	move.Basis.SourceVersion = new(int64(8))
	check(false)
	move.Basis.SourceVersion = new(int64(7))
	move.TaskVersion = new(int64(3))
	check(false)
	move.TaskVersion = new(int64(2))
	move.Blocker = new("no_longer_waiting")
	check(false)
}

func TestRepeatedQuietDealTextKeepsSpecificAdviceAndTasks(t *testing.T) {
	t.Parallel()
	const phrase = "No decision recorded."
	results := homereview.Result{At: signalsNow}
	rows := make([]commonapi.HomeDealRow, 11)
	for i := range rows {
		rows[i].Id = openapi_types.UUID{byte(i + 1)}
		rows[i].Company = &struct {
			Id   openapi_types.UUID `json:"id"` //nolint:staticcheck // the generated contract type spells it Id
			Name string             `json:"name"`
		}{Id: openapi_types.UUID{42}}
		rows[i].ReaderRole = commonapi.HomeDealRowReaderRoleAccountOwner
		results.Decisions = append(results.Decisions, homereview.Decision{ID: reviewKey(rows[i]), Action: "routine", Why: phrase})
	}
	rows[0].Name, rows[1].Name = "Oak", "Birch"
	for i := range 2 {
		results.Decisions[i].Why = rows[i].Name + ": " + phrase
	}
	rows[2].ReaderRole = commonapi.HomeDealRowReaderRoleDealOwner
	rows[3].Source.Kind = commonapi.HomeDealSourceKindTask
	results.Decisions[4].Evidence = ids.NewV7().String()
	results.Decisions[5].Why = "Customs clearance is needed before signing."
	results.Decisions[6].Action = "check"
	rows[7].Name, rows[8].Name = "Oak", "Birch"
	results.Decisions[7].Why = "Oakland approved a trial."
	results.Decisions[8].Why = "Birchland approved a trial."
	rows[9].Company.Id = openapi_types.UUID{43}
	rows[10].Company = nil
	results.Decisions[0], results.Decisions[1] = results.Decisions[1], results.Decisions[0]
	p := PersonalPriorities(results, true)
	for i := range rows {
		p.Describe(&rows[i], time.Time{})
	}
	rows = orderedDeals(p, rows)
	for i := range rows {
		index := int(rows[i].Id[0]) - 1
		want := results.Decisions[index].Why
		if index == 0 {
			want = "Oak: " + phrase
		}
		if index == 1 {
			want = ""
		}
		if rows[i].Sentence.Text != want {
			t.Errorf("row %d got %q, want %q", i, rows[i].Sentence.Text, want)
		}
	}
	if p.Review.Coverage != briefapi.HomeReviewCoverageComplete || len(p.Review.Decisions) != len(rows) {
		t.Fatal("lost review coverage")
	}
}

func TestReviewRetiresClosedDealsAndManualTasksBetweenModelRuns(t *testing.T) {
	t.Parallel()
	task, deal, open := ids.NewV7(), ids.NewV7(), ids.NewV7()
	result := homereview.Result{At: signalsNow, First: "activity:" + task.String(), Decisions: []homereview.Decision{
		{ID: "activity:" + task.String(), Action: "act", Why: "Send the offer."},
		{ID: "deal:" + deal.String(), Action: "check", Why: "Confirm timing."},
		{ID: "deal:" + open.String(), Action: "act", Why: "Verify scope."},
	}}
	p := PersonalPriorities(result, true)
	if got := p.CheckSources(); len(got) != 1 || got[0] != task {
		t.Fatalf("manual task not rechecked: %v", got)
	}
	p.ReconcileChecks(map[ids.UUID]activities.HomeSource{task: {TaskDone: true}}, signalsNow)
	p.ReconcileDeals([]deals.HomeDeal{{ID: open}}, signalsNow)
	ranks := ReviewedRanks(&p.Review)
	if len(ranks) != 1 || ranks["deal:"+open.String()] == 0 {
		t.Fatalf("expected only the open deal: %v", ranks)
	}
}

func TestLeadHeadlineNamesTheNextStep(t *testing.T) {
	t.Parallel()
	d := homereview.Decision{ID: "lead:" + ids.NewV7().String(), Action: "check", Happened: "Alex spoke to Casey.", Why: "They asked for a quote.", NextStep: "Ask Alex for the scope."}
	priorities := PersonalPriorities(homereview.Result{At: signalsNow, First: d.ID, Revision: "review", Decisions: []homereview.Decision{d}}, true)
	if len(priorities.Review.Decisions) != 1 {
		t.Fatal("lead missing")
	}
	row := priorities.Review.Decisions[0]
	if row.Headline == nil || *row.Headline != d.NextStep || row.Why != "They asked for a quote. Ask Alex for the scope." {
		t.Fatalf("lost the next step or its context: %+v", row)
	}
}

func TestSavedOrderKeepsTheCurrentDealSentence(t *testing.T) {
	t.Parallel()
	row := commonapi.HomeDealRow{Id: openapi_types.UUID{1}, AssessmentPending: new(true), Sentence: commonapi.HomeDealSentence{Text: "Proposal requested.", MadeBy: commonapi.HomeDealSentenceMadeByRule}}
	input := homereview.Result{At: signalsNow, Decisions: []homereview.Decision{{ID: reviewKey(row), Action: "check", Why: "Check the record.", PriorityOnly: true}}}
	p := PersonalPriorities(input, true)
	if p.Describe(&row, time.Time{}) || row.Sentence.Text != "Proposal requested." || row.Sentence.MadeBy != commonapi.HomeDealSentenceMadeByRule || row.AssessmentPending == nil || !*row.AssessmentPending {
		t.Fatalf("saved order replaced live details: %+v", row)
	}
	p.Review.Decisions[0].PriorityOnly = new(false)
	p.Review.Decisions[0].Why = "Confirm the revised date."
	if !p.Describe(&row, time.Time{}) || row.Sentence.Text != "Confirm the revised date." || row.Sentence.MadeBy != commonapi.HomeDealSentenceMadeByModel {
		t.Fatalf("explicit false hid advice: %+v", row)
	}
}

func orderedDeals(p HomePriorities, rows []commonapi.HomeDealRow) []commonapi.HomeDealRow {
	entries := make([]dealstatus.HomeEntry, len(rows))
	for i := range rows {
		entries[i] = dealstatus.HomeEntry{Row: &rows[i], Shown: dealstatus.Shown{State: dealstatus.State(rows[i].State)}}
	}
	return p.Order(entries, signalsNow, time.UTC)
}

func TestDatedTaskRankKeepsTheSellersOwnTask(t *testing.T) {
	t.Parallel()
	task := openapi_types.UUID{2}
	row := commonapi.HomeDealRow{Id: openapi_types.UUID{1}, CountsForToday: true, Action: &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindOpenTask, TaskId: &task}}
	first := reviewKey(row)
	priorities := PersonalPriorities(homereview.Result{At: signalsNow, First: first, Revision: "revision", Partial: true, Decisions: []homereview.Decision{{ID: first, Action: "check", Why: "Earlier priority", PriorityOnly: true}}}, true)
	priorities.Describe(&row, time.Time{})
	if row.PrivateCheck != nil || row.Action == nil || row.Action.TaskId == nil || *row.Action.TaskId != task || !row.CountsForToday || row.Sentence.Text != "" {
		t.Fatalf("a saved position replaced the seller's task: %+v", row)
	}
}

func TestHomeKeepsOnlyUnresolvedRecommendations(t *testing.T) {
	t.Parallel()
	mail, task, live := ids.NewV7(), ids.NewV7(), ids.NewV7()
	deal := "deal:" + ids.NewV7().String()
	keep := "deal:" + ids.NewV7().String()
	p := PersonalPriorities(homereview.Result{At: signalsNow, First: deal, Decisions: []homereview.Decision{
		{ID: deal, Action: "act", Why: "Reply about the quote.", Evidence: mail.String()},
		{ID: "activity:" + task.String(), Action: "check", Why: "Agree a next step."},
		{ID: keep, Action: "check", Why: "Check the dates.", Evidence: live.String()},
	}}, true)
	if got := p.CheckSources(); len(got) != 3 || got[0] != mail {
		t.Fatalf("sources: %v", got)
	}
	p.ReconcileChecks(map[ids.UUID]activities.HomeSource{mail: {RepliedAt: new(signalsNow.Add(time.Minute))}, task: {PastDealSuggestion: true}, live: {}}, signalsNow.Add(time.Hour))
	if ranks := ReviewedRanks(&p.Review); len(ranks) != 1 || ranks[keep] == 0 {
		t.Fatalf("priorities: %v", ranks)
	}
}

func TestAnsweringTheBuyerKeepsTheSeparatePromise(t *testing.T) {
	t.Parallel()
	mail, task := ids.NewV7(), ids.NewV7()
	deal := "deal:" + ids.NewV7().String()
	promise := "activity:" + task.String()
	p := PersonalPriorities(homereview.Result{At: signalsNow, First: deal, Decisions: []homereview.Decision{
		{ID: deal, Action: "check", Why: "Check who answered.", Evidence: mail.String()},
		{ID: promise, Action: "act", Why: "Send the scope by Friday."},
	}}, true)
	p.ReconcileChecks(map[ids.UUID]activities.HomeSource{mail: {RepliedAt: new(signalsNow.Add(-time.Hour))}, task: {}}, signalsNow)
	if ranks := ReviewedRanks(&p.Review); len(ranks) != 1 || ranks[promise] == 0 {
		t.Fatalf("priorities: %v", ranks)
	}
}

func TestOnlyTheBuyersMatchingDeferredRequestCanWait(t *testing.T) {
	t.Parallel()
	id, mail := openapi_types.UUID{1}, openapi_types.UUID{2}
	later := signalsNow.AddDate(0, 0, 1).Format(time.DateOnly)
	p := PersonalPriorities(homereview.Result{At: signalsNow, Decisions: []homereview.Decision{
		{ID: "deal:" + id.String(), Action: "wait", Why: "Wait until tomorrow.", Review: later},
		{ID: "mail:" + mail.String(), Action: "routine", Review: later},
	}}, true)
	row := commonapi.HomeDealRow{
		Id: id, CountsForToday: true, State: commonapi.HomeDealRowStateActNow,
		Source: commonapi.HomeDealSource{Kind: commonapi.HomeDealSourceKindRequest, Ref: &commonapi.AttentionSubject{Id: mail}},
		Due:    &commonapi.HomeDealDue{Owner: commonapi.HomeDealDueOwnerBuyer},
		Action: &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindCreateTask},
	}
	got := orderedDeals(p, []commonapi.HomeDealRow{row})[0]
	if got.CountsForToday || got.Action != nil || got.Due != nil || got.Sentence.Text != "Wait until tomorrow." || got.State != commonapi.HomeDealRowStateWaiting {
		t.Fatalf("buyer deferred the request: %+v", got)
	}
	waiting := briefapi.WorklistItem{Id: mail.String(), Source: sourceWaiting, Subject: &commonapi.AttentionSubject{Id: id, Type: subjectDeal}}
	other := waiting
	other.Id = openapi_types.UUID{4}.String()
	home := briefapi.HomeDeals{Deals: []commonapi.HomeDealRow{got}, OtherWork: []briefapi.WorklistItem{waiting, other}}
	linkRequestTasks(&home, nil, time.UTC)
	if len(home.OtherWork) != 1 || home.OtherWork[0].Id != other.Id {
		t.Fatal("only the deferred email should leave the queue")
	}
	for _, change := range []func(*commonapi.HomeDealRow){
		func(r *commonapi.HomeDealRow) { r.MoreRequests = 1 },
		func(r *commonapi.HomeDealRow) { r.Source.Ref = &commonapi.AttentionSubject{Id: openapi_types.UUID{3}} },
		func(r *commonapi.HomeDealRow) {
			r.Due = &commonapi.HomeDealDue{Owner: commonapi.HomeDealDueOwnerSeller}
		},
		func(r *commonapi.HomeDealRow) {
			r.Action = &commonapi.HomeDealAction{Kind: commonapi.HomeDealActionKindOpenTask}
		},
	} {
		live := row
		change(&live)
		if !orderedDeals(p, []commonapi.HomeDealRow{live})[0].CountsForToday {
			t.Fatal("hid independent work")
		}
	}
	p.deferRequest(&row, later)
	if !row.CountsForToday {
		t.Fatal("wait outlived its date")
	}
}
